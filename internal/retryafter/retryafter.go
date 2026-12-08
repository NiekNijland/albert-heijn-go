// Package retryafter parses the Retry-After header.
package retryafter

import (
	"math"
	"net/http"
	"time"
)

const decimalBase = 10

// Parse reads a Retry-After value that is either a number of seconds or an RFC 7231 HTTP date,
// and returns the whole seconds to wait. A date in the past gives 0. It returns false for any
// other value, including the empty string and dates that are not in the canonical IMF-fixdate
// form.
func Parse(header string, now time.Time) (int, bool) {
	if header == "" {
		return 0, false
	}

	if isDigits(header) {
		return parseSeconds(header), true
	}

	date, err := time.Parse(http.TimeFormat, header)
	if err != nil || date.Format(http.TimeFormat) != header {
		return 0, false
	}

	return int(max(0, min(date.Unix()-now.Unix(), math.MaxInt32))), true
}

func isDigits(text string) bool {
	for index := range len(text) {
		if text[index] < '0' || text[index] > '9' {
			return false
		}
	}

	return text != ""
}

func parseSeconds(digits string) int {
	seconds := 0

	for index := range len(digits) {
		seconds = seconds*decimalBase + int(digits[index]-'0')
		if seconds >= math.MaxInt32 {
			return math.MaxInt32
		}
	}

	return seconds
}
