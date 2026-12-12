package app

import (
	"regexp"
	"strconv"
)

// rsync outputs various formats, look for percentage
var rsyncProgressRe = regexp.MustCompile(`(\d+)%`)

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
