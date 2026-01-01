package main

import (
	"regexp"
	"strconv"
)

var (
	// HandBrake outputs: "Encoding: task 1 of 1, 23.45 % (45.67 fps, avg 44.32 fps, ETA 00h15m32s)"
	handbrakeProgressRe = regexp.MustCompile(`(\d+\.\d+)\s*%`)

	// rsync outputs various formats, look for percentage
	rsyncProgressRe = regexp.MustCompile(`(\d+)%`)
)

// ParseHandBrakeProgress extracts the percentage from a HandBrake output line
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
