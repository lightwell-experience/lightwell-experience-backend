package external_repos

import (
	"fmt"
	"regexp"
	"strings"
)

// versionSplitRE matches the separator immediately before the first rhlw marker.
var versionSplitRE = regexp.MustCompile(`(?i)[.+-]rhlw`)

// splitVersion splits version on the first case-insensitive "rhlw" marker
// preceded by '.', '-', or '+'. upstream is the text before that separator.
// release is the marker through the end of version. With no marker, upstream
// is version and release is empty.
func splitVersion(version string) (upstream, release string) {
	loc := versionSplitRE.FindStringIndex(version)
	if loc == nil {
		return version, ""
	}
	return version[:loc[0]], version[loc[0]+1:]
}

func mavenPURL(group, name, version string) string {
	return fmt.Sprintf("pkg:maven/%s/%s@%s", group, name, version)
}

func pythonPURL(name, version string) string {
	return fmt.Sprintf("pkg:pypi/%s@%s", name, version)
}

// normalizePythonName applies PEP 503 normalization: lowercase, and each run of
// '-', '_', or '.' becomes one '-'.
func normalizePythonName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	separatorWritten := false
	for _, ch := range strings.ToLower(name) {
		if ch == '-' || ch == '_' || ch == '.' {
			if !separatorWritten {
				b.WriteByte('-')
				separatorWritten = true
			}
			continue
		}
		b.WriteRune(ch)
		separatorWritten = false
	}
	return b.String()
}
