package config

import (
	"fmt"
	"strings"

	"github.com/sirawong/mks/internal/model"
)

var validLanguages = map[string]bool{
	"golang":  true,
	"ts-node": true,
	"ts-next": true,
	"python":  true,
}

var validTSPackageManagers = map[string]bool{
	"pnpm": true,
	"bun":  true,
}

var validFrontendFrameworks = map[string]bool{
	"vite":   true,
	"nextjs": true,
}

var validPythonPackageManagers = map[string]bool{
	"poetry":       true,
	"requirements": true,
}

// Validate checks the ProjectConfig for required fields and consistency.
// Language is NOT required at validation time (prompted interactively if missing).
func Validate(cfg *model.ProjectConfig) error {
	var errs []string

	// Language is optional at load time — if empty, interactive prompt will handle it.
	if cfg.Language != "" {
		if !validLanguages[cfg.Language] {
			errs = append(errs, fmt.Sprintf(
				"language %q is not supported; valid options: golang, ts-node, ts-next, python",
				cfg.Language,
			))
		}
	}

	// Package manager validation
	switch cfg.Language {
	case "ts-node", "ts-next":
		if !validTSPackageManagers[cfg.Spec.PackageManager] {
			errs = append(errs, fmt.Sprintf(
				"package_manager %q is not supported for %s; valid options: pnpm, bun",
				cfg.Spec.PackageManager, cfg.Language,
			))
		}
	case "python":
		if !validPythonPackageManagers[cfg.Spec.PackageManager] {
			errs = append(errs, fmt.Sprintf(
				"package_manager %q is not supported for python; valid options: poetry, requirements",
				cfg.Spec.PackageManager,
			))
		}
	}

	// Frontend framework validation
	if cfg.Language == "ts-next" && cfg.Spec.FrontendFramework != "" {
		if !validFrontendFrameworks[cfg.Spec.FrontendFramework] {
			errs = append(errs, fmt.Sprintf(
				"frontend_framework %q is not supported for ts-next; valid options: vite, nextjs",
				cfg.Spec.FrontendFramework,
			))
		}
	}

	// Language-specific spec validation
	switch cfg.Language {
	case "golang":
		if cfg.Spec.GoVersion == "" {
			errs = append(errs, "spec.go_version is required when language is golang")
		}
	case "ts-node", "ts-next":
		if cfg.Spec.NodeVersion == "" {
			errs = append(errs, "spec.node_version is required when language is ts-node or ts-next")
		}
	case "python":
		if cfg.Spec.PythonVersion == "" {
			errs = append(errs, "spec.python_version is required when language is python")
		}
	}

	// Validate entrypoints if provided
	for i, ep := range cfg.Spec.Entrypoints {
		if ep.Name == "" {
			errs = append(errs, fmt.Sprintf("spec.entrypoints[%d].name is required", i))
		}
		if ep.Path == "" {
			errs = append(errs, fmt.Sprintf("spec.entrypoints[%d].path is required", i))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("config validation failed:\n  - %s", strings.Join(errs, "\n  - "))
	}

	return nil
}
