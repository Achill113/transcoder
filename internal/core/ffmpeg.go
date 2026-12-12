package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Achill113/transcoder/internal/runner"
)

// Linux transcoding uses ffmpeg with VAAPI so that decode, scale and encode all
// run on the GPU. HandBrakeCLI cannot hardware-decode on AMD under Linux, which
// left the CPU as the bottleneck on 4K sources.

const (
	// maxWidth/maxHeight cap the output at 1080p, matching the HandBrake preset.
	maxWidth  = 1920
	maxHeight = 1080
	// videoQP is the constant quantizer for hevc_vaapi; lower is higher quality.
	videoQP = 22
)

// vaapiDeviceEnv overrides the automatically selected render node.
const vaapiDeviceEnv = "TRANSCODER_VAAPI_DEVICE"

// drmGlob is where render nodes are looked up; a variable so tests can point it elsewhere.
var drmGlob = "/sys/class/drm/renderD*"

// directPlayAudio are codecs Fire TV and most Plex clients play without the
// server transcoding audio. Anything else (DTS, TrueHD, FLAC, PCM…) is re-encoded.
var directPlayAudio = map[string]bool{"aac": true, "ac3": true, "eac3": true}

// gpuDecodable are the codecs VCN can decode; others are decoded in software
// and uploaded to the GPU for scaling and encoding.
var gpuDecodable = map[string]bool{"h264": true, "hevc": true, "av1": true, "vp9": true}

type probeStream struct {
	Index         int               `json:"index"`
	CodecType     string            `json:"codec_type"`
	CodecName     string            `json:"codec_name"`
	Width         int               `json:"width"`
	Height        int               `json:"height"`
	PixFmt        string            `json:"pix_fmt"`
	ColorTransfer string            `json:"color_transfer"`
	Channels      int               `json:"channels"`
	Tags          map[string]string `json:"tags"`
	Disposition   map[string]int    `json:"disposition"`
	SideDataList  []struct {
		SideDataType string `json:"side_data_type"`
	} `json:"side_data_list"`
}

type probeResult struct {
	Streams []probeStream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (p probeResult) duration() time.Duration {
	secs, err := strconv.ParseFloat(p.Format.Duration, 64)
	if err != nil {
		return 0
	}
	return time.Duration(secs * float64(time.Second))
}

func probe(input string, run runner.Runner) (probeResult, error) {
	var res probeResult
	out, err := run("ffprobe", "-v", "error", "-print_format", "json", "-show_format", "-show_streams", input).Output()
	if err != nil {
		return res, fmt.Errorf("ffprobe failed: %w", err)
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return res, fmt.Errorf("parsing ffprobe output: %w", err)
	}
	return res, nil
}

func (s probeStream) language() string {
	return strings.ToLower(s.Tags["language"])
}

func (s probeStream) isHDR() bool {
	if s.ColorTransfer == "smpte2084" || s.ColorTransfer == "arib-std-b67" {
		return true
	}
	for _, sd := range s.SideDataList {
		if strings.Contains(sd.SideDataType, "DOVI") {
			return true
		}
	}
	return false
}

func (s probeStream) is10Bit() bool {
	return strings.Contains(s.PixFmt, "10")
}

// pickVideo returns the first real video stream, skipping embedded cover art.
func pickVideo(streams []probeStream) (probeStream, bool) {
	for _, s := range streams {
		if s.CodecType == "video" && s.Disposition["attached_pic"] == 0 {
			return s, true
		}
	}
	return probeStream{}, false
}

// pickAudio mirrors the HandBrake behaviour it replaces: the first English
// track, else the first undetermined-language track, else the first track.
func pickAudio(streams []probeStream) (probeStream, bool) {
	var audio []probeStream
	for _, s := range streams {
		if s.CodecType == "audio" {
			audio = append(audio, s)
		}
	}
	for _, want := range []string{"eng", "und"} {
		for _, s := range audio {
			lang := s.language()
			if lang == want || (want == "und" && lang == "") {
				return s, true
			}
		}
	}
	if len(audio) > 0 {
		return audio[0], true
	}
	return probeStream{}, false
}

// fitDimensions scales w×h down to fit within maxWidth×maxHeight, keeping the
// aspect ratio and even dimensions. Smaller sources are left as-is.
func fitDimensions(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return w, h
	}
	scale := math.Min(1, math.Min(float64(maxWidth)/float64(w), float64(maxHeight)/float64(h)))
	even := func(v float64) int { return int(math.Round(v/2)) * 2 }
	return even(float64(w) * scale), even(float64(h) * scale)
}

// buildFFmpegArgs returns the ffmpeg arguments for transcoding input to output
// on the VAAPI device. It is pure so the command can be tested without a GPU.
func buildFFmpegArgs(p probeResult, input, output, device string) ([]string, error) {
	video, ok := pickVideo(p.Streams)
	if !ok {
		return nil, fmt.Errorf("no video stream in %s", filepath.Base(input))
	}
	w, h := fitDimensions(video.Width, video.Height)
	hwDecode := gpuDecodable[video.CodecName]

	args := []string{
		"-hide_banner", "-nostdin", "-y",
		"-loglevel", "error",
		"-progress", "pipe:1", "-nostats",
		"-init_hw_device", "vaapi=va:" + device,
		"-filter_hw_device", "va",
	}
	if hwDecode {
		args = append(args, "-hwaccel", "vaapi", "-hwaccel_device", "va", "-hwaccel_output_format", "vaapi")
	}
	args = append(args, "-i", input, "-map", fmt.Sprintf("0:%d", video.Index))

	var filter string
	switch {
	case video.isHDR():
		// Tone-map HDR/Dolby Vision to SDR BT.709 with libplacebo, which runs on
		// the GPU through its own Vulkan context. Frames are downloaded from the
		// VAAPI decoder for it, then uploaded again for the encoder.
		var pre string
		if hwDecode {
			dl := "nv12"
			if video.is10Bit() {
				dl = "p010"
			}
			pre = "hwdownload,format=" + dl + ","
		}
		filter = fmt.Sprintf("%slibplacebo=w=%d:h=%d:format=nv12:colorspace=bt709:color_primaries=bt709:color_trc=bt709:range=tv:tonemapping=auto,hwupload", pre, w, h)
	case hwDecode:
		filter = fmt.Sprintf("scale_vaapi=w=%d:h=%d:format=nv12", w, h)
	default:
		filter = fmt.Sprintf("format=nv12,hwupload,scale_vaapi=w=%d:h=%d", w, h)
	}
	args = append(args,
		"-vf", filter,
		"-c:v", "hevc_vaapi", "-profile:v", "main",
		"-rc_mode", "CQP", "-qp", strconv.Itoa(videoQP),
	)

	if audio, ok := pickAudio(p.Streams); ok {
		args = append(args, "-map", fmt.Sprintf("0:%d", audio.Index))
		if directPlayAudio[audio.CodecName] {
			args = append(args, "-c:a", "copy")
		} else {
			// AC-3 plays directly on Fire TV and keeps up to 5.1 surround.
			channels := audio.Channels
			if channels <= 0 || channels > 6 {
				channels = 6
			}
			bitrate := "640k"
			if channels <= 2 {
				bitrate = "192k"
			}
			args = append(args, "-c:a", "ac3", "-b:a", bitrate, "-ac", strconv.Itoa(channels))
		}
	}

	// Subtitles are dropped as they were with HandBrake: image-based ones force
	// Plex to burn them in, which is another cause of server-side transcoding.
	args = append(args,
		"-sn", "-dn",
		"-map_chapters", "0",
		"-max_muxing_queue_size", "1024",
		output,
	)
	return args, nil
}

// vaapiDevice picks the render node to encode on: the override from
// TRANSCODER_VAAPI_DEVICE if set, else the GPU with the most VRAM, so a
// discrete card wins over an integrated one.
func vaapiDevice() string {
	if d := os.Getenv(vaapiDeviceEnv); d != "" {
		return d
	}
	best, bestVRAM := "/dev/dri/renderD128", int64(-1)
	nodes, _ := filepath.Glob(drmGlob)
	for _, n := range nodes {
		raw, err := os.ReadFile(filepath.Join(n, "device", "mem_info_vram_total"))
		if err != nil {
			continue
		}
		vram, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		if err != nil {
			continue
		}
		if vram > bestVRAM {
			best, bestVRAM = filepath.Join("/dev/dri", filepath.Base(n)), vram
		}
	}
	return best
}

// ffmpegProgress accumulates one block of ffmpeg's -progress key=value output.
type ffmpegProgress struct {
	total   time.Duration
	outTime time.Duration
	fps     float64
	speed   float64
}

// parseLine consumes one -progress line and reports whether a block finished.
func (f *ffmpegProgress) parseLine(line string) (TranscodeProgress, bool) {
	key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok {
		return TranscodeProgress{}, false
	}
	switch key {
	case "out_time_us", "out_time_ms": // both are microseconds
		if us, err := strconv.ParseInt(val, 10, 64); err == nil && us >= 0 {
			f.outTime = time.Duration(us) * time.Microsecond
		}
	case "fps":
		f.fps, _ = strconv.ParseFloat(val, 64)
	case "speed":
		f.speed, _ = strconv.ParseFloat(strings.TrimSuffix(val, "x"), 64)
	case "progress":
		return f.snapshot(val == "end"), true
	}
	return TranscodeProgress{}, false
}

func (f *ffmpegProgress) snapshot(done bool) TranscodeProgress {
	p := TranscodeProgress{FPS: f.fps}
	if f.total > 0 {
		p.Percent = math.Min(100, float64(f.outTime)/float64(f.total)*100)
		if f.speed > 0 {
			remaining := time.Duration(float64(f.total-f.outTime) / f.speed)
			if remaining < 0 {
				remaining = 0
			}
			p.ETA = formatETA(remaining)
		}
	}
	if done {
		p.Percent = 100
		p.ETA = formatETA(0)
	}
	p.Line = fmt.Sprintf("Encoding: %.2f %% (%.2f fps, %.2fx speed", p.Percent, f.fps, f.speed)
	if p.ETA != "" {
		p.Line += ", ETA " + p.ETA
	}
	p.Line += ")"
	return p
}

// formatETA renders a duration the way HandBrake does, e.g. 00h15m32s.
func formatETA(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	return fmt.Sprintf("%02dh%02dm%02ds", s/3600, (s%3600)/60, s%60)
}

// transcodeFFmpeg probes input and transcodes it to output with ffmpeg on the GPU.
func transcodeFFmpeg(ctx context.Context, input, output string, run runner.Runner, progressFunc func(TranscodeProgress)) error {
	info, err := probe(input, run)
	if err != nil {
		return err
	}
	args, err := buildFFmpegArgs(info, input, output, vaapiDevice())
	if err != nil {
		return err
	}

	cmd := run("ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return err
	}

	// Kill ffmpeg if the context is cancelled (runner.Runner has no context).
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
		case <-stop:
		}
	}()

	tracker := &ffmpegProgress{total: info.duration()}
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		if p, ok := tracker.parseLine(scanner.Text()); ok && progressFunc != nil {
			progressFunc(p)
		}
	}

	if err := cmd.Wait(); err != nil {
		_ = os.Remove(output)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("ffmpeg: %w: %s", err, lastLines(msg, 5))
		}
		return fmt.Errorf("ffmpeg: %w", err)
	}
	return nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
