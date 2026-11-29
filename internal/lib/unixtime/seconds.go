// Package unixtime encodes log filter boundaries as Unix seconds.
package unixtime

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Format preserves fractional seconds from older, precise search links.
func Format(t time.Time) string {
	sec, ns := t.Unix(), t.Nanosecond()
	if ns == 0 {
		return strconv.FormatInt(sec, 10)
	}
	sign := ""
	if sec < 0 {
		sign, sec, ns = "-", -(sec + 1), 1_000_000_000-ns
	}
	return strings.TrimRight(fmt.Sprintf("%s%d.%09d", sign, sec, ns), "0")
}

// Parse reads Unix seconds with up to nine fractional digits.
func Parse(value string) (time.Time, error) {
	whole, fraction, hasFraction := strings.Cut(value, ".")
	sec, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || sec < (time.Time{}).Unix() || sec >= time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC).Unix() {
		return time.Time{}, fmt.Errorf("invalid Unix seconds %q", value)
	}
	var ns int64
	if hasFraction {
		if len(fraction) == 0 || len(fraction) > 9 {
			return time.Time{}, fmt.Errorf("invalid fractional seconds %q", fraction)
		}
		n, err := strconv.ParseUint(fraction+strings.Repeat("0", 9-len(fraction)), 10, 32)
		if err != nil {
			return time.Time{}, err
		}
		ns = int64(n)
		if strings.HasPrefix(whole, "-") {
			ns = -ns
		}
	}
	return time.Unix(sec, ns).UTC(), nil
}
