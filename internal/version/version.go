package version

import "runtime/debug"

// Base is the semantic version prefix for VR Route Assistant.
const Base = "0.0.1"

// Commit and Dirty can be overridden at build time with -ldflags -X.
var (
	Commit = ""
	Dirty  = ""
)

func format(commit string, dirty bool) string {
	if commit == "" {
		return Base + "-dev"
	}
	if len(commit) > 7 {
		commit = commit[:7]
	}
	if dirty {
		return Base + "-" + commit + "-dev"
	}
	return Base + "-" + commit
}

// String returns the build version string, e.g. "0.0.1-88b0ffb", "0.0.1-88b0ffb-dev", or "0.0.1-dev".
func String() string {
	commit := Commit
	dirty := Dirty == "true" || Dirty == "1"
	if commit == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				switch s.Key {
				case "vcs.revision":
					commit = s.Value
				case "vcs.modified":
					if s.Value == "true" {
						dirty = true
					}
				}
			}
		}
	}
	return format(commit, dirty)
}
