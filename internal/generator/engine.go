package generator

import (
	"bytes"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"text/template"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/sirawong/mks/internal/model"
	"github.com/sirawong/mks/templates"
)

// templateFuncs provides custom functions available in all templates.
var templateFuncs = template.FuncMap{
	"lower":    strings.ToLower,
	"upper":    strings.ToUpper,
	"title":    cases.Title(language.English).String,
	"contains": strings.Contains,
	"replace":  strings.ReplaceAll,
	"default": func(def, val string) string {
		if val == "" {
			return def
		}
		return val
	},
	"trimSuffix": strings.TrimSuffix,
	"trimPrefix": strings.TrimPrefix,
}

// languageDirMap maps the language field to the template directory name.
var languageDirMap = map[string]string{
	"golang":  "be-golang",
	"python":  "be-python",
	"ts-node": "be-ts-node",
	"ts-next": "fe-ts-next",
}

// WriteMode controls how a rendered file is written to disk.
type WriteMode int

const (
	ModeOverwrite  WriteMode = iota // Always overwrite (Dockerfile, Makefile, CI)
	ModeCreateOnly                  // Create only if file does not exist (lint configs, scripts)
	ModeAppend                      // Append missing patterns (.gitignore)
)

// RenderResult holds the output path, rendered content, and write mode for a single file.
type RenderResult struct {
	OutputPath string
	Content    string
	Mode       WriteMode
}

// createOnlyFiles maps output paths to ModeCreateOnly.
var createOnlyFiles = map[string]bool{
	".golangci.yml":      true,
	"eslint.config.js":   true,
	"ruff.toml":          true,
	"prettier.config.js": true,
	".prettierignore":    true,
	"tsconfig.json":      true,
	"vite.config.js":     true,
	"components.json":    true,
	"nginx.conf":         true,
}

// viteOnlyFiles are files that should only be rendered when FrontendFramework is "vite".
var viteOnlyFiles = map[string]bool{
	"nginx.conf": true,
}

// sonarFiles are CreateOnly files that only render when sonarqube feature is enabled.
var sonarFiles = map[string]bool{
	"sonar-project.properties": true,
}

// StaleScripts returns output paths of hook scripts that are mks-managed
// but should no longer exist because their feature flag is disabled.
func StaleScripts(cfg *model.ProjectConfig) []string {
	var stale []string
	if !cfg.Features.GitHooks.PrePush {
		stale = append(stale, "scripts/pre-push.sh")
	}
	return stale
}

// Render generates all files for the given project configuration.
func Render(cfg *model.ProjectConfig) ([]RenderResult, error) {
	var results []RenderResult

	// 1. Language-specific templates (Dockerfile, Makefile, lint configs)
	langDir, ok := languageDirMap[cfg.Language]
	if !ok {
		return nil, fmt.Errorf("unsupported language: %s", cfg.Language)
	}

	langResults, err := renderDir(langDir, ".", cfg)
	if err != nil {
		return nil, fmt.Errorf("rendering %s templates: %w", langDir, err)
	}
	results = append(results, langResults...)

	// 2. Shared templates (excluding .gitignore — handled separately as append)
	sharedResults, err := renderDir("shared", ".", cfg)
	if err != nil {
		return nil, fmt.Errorf("rendering shared templates: %w", err)
	}
	results = append(results, sharedResults...)

	// 3. .gitignore as ModeAppend
	gitignoreContent, err := renderFile("shared/.gitignore.tmpl", cfg)
	if err != nil {
		return nil, fmt.Errorf("rendering .gitignore: %w", err)
	}
	results = append(results, RenderResult{
		OutputPath: ".gitignore",
		Content:    gitignoreContent,
		Mode:       ModeAppend,
	})

	// 4. Vite-only templates (entrypoint.sh — CreateOnly, only when FrontendFramework == "vite")
	if cfg.Language == "ts-next" && cfg.Spec.FrontendFramework == "vite" {
		entrypointContent, err := renderFile("fe-ts-next/scripts/entrypoint.sh.tmpl", cfg)
		if err != nil {
			return nil, fmt.Errorf("rendering entrypoint.sh: %w", err)
		}
		results = append(results, RenderResult{
			OutputPath: "scripts/entrypoint.sh",
			Content:    entrypointContent,
			Mode:       ModeCreateOnly,
		})
	}

	// 5. mks-setup.sh as ModeOverwrite (always generated)
	mksSetupContent, err := renderFile("shared/scripts/mks-setup.sh.tmpl", cfg)
	if err != nil {
		return nil, fmt.Errorf("rendering mks-setup.sh: %w", err)
	}
	results = append(results, RenderResult{
		OutputPath: "scripts/mks-setup.sh",
		Content:    mksSetupContent,
		Mode:       ModeOverwrite,
	})

	// 6. Script templates (CreateOnly, only when git_hooks features are enabled)
	if cfg.Features.GitHooks.PrePush {
		scriptResults, err := renderScriptTemplates(cfg)
		if err != nil {
			return nil, fmt.Errorf("rendering script templates: %w", err)
		}
		results = append(results, scriptResults...)
	}

	// 7. CI templates (feature-flag driven)
	ciResults, err := renderCITemplates(cfg)
	if err != nil {
		return nil, fmt.Errorf("rendering CI templates: %w", err)
	}
	results = append(results, ciResults...)

	return results, nil
}

// renderDir renders all .tmpl files in a template directory.
func renderDir(dir, outputBase string, cfg *model.ProjectConfig) ([]RenderResult, error) {
	var results []RenderResult

	err := fs.WalkDir(templates.TemplateFS, dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".tmpl") {
			return nil
		}

		// Skip .gitignore.tmpl in shared — rendered separately with ModeAppend
		// Skip scripts/ in shared — rendered separately with conditional logic
		if dir == "shared" && (strings.Contains(path, ".gitignore") || strings.Contains(path, "scripts/")) {
			return nil
		}

		// Skip scripts/ in fe-ts-next — rendered separately with conditional logic
		if dir == "fe-ts-next" && strings.Contains(path, "scripts/") {
			return nil
		}

		content, err := renderFile(path, cfg)
		if err != nil {
			return fmt.Errorf("rendering %s: %w", path, err)
		}

		relPath := strings.TrimPrefix(path, dir+"/")
		outputPath := filepath.Join(outputBase, strings.TrimSuffix(relPath, ".tmpl"))

		mode := ModeOverwrite
		baseName := filepath.Base(outputPath)

		// Sonar files: only render when sonarqube feature is enabled
		if sonarFiles[baseName] {
			if !cfg.Features.CICD.Sonarqube {
				return nil
			}
			mode = ModeCreateOnly
		}

		// Skip Vite-only files when using Next.js framework
		if viteOnlyFiles[baseName] && cfg.Spec.FrontendFramework == "nextjs" {
			return nil
		}

		if createOnlyFiles[baseName] {
			// Skip lint/formatter configs when local_lint is disabled
			// (nginx.conf is not a lint config, so allow it through)
			if !cfg.Features.LocalLint && !viteOnlyFiles[baseName] {
				return nil
			}
			mode = ModeCreateOnly
		}
		// Respect overwrite_dockerfile: false override
		if filepath.Base(outputPath) == "Dockerfile" && !cfg.Overrides.IsOverwriteDockerfile() {
			mode = ModeCreateOnly
		}

		results = append(results, RenderResult{
			OutputPath: outputPath,
			Content:    content,
			Mode:       mode,
		})
		return nil
	})

	return results, err
}

// renderScriptTemplates renders script templates as CreateOnly.
func renderScriptTemplates(cfg *model.ProjectConfig) ([]RenderResult, error) {
	var results []RenderResult

	scriptTemplates := []string{
		"shared/scripts/pre-push.sh.tmpl",
	}

	for _, tmplPath := range scriptTemplates {
		content, err := renderFile(tmplPath, cfg)
		if err != nil {
			return nil, fmt.Errorf("rendering %s: %w", tmplPath, err)
		}

		relPath := strings.TrimPrefix(tmplPath, "shared/")
		outputPath := strings.TrimSuffix(relPath, ".tmpl")

		results = append(results, RenderResult{
			OutputPath: outputPath,
			Content:    content,
			Mode:       ModeCreateOnly,
		})
	}

	return results, nil
}

// renderCITemplates selects and renders CI templates based on feature flags.
func renderCITemplates(cfg *model.ProjectConfig) ([]RenderResult, error) {
	var results []RenderResult

	// Always include these CI workflows
	alwaysInclude := []string{
		"ci/pr-review-ci.yaml.tmpl",
		"ci/pr-review-notify.yaml.tmpl",
		"ci/pr-review-status-notify.yaml.tmpl",
		"ci/pr-review-dm-reminder.yaml.tmpl",
	}

	// Deploy workflows (default on, opt-out with pulumi_deploy: false)
	if cfg.Features.CICD.IsPulumiDeploy() {
		alwaysInclude = append(alwaysInclude,
			"ci/gcp-deploy-non-prd.yaml.tmpl",
			"ci/gcp-deploy-prd.yaml.tmpl",
		)
	}

	// Flag-gated workflows
	if cfg.Features.CICD.Sonarqube {
		alwaysInclude = append(alwaysInclude, "ci/sonar.yaml.tmpl")
	}
	if cfg.Features.CICD.MigrateDB {
		alwaysInclude = append(alwaysInclude, "ci/migrate-db.yaml.tmpl")
	}

	for _, tmplPath := range alwaysInclude {
		content, err := renderFile(tmplPath, cfg)
		if err != nil {
			return nil, fmt.Errorf("rendering %s: %w", tmplPath, err)
		}

		filename := strings.TrimSuffix(filepath.Base(tmplPath), ".tmpl")
		outputPath := filepath.Join(".github", "workflows", filename)

		results = append(results, RenderResult{
			OutputPath: outputPath,
			Content:    content,
			Mode:       ModeOverwrite,
		})
	}

	return results, nil
}

// renderFile renders a single template file with the given config.
func renderFile(path string, cfg *model.ProjectConfig) (string, error) {
	data, err := templates.TemplateFS.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading template %s: %w", path, err)
	}

	tmpl, err := template.New(filepath.Base(path)).Funcs(templateFuncs).Parse(string(data))
	if err != nil {
		return "", fmt.Errorf("parsing template %s: %w", path, err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, cfg); err != nil {
		return "", fmt.Errorf("executing template %s: %w", path, err)
	}

	return buf.String(), nil
}
