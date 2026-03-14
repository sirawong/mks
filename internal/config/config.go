package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/sirawong/mks/internal/model"
)

// Load reads the config file at the given path, applies defaults, and validates.
// If the config file does not exist, it returns a default config (language will be empty).
func Load(path string) (*model.ProjectConfig, error) {
	cfg := &model.ProjectConfig{}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			applyDefaults(cfg)
			return cfg, nil
		}
		return nil, fmt.Errorf("failed to read config file %q: %w", path, err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	applyDefaults(cfg)

	if err := Validate(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// configTemplate is the annotated config file with comments describing all options.
const configTemplate = `# mks Project Configuration
# Docs: mks --help
#
# language (required): golang | ts-node | ts-next | python
language: %s

# project_name (optional): defaults to GitHub repo name in CI
# project_name: my-service

# registry (optional): defaults to GitHub vars in CI
# registry: asia-southeast1-docker.pkg.dev/my-project/my-repo

# spec:
#   port: 8080                        # default 8080
#   go_version: "1.24"                # golang only
#   node_version: "22"                # ts-node, ts-next only
#   python_version: "3.13"            # python only
#   package_manager: pnpm             # pnpm | bun (ts) or poetry | requirements (python)
#   frontend_framework: vite          # vite | nextjs (ts-next only, default: vite)
#   entrypoints:                      # multi-binary support
#     - name: server
#       path: ./cmd/server
#     - name: worker
#       path: ./cmd/worker
#   docker_copies:                    # extra COPY in Dockerfile runtime stage
#     - src: templates/
#       dst: /app/templates/

# features:
#   local_lint: true                  # generate lint/formatter config files
#   ci_cd:
#     lint: true
#     test: true
#     sonarqube: false                # generates sonar.yaml
#     pulumi_deploy: true             # default true, set false to skip gcp-deploy-*.yaml
#     migrate_db: false               # generates migrate-db.yaml
#   git_hooks:
#     pre_push: false                 # generates scripts/pre-push.sh (runs lint, test, build)

# overrides:
#   overwrite_dockerfile: true        # set false to skip Dockerfile overwrite
`

// SaveLanguage writes the language field to the config file.
// If the file doesn't exist, creates an annotated config with all options as comments.
// If it exists, updates the language line in-place.
func SaveLanguage(path, language string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		// File doesn't exist — create annotated config
		content := fmt.Sprintf(configTemplate, language)
		return os.WriteFile(path, []byte(content), 0o644)
	}

	// File exists — update language line in-place
	lines := strings.Split(string(data), "\n")
	found := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "language:") {
			lines[i] = "language: " + language
			found = true
			break
		}
	}
	if !found {
		lines = append([]string{"language: " + language}, lines...)
	}

	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

// SavePackageManager writes the package_manager under spec section in the config file.
func SavePackageManager(path, pm string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading config file: %w", err)
	}

	content := string(data)
	lines := strings.Split(content, "\n")

	// Look for existing spec section and insert/update package_manager
	specIdx := -1
	pmIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "spec:" || trimmed == "# spec:" {
			specIdx = i
		}
		if strings.HasPrefix(trimmed, "package_manager:") && specIdx >= 0 {
			pmIdx = i
			break
		}
	}

	if pmIdx >= 0 {
		// Update existing package_manager line
		lines[pmIdx] = "  package_manager: " + pm
	} else if specIdx >= 0 {
		// spec exists but no package_manager — uncomment spec if needed and insert
		if strings.TrimSpace(lines[specIdx]) == "# spec:" {
			lines[specIdx] = "spec:"
		}
		// Insert package_manager after spec:
		newLines := make([]string, 0, len(lines)+1)
		newLines = append(newLines, lines[:specIdx+1]...)
		newLines = append(newLines, "  package_manager: "+pm)
		newLines = append(newLines, lines[specIdx+1:]...)
		lines = newLines
	} else {
		// No spec section — append it
		lines = append(lines, "", "spec:", "  package_manager: "+pm)
	}

	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

// SaveFrontendFramework writes the frontend_framework under spec section in the config file.
func SaveFrontendFramework(path, fw string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading config file: %w", err)
	}

	content := string(data)
	lines := strings.Split(content, "\n")

	// Look for existing spec section and insert/update frontend_framework
	specIdx := -1
	fwIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "spec:" || trimmed == "# spec:" {
			specIdx = i
		}
		if strings.HasPrefix(trimmed, "frontend_framework:") && specIdx >= 0 {
			fwIdx = i
			break
		}
	}

	if fwIdx >= 0 {
		// Update existing frontend_framework line
		lines[fwIdx] = "  frontend_framework: " + fw
	} else if specIdx >= 0 {
		// spec exists but no frontend_framework — uncomment spec if needed and insert
		if strings.TrimSpace(lines[specIdx]) == "# spec:" {
			lines[specIdx] = "spec:"
		}
		// Insert frontend_framework after spec:
		newLines := make([]string, 0, len(lines)+1)
		newLines = append(newLines, lines[:specIdx+1]...)
		newLines = append(newLines, "  frontend_framework: "+fw)
		newLines = append(newLines, lines[specIdx+1:]...)
		lines = newLines
	} else {
		// No spec section — append it
		lines = append(lines, "", "spec:", "  frontend_framework: "+fw)
	}

	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

// FeatureSelection holds the user's feature choices from the interactive prompt.
type FeatureSelection struct {
	LocalLint    bool
	Lint         bool
	Test         bool
	Sonarqube    bool
	PulumiDeploy bool
	MigrateDB    bool
	PrePush      bool
}

// SaveFeatures writes the features section to the config file.
func SaveFeatures(path string, sel FeatureSelection) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading config file: %w", err)
	}

	featuresBlock := fmt.Sprintf(`features:
  local_lint: %t
  ci_cd:
    lint: %t
    test: %t
    sonarqube: %t
    pulumi_deploy: %t
    migrate_db: %t
  git_hooks:
    pre_push: %t`,
		sel.LocalLint, sel.Lint, sel.Test, sel.Sonarqube, sel.PulumiDeploy, sel.MigrateDB, sel.PrePush)

	content := string(data)

	// Replace existing features section or commented section
	lines := strings.Split(content, "\n")
	startIdx := -1
	endIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "features:" || trimmed == "# features:" {
			startIdx = i
			// Find end of section (next top-level key or EOF)
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if t == "" {
					continue
				}
				// Top-level key: not indented and not a comment continuation of features
				if !strings.HasPrefix(lines[j], " ") && !strings.HasPrefix(lines[j], "\t") && !strings.HasPrefix(lines[j], "#") {
					endIdx = j
					break
				}
				// Another top-level comment section
				if (strings.HasPrefix(t, "# ") || !strings.HasPrefix(t, "#")) && !strings.HasPrefix(lines[j], " ") && !strings.HasPrefix(lines[j], "\t") && !strings.HasPrefix(lines[j], "#  ") {
					endIdx = j
					break
				}
			}
			if endIdx == -1 {
				endIdx = len(lines)
			}
			break
		}
	}

	if startIdx >= 0 {
		// Replace existing section
		newLines := make([]string, 0, len(lines))
		newLines = append(newLines, lines[:startIdx]...)
		newLines = append(newLines, featuresBlock)
		newLines = append(newLines, lines[endIdx:]...)
		content = strings.Join(newLines, "\n")
	} else {
		// Append features section
		content = strings.TrimRight(content, "\n") + "\n\n" + featuresBlock + "\n"
	}

	return os.WriteFile(path, []byte(content), 0o644)
}

// configSections are the comment blocks that should exist in the config file.
// Each section has keys to check (both commented and uncommented forms).
var configSections = []struct {
	keys    []string // any of these present means section exists
	content string   // full section to append if missing
}{
	{
		keys: []string{"# spec:", "spec:"},
		content: `
# spec:
#   port: 8080                        # default 8080
#   go_version: "1.24"                # golang only
#   node_version: "22"                # ts-node, ts-next only
#   python_version: "3.13"            # python only
#   package_manager: pnpm             # pnpm | bun (ts) or poetry | requirements (python)
#   frontend_framework: vite          # vite | nextjs (ts-next only, default: vite)
#   entrypoints:                      # multi-entrypoint support
#     - name: server
#       path: ./cmd/server
#   docker_copies:                    # extra COPY in Dockerfile runtime stage
#     - src: templates/
#       dst: /app/templates/`,
	},
	{
		keys: []string{"# features:", "features:"},
		content: `
# features:
#   local_lint: true                  # generate lint/formatter config files
#   ci_cd:
#     lint: true
#     test: true
#     sonarqube: false                # generates sonar.yaml
#     pulumi_deploy: true             # default true, set false to skip gcp-deploy-*.yaml
#     migrate_db: false               # generates migrate-db.yaml
#   git_hooks:
#     pre_push: false                 # generates scripts/pre-push.sh (runs lint, test, build)`,
	},
	{
		keys: []string{"# overrides:", "overrides:"},
		content: `
# overrides:
#   overwrite_dockerfile: true        # set false to skip Dockerfile overwrite`,
	},
}

// sectionExists checks if any of the keys are present in the content (line-by-line).
func sectionExists(content string, keys []string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, key := range keys {
			if trimmed == key {
				return true
			}
		}
	}
	return false
}

// knownTopLevelKeys are the valid top-level YAML keys in the config file.
var knownTopLevelKeys = map[string]bool{
	"language":     true,
	"project_name": true,
	"registry":     true,
	"spec":         true,
	"features":     true,
	"overrides":    true,
}

// AppendNewConfigSections appends any missing config sections to the config file as comments.
// Returns list of unknown top-level keys found.
func AppendNewConfigSections(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	content := string(data)
	var appended bool

	for _, section := range configSections {
		if !sectionExists(content, section.keys) {
			content += section.content + "\n"
			appended = true
		}
	}

	if appended {
		_ = os.WriteFile(path, []byte(content), 0o644)
	}

	// Check for unknown top-level keys
	var unknown []string
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if idx := strings.Index(trimmed, ":"); idx > 0 {
			key := trimmed[:idx]
			// Only check top-level keys (no indentation)
			if line == trimmed && !knownTopLevelKeys[key] {
				unknown = append(unknown, key)
			}
		}
	}

	return unknown
}

func applyDefaults(cfg *model.ProjectConfig) {
	if cfg.Spec.Port == 0 {
		cfg.Spec.Port = 8080
	}

	if cfg.Spec.PackageManager == "" {
		switch cfg.Language {
		case "python":
			cfg.Spec.PackageManager = "poetry"
		default:
			cfg.Spec.PackageManager = "pnpm"
		}
	}

	if len(cfg.Spec.Entrypoints) == 0 {
		cfg.Spec.Entrypoints = []model.Entrypoint{
			{Name: "server", Path: "."},
		}
	}

	// Default frontend framework for ts-next
	if cfg.Language == "ts-next" && cfg.Spec.FrontendFramework == "" {
		cfg.Spec.FrontendFramework = "vite"
	}

	switch cfg.Language {
	case "golang":
		if cfg.Spec.GoVersion == "" {
			cfg.Spec.GoVersion = "1.24"
		}
	case "ts-node", "ts-next":
		if cfg.Spec.NodeVersion == "" {
			cfg.Spec.NodeVersion = "22"
		}
	case "python":
		if cfg.Spec.PythonVersion == "" {
			cfg.Spec.PythonVersion = "3.13"
		}
	}

	// Sonar defaults
	if cfg.Features.CICD.Sonarqube {
		sc := &cfg.Features.CICD.SonarConfig
		if sc.Sources == "" {
			switch cfg.Language {
			case "golang":
				sc.Sources = "."
			case "ts-node", "ts-next":
				sc.Sources = "src"
			case "python":
				sc.Sources = "."
			}
		}
		if sc.Exclusions == "" {
			sc.Exclusions = "**/node_modules/**,**/vendor/**,**/*_test.go,**/test/**,**/dist/**,**/.next/**"
		}
		if sc.TestInclusion == "" {
			switch cfg.Language {
			case "golang":
				sc.TestInclusion = "**/*_test.go"
			case "ts-node", "ts-next":
				sc.TestInclusion = "**/*.test.ts,**/*.spec.ts"
			case "python":
				sc.TestInclusion = "**/test_*.py,**/*_test.py"
			}
		}
		sc.QualityGate = true
	}
}
