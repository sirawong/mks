package doctor

import (
	"os/exec"

	"github.com/sirawong/mks/internal/model"
)

// Dependency describes a required tool and how to install it.
type Dependency struct {
	Name       string // binary name to look up in PATH
	Label      string // display name
	InstallURL string // where to install
}

// MissingDeps returns the list of dependencies that are not found in PATH
// for the given project configuration.
func MissingDeps(cfg *model.ProjectConfig) []Dependency {
	var deps []Dependency

	// Common
	deps = append(deps,
		Dependency{"docker", "Docker", "https://docs.docker.com/get-docker/"},
		Dependency{"make", "Make", "https://www.gnu.org/software/make/"},
		Dependency{"git", "Git", "https://git-scm.com/downloads"},
	)

	// Language-specific
	switch cfg.Language {
	case "golang":
		deps = append(deps,
			Dependency{"go", "Go", "https://go.dev/doc/install"},
			Dependency{"golangci-lint", "golangci-lint", "https://golangci-lint.run/docs/welcome/install/local/"},
		)
	case "ts-node", "ts-next":
		if cfg.Spec.PackageManager == "bun" {
			deps = append(deps,
				Dependency{"bun", "Bun", "https://bun.sh/docs/installation"},
			)
		} else {
			deps = append(deps,
				Dependency{"node", "Node.js", "https://nodejs.org/en/download"},
				Dependency{"pnpm", "pnpm", "https://pnpm.io/installation"},
			)
		}
		deps = append(deps,
			Dependency{"prettier", "Prettier", "https://prettier.io/docs/en/install"},
		)
	case "python":
		deps = append(deps,
			Dependency{"python3", "Python", "https://www.python.org/downloads/"},
			Dependency{"ruff", "Ruff", "https://docs.astral.sh/ruff/installation/"},
		)
		if cfg.Spec.PackageManager != "requirements" {
			deps = append(deps,
				Dependency{"poetry", "Poetry", "https://python-poetry.org/docs/#installation"},
			)
		}
	}

	// Trivy for Dockerfile scanning when user manages Dockerfile
	if !cfg.Overrides.IsOverwriteDockerfile() {
		deps = append(deps,
			Dependency{"trivy", "Trivy (Dockerfile scanner)", "https://trivy.dev/docs/latest/getting-started/installation/"},
		)
	}

	var missing []Dependency
	for _, d := range deps {
		if _, err := exec.LookPath(d.Name); err != nil {
			missing = append(missing, d)
		}
	}

	return missing
}
