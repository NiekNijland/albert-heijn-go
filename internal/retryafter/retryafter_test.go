package retryafter_test

import (
	"testing"
	"time"

	"github.com/NiekNijland/albert-heijn-go/internal/retryafter"
)

func TestParse(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.September, 14, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name   string
		header string
		want   int
		ok     bool
	}{
		{"seconds", "120", 120, true},
		{"zero", "0", 0, true},
		{"huge saturates", "99999999999999999999", 2147483647, true},
		{"http date in the future", "Mon, 14 Sep 2026 12:02:00 GMT", 120, true},
		{"http date in the past", "Mon, 14 Sep 2026 11:00:00 GMT", 0, true},
		{"wrong weekday is not canonical", "Tue, 14 Sep 2026 12:02:00 GMT", 0, false},
		{"empty", "", 0, false},
		{"negative", "-1", 0, false},
		{"decimal", "1.5", 0, false},
		{"garbage", "soon", 0, false},
		{"padded", " 5", 0, false},
		{"far future date saturates", "Fri, 31 Dec 9999 23:59:59 GMT", 2147483647, true},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, ok := retryafter.Parse(test.header, now)
			if got != test.want || ok != test.ok {
				t.Fatalf("Parse(%q) = %d, %v; want %d, %v", test.header, got, ok, test.want, test.ok)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "0", "120", "Mon, 14 Sep 2026 12:02:00 GMT", "99999999999999999999", "-5", "\x00"} {
		f.Add(seed)
	}

	now := time.Date(2026, time.September, 14, 12, 0, 0, 0, time.UTC)

	f.Fuzz(func(t *testing.T, header string) {
		seconds, ok := retryafter.Parse(header, now)
		if seconds < 0 {
			t.Fatalf("negative seconds %d for %q", seconds, header)
		}

		if !ok && seconds != 0 {
			t.Fatalf("seconds %d reported for rejected %q", seconds, header)
		}
	})
}
