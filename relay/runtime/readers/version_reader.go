package readers

import "runtime/debug"

const (
	vcsRevision    = "vcs.revision"
	vcsTime        = "vcs.time"
	vcsModified    = "vcs.modified"
	modifiedSuffix = "+modified"
)

func BuildFacts(release string) (string, string, string) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return release, "", ""
	}
	return vcsFacts(release, info.Settings)
}

func vcsFacts(release string, settings []debug.BuildSetting) (string, string, string) {
	var commit, builtAt string
	modified := false
	for _, s := range settings {
		switch s.Key {
		case vcsRevision:
			commit = s.Value
		case vcsTime:
			builtAt = s.Value
		case vcsModified:
			modified = s.Value == "true"
		default:
			continue
		}
	}
	if modified && commit != "" {
		commit += modifiedSuffix
	}
	return release, commit, builtAt
}
