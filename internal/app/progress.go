package app

import (
	"regexp"
	"strconv"
)

var (
	// HandBrake outputs: "Encoding: task 1 of 1, 23.45 % (45.67 fps, avg 44.32 fps, ETA 00h15m32s)"
	handbrakeProgressRe = regexp.MustCompile(`(\d+\.\d+)\s*%`)

	// HandBrake framerate: "45.67 fps, avg 44.32 fps"
	handbrakeFramerateRe = regexp.MustCompile(`(\d+\.\d+)\s*fps(?:,\s*avg\s+(\d+\.\d+)\s*fps)?`)

	// HandBrake ETA: "ETA 00h15m32s"
	handbrakeETARe = regexp.MustCompile(`ETA\s+(\d+h\d+m\d+s)`)

	// HandBrake frame-based output: "sync: expecting 31752 video frames"
	handbrakeExpectedFramesRe = regexp.MustCompile(`expecting\s+(\d+)\s+video\s+frames`)

	// HandBrake frame-based output: "sync: "00:00:41.375" (2) at frame 994 time 372747..."
	handbrakeCurrentFrameRe = regexp.MustCompile(`at\s+frame\s+(\d+)`)

	// rsync outputs various formats, look for percentage
	rsyncProgressRe = regexp.MustCompile(`(\d+)%`)
)

// HandBrakeProgressDetails contains detailed progress information
type HandBrakeProgressDetails struct {
	Percent    float64
	FPS        float64
	AvgFPS     float64
	ETA        string
	HasPercent bool
}

// HandBrakeProgressTracker maintains state for frame-based progress calculation
type HandBrakeProgressTracker struct {
	totalFrames int
}

// NewHandBrakeProgressTracker creates a new progress tracker
func NewHandBrakeProgressTracker() *HandBrakeProgressTracker {
	return &HandBrakeProgressTracker{}
}

// ParseProgressDetails extracts detailed progress information from a HandBrake output line
// It handles both percentage-based and frame-based progress output
func (t *HandBrakeProgressTracker) ParseProgressDetails(line string) HandBrakeProgressDetails {
	details := HandBrakeProgressDetails{}

	// First, try to parse percentage-based progress (older HandBrake format)
	matches := handbrakeProgressRe.FindStringSubmatch(line)
	if len(matches) > 1 {
		if percent, err := strconv.ParseFloat(matches[1], 64); err == nil {
			details.Percent = percent
			details.HasPercent = true
		}
	}

	// Check for expected frames line
	matches = handbrakeExpectedFramesRe.FindStringSubmatch(line)
	if len(matches) > 1 {
		if totalFrames, err := strconv.Atoi(matches[1]); err == nil {
			t.totalFrames = totalFrames
		}
	}

	// Check for current frame and calculate percentage
	if t.totalFrames > 0 && !details.HasPercent {
		matches = handbrakeCurrentFrameRe.FindStringSubmatch(line)
		if len(matches) > 1 {
			if currentFrame, err := strconv.Atoi(matches[1]); err == nil {
				details.Percent = (float64(currentFrame) / float64(t.totalFrames)) * 100.0
				details.HasPercent = true
			}
		}
	}

	// Extract framerate information
	matches = handbrakeFramerateRe.FindStringSubmatch(line)
	if len(matches) > 1 {
		if fps, err := strconv.ParseFloat(matches[1], 64); err == nil {
			details.FPS = fps
		}
		// Check if average FPS is also present
		if len(matches) > 2 && matches[2] != "" {
			if avgFPS, err := strconv.ParseFloat(matches[2], 64); err == nil {
				details.AvgFPS = avgFPS
			}
		}
	}

	// Extract ETA
	matches = handbrakeETARe.FindStringSubmatch(line)
	if len(matches) > 1 {
		details.ETA = matches[1]
	}

	return details
}

// ParseProgress extracts the percentage from a HandBrake output line
// It handles both percentage-based and frame-based progress output
func (t *HandBrakeProgressTracker) ParseProgress(line string) (float64, bool) {
	details := t.ParseProgressDetails(line)
	return details.Percent, details.HasPercent
}

// ParseHandBrakeProgress extracts the percentage from a HandBrake output line
// Deprecated: Use HandBrakeProgressTracker for better frame-based progress support
func ParseHandBrakeProgress(line string) (float64, bool) {
	matches := handbrakeProgressRe.FindStringSubmatch(line)
	if len(matches) > 1 {
		percent, err := strconv.ParseFloat(matches[1], 64)
		if err == nil {
			return percent, true
		}
	}
	return 0, false
}

// ParseRsyncProgress extracts the percentage from an rsync output line
func ParseRsyncProgress(line string) (float64, bool) {
	matches := rsyncProgressRe.FindStringSubmatch(line)
	if len(matches) > 1 {
		percent, err := strconv.ParseFloat(matches[1], 64)
		if err == nil {
			return percent, true
		}
	}
	return 0, false
}
