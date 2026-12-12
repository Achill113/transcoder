package app

import (
	"testing"
)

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
