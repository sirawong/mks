package vcs

import (
	"context"
	"os/exec"
	"runtime/debug"
	"sort"
	"strings"
	"time"
)

// BuildInfo holds version metadata injected at build time via ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func init() {
	// When installed via `go install pkg@version`, ldflags aren't set so Version stays "dev".
	// Fall back to the module version embedded by Go in debug.BuildInfo.
	if Version != "dev" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		Version = v
	}
}

// CheckLatestVersion checks the remote repo for a newer tag via git+SSH.
// Returns silently on any error to avoid blocking the CLI.
func CheckLatestVersion(currentVersion string) (latest string, updateAvailable bool, err error) {
	if currentVersion == "" || currentVersion == "dev" || strings.HasPrefix(currentVersion, "snapshot-") {
		return "", false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "git", "ls-remote", "--tags", "--refs", "https://github.com/sirawong/mks.git").Output()
	if err != nil {
		return "", false, nil
	}

	// Parse tags from output like: "<sha>\trefs/tags/v1.0.0"
	var tags []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		ref := strings.TrimPrefix(parts[1], "refs/tags/")
		if strings.HasPrefix(ref, "v") {
			tags = append(tags, ref)
		}
	}

	if len(tags) == 0 {
		return "", false, nil
	}

	sort.Strings(tags)
	latestTag := tags[len(tags)-1]

	remote := strings.TrimPrefix(latestTag, "v")
	current := strings.TrimPrefix(currentVersion, "v")

	if remote != current {
		return latestTag, true, nil
	}

	return "", false, nil
}
