package zentraleupdate

import (
	"regexp"
	"strconv"
	"strings"
)

// Streng: Die Version wird auch Dateiname.
var versionRe = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$`)

// ValidVersion: drei Zahlen, dahinter höchstens ein Zusatz wie „-beta.1“.
func ValidVersion(v string) bool { return len(v) <= 64 && versionRe.MatchString(v) }

// Newer meldet, ob a höher ist als b. Eine Vorabversion (3.4.0-beta.1) liegt unter der fertigen (3.4.0).
// Ungültige Versionen sind nie höher und nie niedriger.
func Newer(a, b string) bool {
	return ValidVersion(a) && ValidVersion(b) && compare(a, b) > 0
}

func compare(a, b string) int {
	na, pa, _ := strings.Cut(a, "-")
	nb, pb, _ := strings.Cut(b, "-")
	if c := compareParts(na, nb); c != 0 {
		return c
	}
	switch {
	case pa == pb:
		return 0
	case pa == "":
		return 1
	case pb == "":
		return -1
	}
	return compareParts(pa, pb)
}

// compareParts vergleicht wie Semver: Zahlen als Zahlen, Zahl vor Text, kürzer vor länger.
func compareParts(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		nx, ex := strconv.ParseUint(x[i], 10, 64)
		ny, ey := strconv.ParseUint(y[i], 10, 64)
		c := 0
		switch {
		case ex == nil && ey == nil && nx != ny:
			c = 1
			if nx < ny {
				c = -1
			}
		case ex == nil && ey == nil:
		case ex == nil:
			c = -1
		case ey == nil:
			c = 1
		default:
			c = strings.Compare(x[i], y[i])
		}
		if c != 0 {
			return c
		}
	}
	return len(x) - len(y)
}
