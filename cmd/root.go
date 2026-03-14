package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/sergi/go-diff/diffmatchpatch"
	"github.com/spf13/cobra"

	"github.com/sirawong/mks/internal/config"
	"github.com/sirawong/mks/internal/doctor"
	"github.com/sirawong/mks/internal/generator"
	"github.com/sirawong/mks/internal/model"
	"github.com/sirawong/mks/internal/ui"
	"github.com/sirawong/mks/internal/vcs"
)

var (
	cfgFile string
	verbose bool
	dryRun  bool
)

var languages = []struct {
	key  string
	desc string
}{
	{"golang", "Go (backend)"},
	{"ts-node", "TypeScript Node (backend)"},
	{"ts-next", "TypeScript Frontend (Vite / Next.js)"},
	{"python", "Python (backend)"},
}

var ciFeatures = []struct {
	key  string
	desc string
	def  bool // included in default selection
}{
	{"pulumi_deploy", "GCP deploy via IaC workflows", true},
	{"lint", "Run linter in CI", true},
	{"test", "Run tests in CI", true},
	{"sonarqube", "SonarQube code analysis", false},
	{"migrate_db", "Database migration workflow", false},
	{"pre_push", "Git pre-push hook (lint + test + build)", false},
}

var rootCmd = &cobra.Command{
	Use:   "mks",
	Short: "Internal Engineering Platform CLI",
	Long: `mks (Internal Engineering Platform) — the "Golden Path" CLI.

Just run 'mks' and it works. It reads .mks-config.yaml (or uses smart defaults),
then generates standardized Dockerfiles, Makefiles, CI/CD workflows, lint
configs, and scripts for your project.

Configuration (.mks-config.yaml):

  language:         golang | ts-node | ts-next | python
  project_name:     your-service-name (optional, defaults to GitHub repo name in CI)
  registry:         your-registry-url (optional, defaults to GitHub vars in CI)

  spec:
    go_version:       "1.24"          # for golang
    node_version:     "22"            # for ts-node, ts-next
    python_version:   "3.13"          # for python
    port:             8080            # default 8080
    package_manager:  pnpm | bun | poetry | requirements   # default: pnpm (ts), poetry (python)
    frontend_framework: vite | nextjs                     # ts-next only, default: vite
    entrypoints:                      # multi-entrypoint support (default: [{name: server, path: .}])
      - name: server                  # golang: go build path, ts-node: script path, python: module path
        path: ./cmd/server
      - name: worker
        path: ./cmd/worker
    docker_copies:                    # extra COPY in Dockerfile runtime stage
      - src: templates/
        dst: /app/templates/

  features:
    local_lint:         true          # generate lint/formatter config files
    ci_cd:
      lint:             true
      test:             true
      sonarqube:        false         # generates sonar.yaml when true
      pulumi_deploy:    true          # default true, set false to skip gcp-deploy-*.yaml
      migrate_db:       false         # generates migrate-db.yaml when true
    git_hooks:
      pre_push:         false         # generates scripts/pre-push.sh (runs lint, test, build)

Available languages: golang, ts-node, ts-next, python

Generated files:
  Dockerfile, Makefile            — always overwritten (mks-managed)
  .github/workflows/*.yaml        — always overwritten (mks-managed)
  scripts/*.sh                    — created only if not exist (user-customizable)
  .golangci.yml / .eslintrc.json  — created only if not exist, when local_lint: true
  .gitignore                      — only appends missing patterns, never overwrites

Extend your Makefile by adding targets in Makefile.custom or any *.mk file.
Scripts in ./scripts/ automatically become make targets.`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runRoot,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		ui.PrintError(err.Error())
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().StringVar(&cfgFile, "config", ".mks-config.yaml", "config file path")
	rootCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "enable verbose output")
	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "show changes without writing to disk")
}

func runRoot(cmd *cobra.Command, args []string) error {
	// 1. Print version + check for updates
	if latest, updateAvailable, err := vcs.CheckLatestVersion(vcs.Version); err == nil && updateAvailable {
		ui.PrintBannerWithUpdate(vcs.Version, vcs.Commit, vcs.Date, latest)
	} else {
		ui.PrintBanner(vcs.Version, vcs.Commit, vcs.Date)
	}
	fmt.Fprintln(os.Stderr)

	basePath, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	// 2. Load config (returns defaults if file not found)
	ui.PrintVerbose(verbose, "Loading config from %s", cfgFile)
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}

	// 3. If language is empty, prompt interactively
	if cfg.Language == "" {
		lang, promptErr := promptLanguage()
		if promptErr != nil {
			return promptErr
		}
		cfg.Language = lang

		// Save to config file for next run
		if saveErr := config.SaveLanguage(cfgFile, lang); saveErr != nil {
			ui.PrintWarning(fmt.Sprintf("Could not save language to %s: %s", cfgFile, saveErr))
		} else {
			ui.PrintVerbose(verbose, "Saved language=%s to %s", lang, cfgFile)
		}

		// Prompt package manager for TS and Python
		if lang == "ts-node" || lang == "ts-next" || lang == "python" {
			pm, promptErr := promptPackageManager(lang)
			if promptErr != nil {
				return promptErr
			}
			if saveErr := config.SavePackageManager(cfgFile, pm); saveErr != nil {
				ui.PrintWarning(fmt.Sprintf("Could not save package_manager to %s: %s", cfgFile, saveErr))
			} else {
				ui.PrintVerbose(verbose, "Saved package_manager=%s to %s", pm, cfgFile)
			}
		}

		// Prompt frontend framework for ts-next
		if lang == "ts-next" {
			fw, promptErr := promptFrontendFramework()
			if promptErr != nil {
				return promptErr
			}
			if saveErr := config.SaveFrontendFramework(cfgFile, fw); saveErr != nil {
				ui.PrintWarning(fmt.Sprintf("Could not save frontend_framework to %s: %s", cfgFile, saveErr))
			} else {
				ui.PrintVerbose(verbose, "Saved frontend_framework=%s to %s", fw, cfgFile)
			}
		}

		// Prompt local lint
		localLint, promptErr := promptLocalLint()
		if promptErr != nil {
			return promptErr
		}

		// Prompt CI/CD features
		sel, promptErr := promptFeatures()
		if promptErr != nil {
			return promptErr
		}
		sel.LocalLint = localLint
		if saveErr := config.SaveFeatures(cfgFile, sel); saveErr != nil {
			ui.PrintWarning(fmt.Sprintf("Could not save features to %s: %s", cfgFile, saveErr))
		} else {
			ui.PrintVerbose(verbose, "Saved features to %s", cfgFile)
		}

		// Re-load to apply language-specific defaults and validate
		cfg, err = config.Load(cfgFile)
		if err != nil {
			return err
		}
	}

	// Append any new config sections and check for unknown keys
	if unknownKeys := config.AppendNewConfigSections(cfgFile); len(unknownKeys) > 0 {
		ui.PrintWarning(fmt.Sprintf("Unknown config keys found: %s — please check your %s", strings.Join(unknownKeys, ", "), cfgFile))
	}

	ui.PrintVerbose(verbose, "Config: language=%s project=%s", cfg.Language, cfg.ProjectName)

	// 4. Render all templates
	ui.PrintVerbose(verbose, "Rendering templates...")
	results, err := generator.Render(cfg)
	if err != nil {
		return fmt.Errorf("template rendering failed: %w", err)
	}
	ui.PrintVerbose(verbose, "Rendered %d files", len(results))

	// 5. Dry-run mode
	if dryRun {
		return runDryRun(basePath, results)
	}

	// 6. Write files + install git hooks
	if err := runWrite(basePath, results, cfg); err != nil {
		return err
	}

	// 7. Check for missing dependencies
	missing := doctor.MissingDeps(cfg)
	if len(missing) > 0 {
		var deps []ui.DepInfo
		for _, d := range missing {
			deps = append(deps, ui.DepInfo{Label: d.Label, InstallURL: d.InstallURL})
		}
		fmt.Fprintln(os.Stderr)
		ui.PrintMissingDeps(deps)
	}

	// 8. Auto-scan Dockerfile with trivy when user manages it
	if !cfg.Overrides.IsOverwriteDockerfile() {
		dockerfilePath := filepath.Join(basePath, "Dockerfile")
		if _, err := os.Stat(dockerfilePath); err == nil {
			if trivyPath, err := exec.LookPath("trivy"); err == nil {
				fmt.Fprintln(os.Stderr)
				ui.PrintInfo("Scanning Dockerfile with trivy...")
				trivyCmd := exec.Command(trivyPath, "fs", "--scanners", "misconfig", dockerfilePath)
				trivyCmd.Stdout = os.Stderr
				trivyCmd.Stderr = os.Stderr
				if err := trivyCmd.Run(); err != nil {
					ui.PrintWarning(fmt.Sprintf("trivy scan exited with error: %s", err))
				}
			}
		}
	}

	return nil
}

func promptLanguage() (string, error) {
	var options []huh.Option[string]
	for _, l := range languages {
		options = append(options, huh.NewOption(fmt.Sprintf("%s  —  %s", l.key, l.desc), l.key))
	}

	var selected string
	err := huh.NewSelect[string]().
		Title("Select your stack").
		Options(options...).
		Value(&selected).
		Run()
	if err != nil {
		return "", fmt.Errorf("language selection: %w", err)
	}

	return selected, nil
}

func promptLocalLint() (bool, error) {
	selected := true
	err := huh.NewSelect[bool]().
		Title("Generate local lint/formatter configs?").
		Description("Creates .golangci.yml / .eslintrc.json / ruff.toml / .prettierrc.json").
		Options(
			huh.NewOption("Yes  —  Generate lint & formatter config files", true).Selected(true),
			huh.NewOption("No   —  Skip, I'll configure linting myself", false),
		).
		Value(&selected).
		Run()
	if err != nil {
		return false, fmt.Errorf("local lint selection: %w", err)
	}

	return selected, nil
}

func promptPackageManager(lang string) (string, error) {
	var options []huh.Option[string]

	switch lang {
	case "ts-node", "ts-next":
		options = []huh.Option[string]{
			huh.NewOption("pnpm  —  Fast, disk-efficient (recommended)", "pnpm"),
			huh.NewOption("bun   —  All-in-one JS runtime + package manager", "bun"),
		}
	case "python":
		options = []huh.Option[string]{
			huh.NewOption("poetry        —  Dependency management + virtualenv (recommended)", "poetry"),
			huh.NewOption("requirements  —  pip + requirements.txt", "requirements"),
		}
	}

	var selected string
	err := huh.NewSelect[string]().
		Title("Select package manager").
		Options(options...).
		Value(&selected).
		Run()
	if err != nil {
		return "", fmt.Errorf("package manager selection: %w", err)
	}

	return selected, nil
}

func promptFrontendFramework() (string, error) {
	var selected string
	err := huh.NewSelect[string]().
		Title("Select frontend framework").
		Options(
			huh.NewOption("vite    —  Vite + React SPA with nginx (recommended)", "vite"),
			huh.NewOption("nextjs  —  Next.js standalone server", "nextjs"),
		).
		Value(&selected).
		Run()
	if err != nil {
		return "", fmt.Errorf("frontend framework selection: %w", err)
	}

	return selected, nil
}

func promptFeatures() (config.FeatureSelection, error) {
	var options []huh.Option[string]
	for _, f := range ciFeatures {
		options = append(options, huh.NewOption(fmt.Sprintf("%-16s — %s", f.key, f.desc), f.key))
	}

	// Pre-select defaults
	var selected []string
	for _, f := range ciFeatures {
		if f.def {
			selected = append(selected, f.key)
		}
	}

	err := huh.NewMultiSelect[string]().
		Title("Select CI/CD features").
		Description("↑/↓ navigate • space toggle • enter confirm").
		Options(options...).
		Value(&selected).
		Run()
	if err != nil {
		return config.FeatureSelection{}, fmt.Errorf("feature selection: %w", err)
	}

	selectedMap := make(map[string]bool)
	for _, s := range selected {
		selectedMap[s] = true
	}

	return config.FeatureSelection{
		Lint:         selectedMap["lint"],
		Test:         selectedMap["test"],
		Sonarqube:    selectedMap["sonarqube"],
		PulumiDeploy: selectedMap["pulumi_deploy"],
		MigrateDB:    selectedMap["migrate_db"],
		PrePush:      selectedMap["pre_push"],
	}, nil
}

func runDryRun(basePath string, results []generator.RenderResult) error {
	ui.PrintInfo("Dry-run mode: showing changes without writing to disk")
	fmt.Fprintln(os.Stderr)

	var fileResults []ui.FileResult

	for _, r := range results {
		existing := generator.ReadExistingFile(basePath, r.OutputPath)

		switch r.Mode {
		case generator.ModeCreateOnly:
			if existing != "" {
				fileResults = append(fileResults, ui.FileResult{
					Path:   r.OutputPath,
					Status: ui.StatusSkipped,
				})
				continue
			}
		case generator.ModeAppend:
			// Show what would be appended
			missing := generator.MissingPatterns(existing, r.Content)
			if missing == "" {
				fileResults = append(fileResults, ui.FileResult{
					Path:   r.OutputPath,
					Status: ui.StatusSkipped,
				})
				continue
			}
			fileResults = append(fileResults, ui.FileResult{
				Path:   r.OutputPath,
				Status: ui.StatusUpdated,
			})
			ui.PrintDiff(r.OutputPath, "+"+strings.ReplaceAll(strings.TrimRight(missing, "\n"), "\n", "\n+"))
			continue
		}

		if existing == r.Content {
			fileResults = append(fileResults, ui.FileResult{
				Path:   r.OutputPath,
				Status: ui.StatusSkipped,
			})
			continue
		}

		status := ui.StatusCreated
		if existing != "" {
			status = ui.StatusUpdated
		}

		fileResults = append(fileResults, ui.FileResult{
			Path:   r.OutputPath,
			Status: status,
		})

		dmp := diffmatchpatch.New()
		diffs := dmp.DiffMain(existing, r.Content, false)
		diffText := dmp.DiffPrettyText(diffs)
		if diffText != "" {
			ui.PrintDiff(r.OutputPath, generateUnifiedDiff(existing, r.Content))
		}
	}

	fmt.Fprintln(os.Stderr)
	ui.PrintSyncSummary(fileResults)
	return nil
}

func runWrite(basePath string, results []generator.RenderResult, cfg *model.ProjectConfig) error {
	// Ensure .gitignore has mks backup patterns
	if err := generator.EnsureGitignore(basePath); err != nil {
		ui.PrintWarning(fmt.Sprintf("Could not update .gitignore: %s", err))
	}

	var backups []*generator.BackupRecord
	var fileResults []ui.FileResult

	for _, r := range results {
		existing := generator.ReadExistingFile(basePath, r.OutputPath)

		switch r.Mode {
		case generator.ModeCreateOnly:
			if existing != "" {
				fileResults = append(fileResults, ui.FileResult{
					Path:   r.OutputPath,
					Status: ui.StatusSkipped,
				})
				ui.PrintVerbose(verbose, "Skipped (create-only, exists): %s", r.OutputPath)
				continue
			}
		case generator.ModeAppend:
			missing := generator.MissingPatterns(existing, r.Content)
			if missing == "" {
				fileResults = append(fileResults, ui.FileResult{
					Path:   r.OutputPath,
					Status: ui.StatusSkipped,
				})
				ui.PrintVerbose(verbose, "Skipped (all patterns present): %s", r.OutputPath)
				continue
			}
			if err := generator.AppendToFile(basePath, r.OutputPath, missing); err != nil {
				ui.PrintError(fmt.Sprintf("Append failed for %s: %s", r.OutputPath, err))
				return err
			}
			fileResults = append(fileResults, ui.FileResult{
				Path:   r.OutputPath,
				Status: ui.StatusUpdated,
			})
			ui.PrintVerbose(verbose, "Appended patterns: %s", r.OutputPath)
			continue
		}

		// ModeOverwrite (default)
		if existing == r.Content {
			fileResults = append(fileResults, ui.FileResult{
				Path:   r.OutputPath,
				Status: ui.StatusSkipped,
			})
			ui.PrintVerbose(verbose, "Skipped (unchanged): %s", r.OutputPath)
			continue
		}

		status := ui.StatusCreated
		if existing != "" {
			status = ui.StatusUpdated
		}

		rec, err := generator.BackupFile(basePath, r.OutputPath)
		if err != nil {
			ui.PrintError(fmt.Sprintf("Backup failed for %s: %s", r.OutputPath, err))
			if rbErr := generator.Rollback(backups); rbErr != nil {
				ui.PrintError(fmt.Sprintf("Rollback failed: %s", rbErr))
			} else {
				ui.PrintWarning("Rollback completed successfully")
			}
			return err
		}
		backups = append(backups, rec)

		if err := generator.WriteFile(basePath, r.OutputPath, r.Content); err != nil {
			ui.PrintError(fmt.Sprintf("Write failed for %s: %s", r.OutputPath, err))
			if rbErr := generator.Rollback(backups); rbErr != nil {
				ui.PrintError(fmt.Sprintf("Rollback failed: %s", rbErr))
			} else {
				ui.PrintWarning("Rollback completed successfully")
			}
			return err
		}

		fileResults = append(fileResults, ui.FileResult{
			Path:   r.OutputPath,
			Status: status,
		})
		ui.PrintVerbose(verbose, "Wrote: %s", r.OutputPath)
	}

	fmt.Fprintln(os.Stderr)
	ui.PrintSyncSummary(fileResults)

	// Remove stale hook scripts whose feature flags are now disabled
	for _, stale := range generator.StaleScripts(cfg) {
		removed, err := generator.RemoveFile(basePath, stale)
		if err != nil {
			ui.PrintWarning(fmt.Sprintf("Could not remove stale script %s: %s", stale, err))
		} else if removed {
			ui.PrintVerbose(verbose, "Removed stale script: %s", stale)
		}
	}

	// Always run InstallGitHooks — installs active hooks and cleans up stale ones
	hooks, err := generator.InstallGitHooks(basePath)
	if err != nil {
		ui.PrintWarning(fmt.Sprintf("Could not install git hooks: %s", err))
	} else if len(hooks) > 0 {
		for _, h := range hooks {
			ui.PrintVerbose(verbose, "Installed git hook: %s", h)
		}
		ui.PrintInfo(fmt.Sprintf("Installed %d git hook(s): %s", len(hooks), strings.Join(hooks, ", ")))
	}

	return nil
}

func generateUnifiedDiff(old, new string) string {
	dmp := diffmatchpatch.New()
	a, b, c := dmp.DiffLinesToChars(old, new)
	diffs := dmp.DiffMain(a, b, false)
	diffs = dmp.DiffCharsToLines(diffs, c)
	diffs = dmp.DiffCleanupSemantic(diffs)

	var result string
	for _, d := range diffs {
		lines := d.Text
		switch d.Type {
		case diffmatchpatch.DiffInsert:
			for _, line := range splitLines(lines) {
				result += "+" + line + "\n"
			}
		case diffmatchpatch.DiffDelete:
			for _, line := range splitLines(lines) {
				result += "-" + line + "\n"
			}
		case diffmatchpatch.DiffEqual:
			for _, line := range splitLines(lines) {
				result += " " + line + "\n"
			}
		}
	}
	return result
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := range len(s) {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
