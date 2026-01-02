package app

import (
	"testing"
)

func TestHandBrakeProgressTracker_FrameBased(t *testing.T) {
	tracker := NewHandBrakeProgressTracker()

	tests := []struct {
		name           string
		line           string
		wantPercent    float64
		wantOk         bool
		totalFrames    int // expected state after this line
	}{
		{
			name:        "expecting frames line",
			line:        "sync: expecting 31752 video frames",
			wantPercent: 0,
			wantOk:      false,
			totalFrames: 31752,
		},
		{
			name:        "frame progress at 994",
			line:        `sync: "00:00:41.375" (2) at frame 994 time 372747`,
			wantPercent: 3.13,
			wantOk:      true,
			totalFrames: 31752,
		},
		{
			name:        "frame progress at 15876 (50%)",
			line:        `sync: "00:10:30.500" (3) at frame 15876 time 1234567`,
			wantPercent: 50.0,
			wantOk:      true,
			totalFrames: 31752,
		},
		{
			name:        "frame progress at 31752 (100%)",
			line:        `sync: "00:21:00.000" (4) at frame 31752 time 2345678`,
			wantPercent: 100.0,
			wantOk:      true,
			totalFrames: 31752,
		},
		{
			name:        "non-progress line",
			line:        "encavcodec: encoding at CQ 25.00",
			wantPercent: 0,
			wantOk:      false,
			totalFrames: 31752,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPercent, gotOk := tracker.ParseProgress(tt.line)

			if gotOk != tt.wantOk {
				t.Errorf("ParseProgress() gotOk = %v, want %v", gotOk, tt.wantOk)
			}

			if gotOk && !almostEqual(gotPercent, tt.wantPercent, 0.01) {
				t.Errorf("ParseProgress() gotPercent = %v, want %v", gotPercent, tt.wantPercent)
			}

			if tracker.totalFrames != tt.totalFrames {
				t.Errorf("tracker.totalFrames = %v, want %v", tracker.totalFrames, tt.totalFrames)
			}
		})
	}
}

func TestHandBrakeProgressTracker_PercentageBased(t *testing.T) {
	tracker := NewHandBrakeProgressTracker()

	tests := []struct {
		name        string
		line        string
		wantPercent float64
		wantOk      bool
	}{
		{
			name:        "percentage progress",
			line:        "Encoding: task 1 of 1, 23.45 % (45.67 fps, avg 44.32 fps, ETA 00h15m32s)",
			wantPercent: 23.45,
			wantOk:      true,
		},
		{
			name:        "percentage with extra spaces",
			line:        "Encoding: task 1 of 1, 50.00  % (30.00 fps)",
			wantPercent: 50.00,
			wantOk:      true,
		},
		{
			name:        "percentage at 100%",
			line:        "Encoding: task 1 of 1, 100.00 %",
			wantPercent: 100.00,
			wantOk:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPercent, gotOk := tracker.ParseProgress(tt.line)

			if gotOk != tt.wantOk {
				t.Errorf("ParseProgress() gotOk = %v, want %v", gotOk, tt.wantOk)
			}

			if gotOk && !almostEqual(gotPercent, tt.wantPercent, 0.01) {
				t.Errorf("ParseProgress() gotPercent = %v, want %v", gotPercent, tt.wantPercent)
			}
		})
	}
}

func TestHandBrakeProgressTracker_ParseProgressDetails(t *testing.T) {
	tracker := NewHandBrakeProgressTracker()

	tests := []struct {
		name       string
		line       string
		wantDetail HandBrakeProgressDetails
	}{
		{
			name: "full progress line with all details",
			line: "Encoding: task 1 of 1, 23.45 % (45.67 fps, avg 44.32 fps, ETA 00h15m32s)",
			wantDetail: HandBrakeProgressDetails{
				Percent:    23.45,
				FPS:        45.67,
				AvgFPS:     44.32,
				ETA:        "00h15m32s",
				HasPercent: true,
			},
		},
		{
			name: "progress with fps but no average",
			line: "Encoding: task 1 of 1, 50.00 % (30.00 fps, ETA 00h05m10s)",
			wantDetail: HandBrakeProgressDetails{
				Percent:    50.00,
				FPS:        30.00,
				AvgFPS:     0,
				ETA:        "00h05m10s",
				HasPercent: true,
			},
		},
		{
			name: "progress with percentage only",
			line: "Encoding: task 1 of 1, 75.50 %",
			wantDetail: HandBrakeProgressDetails{
				Percent:    75.50,
				FPS:        0,
				AvgFPS:     0,
				ETA:        "",
				HasPercent: true,
			},
		},
		{
			name: "non-progress line",
			line: "encavcodec: encoding at CQ 25.00",
			wantDetail: HandBrakeProgressDetails{
				Percent:    0,
				FPS:        0,
				AvgFPS:     0,
				ETA:        "",
				HasPercent: false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tracker.ParseProgressDetails(tt.line)

			if got.HasPercent != tt.wantDetail.HasPercent {
				t.Errorf("ParseProgressDetails() HasPercent = %v, want %v", got.HasPercent, tt.wantDetail.HasPercent)
			}

			if got.HasPercent && !almostEqual(got.Percent, tt.wantDetail.Percent, 0.01) {
				t.Errorf("ParseProgressDetails() Percent = %v, want %v", got.Percent, tt.wantDetail.Percent)
			}

			if !almostEqual(got.FPS, tt.wantDetail.FPS, 0.01) {
				t.Errorf("ParseProgressDetails() FPS = %v, want %v", got.FPS, tt.wantDetail.FPS)
			}

			if !almostEqual(got.AvgFPS, tt.wantDetail.AvgFPS, 0.01) {
				t.Errorf("ParseProgressDetails() AvgFPS = %v, want %v", got.AvgFPS, tt.wantDetail.AvgFPS)
			}

			if got.ETA != tt.wantDetail.ETA {
				t.Errorf("ParseProgressDetails() ETA = %v, want %v", got.ETA, tt.wantDetail.ETA)
			}
		})
	}
}

func TestParseHandBrakeProgress_Legacy(t *testing.T) {
	tests := []struct {
		name        string
		line        string
		wantPercent float64
		wantOk      bool
	}{
		{
			name:        "percentage progress",
			line:        "Encoding: task 1 of 1, 23.45 % (45.67 fps, avg 44.32 fps, ETA 00h15m32s)",
			wantPercent: 23.45,
			wantOk:      true,
		},
		{
			name:        "no percentage",
			line:        "encavcodec: encoding at CQ 25.00",
			wantPercent: 0,
			wantOk:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPercent, gotOk := ParseHandBrakeProgress(tt.line)

			if gotOk != tt.wantOk {
				t.Errorf("ParseHandBrakeProgress() gotOk = %v, want %v", gotOk, tt.wantOk)
			}

			if gotOk && !almostEqual(gotPercent, tt.wantPercent, 0.01) {
				t.Errorf("ParseHandBrakeProgress() gotPercent = %v, want %v", gotPercent, tt.wantPercent)
			}
		})
	}
}

func TestParseRsyncProgress(t *testing.T) {
	tests := []struct {
		name        string
		line        string
		wantPercent float64
		wantOk      bool
	}{
		{
			name:        "rsync percentage",
			line:        "  1,234,567,890  45%   12.34MB/s    0:01:23",
			wantPercent: 45,
			wantOk:      true,
		},
		{
			name:        "rsync at 100%",
			line:        "  2,345,678,901 100%   15.00MB/s    0:02:30",
			wantPercent: 100,
			wantOk:      true,
		},
		{
			name:        "no percentage",
			line:        "sending incremental file list",
			wantPercent: 0,
			wantOk:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPercent, gotOk := ParseRsyncProgress(tt.line)

			if gotOk != tt.wantOk {
				t.Errorf("ParseRsyncProgress() gotOk = %v, want %v", gotOk, tt.wantOk)
			}

			if gotOk && !almostEqual(gotPercent, tt.wantPercent, 0.01) {
				t.Errorf("ParseRsyncProgress() gotPercent = %v, want %v", gotPercent, tt.wantPercent)
			}
		})
	}
}

// almostEqual checks if two floats are approximately equal within epsilon
func almostEqual(a, b, epsilon float64) bool {
	if a > b {
		return a-b < epsilon
	}
	return b-a < epsilon
}
