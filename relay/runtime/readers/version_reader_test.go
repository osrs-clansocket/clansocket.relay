package readers

import (
	"runtime/debug"
	"testing"
)

func TestBuildFactsReadTheRevisionAndMarkLocalChanges(t *testing.T) {
	release, commit, builtAt := vcsFacts("1.2.3", []debug.BuildSetting{
		{Key: vcsRevision, Value: "abc123"},
		{Key: vcsTime, Value: "2026-10-12T19:22:41Z"},
		{Key: vcsModified, Value: "true"},
	})
	if release != "1.2.3" || commit != "abc123"+modifiedSuffix || builtAt != "2026-10-12T19:22:41Z" {
		t.Fatalf("the build facts read %q %q %q", release, commit, builtAt)
	}

	_, clean, _ := vcsFacts("1.2.3", []debug.BuildSetting{{Key: vcsRevision, Value: "abc123"}, {Key: vcsModified, Value: "false"}})
	if clean != "abc123" {
		t.Fatalf("a clean build reads commit %q, want abc123", clean)
	}
}
