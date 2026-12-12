package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// argAfter returns the value following flag in args, or "" if absent.
func argAfter(args []string, flag string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

func allArgsAfter(args []string, flag string) []string {
	var out []string
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}

func video(codec string, w, h int) probeStream {
	return probeStream{Index: 0, CodecType: "video", CodecName: codec, Width: w, Height: h, PixFmt: "yuv420p"}
}

func audio(idx int, codec, lang string, ch int) probeStream {
	s := probeStream{Index: idx, CodecType: "audio", CodecName: codec, Channels: ch}
	if lang != "" {
		s.Tags = map[string]string{"language": lang}
	}
	return s
}

func TestFitDimensions(t *testing.T) {
	tests := []struct{ w, h, wantW, wantH int }{
		{3840, 2160, 1920, 1080},
		{3840, 1600, 1920, 800}, // scope: width-limited
		{1920, 1080, 1920, 1080},
		{1280, 720, 1280, 720}, // never upscaled
		{1440, 1080, 1440, 1080},
		{4096, 2160, 1920, 1012},
	}
	for _, tt := range tests {
		w, h := fitDimensions(tt.w, tt.h)
		assert.Equal(t, tt.wantW, w, "%dx%d width", tt.w, tt.h)
		assert.Equal(t, tt.wantH, h, "%dx%d height", tt.w, tt.h)
	}
}

func TestPickAudio(t *testing.T) {
	tests := []struct {
		name    string
		streams []probeStream
		want    int
	}{
		{"english not first", []probeStream{audio(1, "ac3", "spa", 6), audio(2, "dts", "eng", 6)}, 2},
		{"undetermined fallback", []probeStream{audio(1, "ac3", "spa", 6), audio(2, "aac", "", 2)}, 2},
		{"first track fallback", []probeStream{audio(1, "ac3", "spa", 6), audio(2, "aac", "fre", 2)}, 1},
		{"case insensitive", []probeStream{audio(1, "ac3", "fre", 6), audio(2, "aac", "ENG", 2)}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := pickAudio(tt.streams)
			require.True(t, ok)
			assert.Equal(t, tt.want, got.Index)
		})
	}

	_, ok := pickAudio([]probeStream{video("hevc", 1920, 1080)})
	assert.False(t, ok)
}

func TestPickVideo_SkipsCoverArt(t *testing.T) {
	cover := probeStream{Index: 0, CodecType: "video", CodecName: "mjpeg", Disposition: map[string]int{"attached_pic": 1}}
	real := probeStream{Index: 1, CodecType: "video", CodecName: "hevc"}
	got, ok := pickVideo([]probeStream{cover, real})
	require.True(t, ok)
	assert.Equal(t, 1, got.Index)
}

func TestBuildFFmpegArgs_SDR(t *testing.T) {
	p := probeResult{Streams: []probeStream{video("h264", 1920, 1080), audio(1, "ac3", "eng", 6)}}
	args, err := buildFFmpegArgs(p, "in.mkv", "out.mkv", "/dev/dri/renderD128")
	require.NoError(t, err)

	assert.Equal(t, "vaapi=va:/dev/dri/renderD128", argAfter(args, "-init_hw_device"))
	assert.Equal(t, "vaapi", argAfter(args, "-hwaccel"), "decodes on the GPU")
	assert.Equal(t, "scale_vaapi=w=1920:h=1080:format=nv12", argAfter(args, "-vf"))
	assert.Equal(t, "hevc_vaapi", argAfter(args, "-c:v"))
	assert.Equal(t, []string{"0:0", "0:1"}, allArgsAfter(args, "-map"))
	assert.Equal(t, "copy", argAfter(args, "-c:a"), "AC-3 is direct-playable, so it is copied")
	assert.Contains(t, args, "-sn")
	assert.Equal(t, "out.mkv", args[len(args)-1])
}

func TestBuildFFmpegArgs_HDRDownscaleAndTonemap(t *testing.T) {
	v := video("hevc", 3840, 2160)
	v.PixFmt = "yuv420p10le"
	v.ColorTransfer = "smpte2084"
	p := probeResult{Streams: []probeStream{v, audio(1, "truehd", "eng", 8)}}

	args, err := buildFFmpegArgs(p, "in.mkv", "out.mkv", "/dev/dri/renderD128")
	require.NoError(t, err)

	vf := argAfter(args, "-vf")
	assert.True(t, strings.HasPrefix(vf, "hwdownload,format=p010,libplacebo=w=1920:h=1080:"), vf)
	assert.Contains(t, vf, "color_trc=bt709")
	assert.True(t, strings.HasSuffix(vf, ",hwupload"), vf)
	assert.Equal(t, "vaapi", argAfter(args, "-hwaccel"))
}

func TestBuildFFmpegArgs_DolbyVisionIsTonemapped(t *testing.T) {
	v := video("hevc", 3840, 2160)
	v.SideDataList = append(v.SideDataList, struct {
		SideDataType string `json:"side_data_type"`
	}{"DOVI configuration record"})
	args, err := buildFFmpegArgs(probeResult{Streams: []probeStream{v}}, "in.mkv", "out.mkv", "/dev/dri/renderD128")
	require.NoError(t, err)
	assert.Contains(t, argAfter(args, "-vf"), "libplacebo")
}

func TestBuildFFmpegArgs_SoftwareDecodeForUnsupportedCodec(t *testing.T) {
	p := probeResult{Streams: []probeStream{video("vc1", 1920, 1080)}}
	args, err := buildFFmpegArgs(p, "in.mkv", "out.mkv", "/dev/dri/renderD128")
	require.NoError(t, err)

	assert.Empty(t, argAfter(args, "-hwaccel"), "VC-1 is decoded on the CPU")
	assert.Equal(t, "format=nv12,hwupload,scale_vaapi=w=1920:h=1080", argAfter(args, "-vf"))
	assert.Empty(t, allArgsAfter(args, "-c:a"), "no audio stream, no audio args")
}

func TestBuildFFmpegArgs_AudioReencode(t *testing.T) {
	tests := []struct {
		name         string
		stream       probeStream
		wantCodec    string
		wantBitrate  string
		wantChannels string
	}{
		{"truehd 7.1 downmixed to 5.1", audio(1, "truehd", "eng", 8), "ac3", "640k", "6"},
		{"dts 5.1", audio(1, "dts", "eng", 6), "ac3", "640k", "6"},
		{"flac stereo", audio(1, "flac", "eng", 2), "ac3", "192k", "2"},
		{"eac3 copied", audio(1, "eac3", "eng", 6), "copy", "", ""},
		{"aac copied", audio(1, "aac", "eng", 2), "copy", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := probeResult{Streams: []probeStream{video("hevc", 1920, 1080), tt.stream}}
			args, err := buildFFmpegArgs(p, "in.mkv", "out.mkv", "/dev/dri/renderD128")
			require.NoError(t, err)
			assert.Equal(t, tt.wantCodec, argAfter(args, "-c:a"))
			assert.Equal(t, tt.wantBitrate, argAfter(args, "-b:a"))
			assert.Equal(t, tt.wantChannels, argAfter(args, "-ac"))
		})
	}
}

func TestBuildFFmpegArgs_NoVideo(t *testing.T) {
	_, err := buildFFmpegArgs(probeResult{Streams: []probeStream{audio(0, "aac", "eng", 2)}}, "in.mkv", "out.mkv", "x")
	assert.Error(t, err)
}

func TestFFmpegProgress(t *testing.T) {
	tr := &ffmpegProgress{total: 100e9} // 100s
	for _, l := range []string{"frame=1200", "fps=48.00", "out_time_us=50000000", "speed=2.0x"} {
		_, done := tr.parseLine(l)
		assert.False(t, done)
	}
	p, done := tr.parseLine("progress=continue")
	require.True(t, done)
	assert.InDelta(t, 50.0, p.Percent, 0.01)
	assert.InDelta(t, 48.0, p.FPS, 0.01)
	assert.Equal(t, "00h00m25s", p.ETA) // 50s left at 2x
	assert.Contains(t, p.Line, "50.00 %")

	p, done = tr.parseLine("progress=end")
	require.True(t, done)
	assert.Equal(t, 100.0, p.Percent)

	// out_time_us is N/A before the first frame
	tr = &ffmpegProgress{total: 100e9}
	tr.parseLine("out_time_us=N/A")
	p, _ = tr.parseLine("progress=continue")
	assert.Equal(t, 0.0, p.Percent)
}

func TestVaapiDevice_PrefersMostVRAM(t *testing.T) {
	root := t.TempDir()
	for node, vram := range map[string]string{"renderD128": "536870912", "renderD129": "25753026560"} {
		dir := filepath.Join(root, node, "device")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "mem_info_vram_total"), []byte(vram+"\n"), 0o644))
	}
	old := drmGlob
	drmGlob = filepath.Join(root, "renderD*")
	t.Cleanup(func() { drmGlob = old })

	t.Setenv(vaapiDeviceEnv, "")
	assert.Equal(t, "/dev/dri/renderD129", vaapiDevice())

	t.Setenv(vaapiDeviceEnv, "/dev/dri/renderD200")
	assert.Equal(t, "/dev/dri/renderD200", vaapiDevice())
}

/* ---- transcodeFFmpeg end-to-end with a fake runner ---- */

const probeJSON = `{"streams":[
 {"index":0,"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"pix_fmt":"yuv420p10le","color_transfer":"smpte2084"},
 {"index":1,"codec_type":"audio","codec_name":"ac3","channels":6,"tags":{"language":"spa"}},
 {"index":2,"codec_type":"audio","codec_name":"truehd","channels":8,"tags":{"language":"eng"}}],
 "format":{"duration":"10.0"}}`

func ffmpegFakeRunner(mode string, calls *[][]string) func(string, ...string) *exec.Cmd {
	return func(name string, args ...string) *exec.Cmd {
		*calls = append(*calls, append([]string{name}, args...))
		cs := append([]string{"-test.run=TestFFmpegHelperProcess", "--", name}, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(), "GO_WANT_FFMPEG_HELPER=1", "FFMPEG_HELPER_MODE="+mode)
		return cmd
	}
}

func TestFFmpegHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_FFMPEG_HELPER") != "1" {
		return
	}
	args := os.Args[3:]
	switch args[0] {
	case "ffprobe":
		_, _ = os.Stdout.WriteString(probeJSON)
	case "ffmpeg":
		if os.Getenv("FFMPEG_HELPER_MODE") == "fail" {
			_, _ = os.Stderr.WriteString("Impossible to convert between the formats\n")
			os.Exit(1)
		}
		_ = os.WriteFile(args[len(args)-1], []byte("encoded"), 0o644)
		_, _ = os.Stdout.WriteString("fps=30.0\nout_time_us=5000000\nspeed=1.0x\nprogress=continue\n" +
			"fps=30.0\nout_time_us=10000000\nspeed=1.0x\nprogress=end\n")
	}
	os.Exit(0)
}

func TestTranscodeFFmpeg(t *testing.T) {
	t.Setenv(vaapiDeviceEnv, "/dev/dri/renderD128")
	out := filepath.Join(t.TempDir(), "out_h265.mkv")
	var calls [][]string
	var updates []TranscodeProgress

	err := transcodeFFmpeg(context.Background(), "in.mkv", out, ffmpegFakeRunner("ok", &calls), func(p TranscodeProgress) {
		updates = append(updates, p)
	})
	require.NoError(t, err)

	require.Len(t, calls, 2)
	assert.Equal(t, "ffprobe", calls[0][0])
	ff := calls[1]
	assert.Equal(t, "ffmpeg", ff[0])
	assert.Equal(t, []string{"0:0", "0:2"}, allArgsAfter(ff, "-map"), "picks the English TrueHD track")
	assert.Equal(t, "ac3", argAfter(ff, "-c:a"))

	require.Len(t, updates, 2)
	assert.InDelta(t, 50.0, updates[0].Percent, 0.01)
	assert.Equal(t, 100.0, updates[1].Percent)
	assert.FileExists(t, out)
}

func TestTranscodeFFmpeg_FailureRemovesOutputAndReportsStderr(t *testing.T) {
	t.Setenv(vaapiDeviceEnv, "/dev/dri/renderD128")
	out := filepath.Join(t.TempDir(), "out_h265.mkv")
	require.NoError(t, os.WriteFile(out, []byte("partial"), 0o644))
	var calls [][]string

	err := transcodeFFmpeg(context.Background(), "in.mkv", out, ffmpegFakeRunner("fail", &calls), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Impossible to convert")
	assert.NoFileExists(t, out)
}
