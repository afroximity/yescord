// Package version holds the build version (overridden with -ldflags -X).
package version

import (
	"strconv"
	"strings"
)

// Version is the application version, "major.minor.patch".
var Version = "3.0.1"

// Compare returns -1, 0 or 1 when a is older than, equal to or newer than b.
// Non-numeric parts count as 0, so a malformed version never wins.
func Compare(a, b string) int {
	pa, pb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func parse(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	for i, p := range strings.SplitN(v, ".", 3) {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			n = 0
		}
		out[i] = n
	}
	return out
}
