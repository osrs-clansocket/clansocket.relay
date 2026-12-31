package predicates

import (
	"strconv"
	"strings"
)

const versionParts = 3

func VersionAtLeast(version, minimum string) bool {
	have, ok := versionNumbers(version)
	if !ok {
		return false
	}
	want, ok := versionNumbers(minimum)
	if !ok {
		return false
	}
	for i := range versionParts {
		if have[i] != want[i] {
			return have[i] > want[i]
		}
	}
	return true
}

func AnyVersionAtLeast(versions []string, minimum string) bool {
	for _, v := range versions {
		if VersionAtLeast(v, minimum) {
			return true
		}
	}
	return false
}

func versionNumbers(version string) ([versionParts]int, bool) {
	var out [versionParts]int
	core, _, _ := strings.Cut(version, "-")
	parts := strings.Split(core, ".")
	if len(parts) != versionParts {
		return out, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
