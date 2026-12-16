package api

import "regexp"

func mustRegexp(pattern string) *regexp.Regexp {
	return regexp.MustCompile(pattern)
}
