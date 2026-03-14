package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	backupDir      = ".mks/backups"
	gitignoreFile  = ".gitignore"
	gitignoreEntry = "\n# mks backups\n.mks\n*.bak\n"
)

// BackupRecord tracks a single file backup for rollback purposes.
type BackupRecord struct {
	OriginalPath string
	BackupPath   string
	WasNew       bool // true if file didn't exist before (no backup needed)
}

// BackupFile creates a backup of an existing file before overwriting.
// If the file does not exist, it returns a record marked as new.
func BackupFile(basePath, relPath string) (*BackupRecord, error) {
	fullPath := filepath.Join(basePath, relPath)

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		return &BackupRecord{
			OriginalPath: fullPath,
			WasNew:       true,
		}, nil
	}

	// Create backup directory
	backupBase := filepath.Join(basePath, backupDir)
	if err := os.MkdirAll(backupBase, 0o755); err != nil {
		return nil, fmt.Errorf("creating backup directory: %w", err)
	}

	// Generate backup filename: [filename].bak_[timestamp]
	timestamp := time.Now().Format("20060102_150405")
	backupName := fmt.Sprintf("%s.bak_%s", filepath.Base(relPath), timestamp)
	backupPath := filepath.Join(backupBase, backupName)

	// Copy the original file
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("reading file for backup %q: %w", fullPath, err)
	}

	if err := os.WriteFile(backupPath, data, 0o644); err != nil {
		return nil, fmt.Errorf("writing backup %q: %w", backupPath, err)
	}

	return &BackupRecord{
		OriginalPath: fullPath,
		BackupPath:   backupPath,
		WasNew:       false,
	}, nil
}

// WriteFile atomically writes content to a file, creating parent directories as needed.
func WriteFile(basePath, relPath, content string) error {
	fullPath := filepath.Join(basePath, relPath)

	// Ensure parent directory exists
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating directory %q: %w", dir, err)
	}

	// Write to a temp file first, then rename (atomic on same filesystem)
	tmpPath := fullPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("writing temp file %q: %w", tmpPath, err)
	}

	if err := os.Rename(tmpPath, fullPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("renaming %q to %q: %w", tmpPath, fullPath, err)
	}

	return nil
}

// AppendToFile appends content to a file, creating it if needed.
func AppendToFile(basePath, relPath, content string) error {
	fullPath := filepath.Join(basePath, relPath)

	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating directory %q: %w", dir, err)
	}

	f, err := os.OpenFile(fullPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening %q: %w", fullPath, err)
	}
	defer f.Close()

	if _, err := f.WriteString(content); err != nil {
		return fmt.Errorf("writing to %q: %w", fullPath, err)
	}

	return nil
}

// MissingPatterns returns the lines from templateContent that are not present in existing.
// Each non-empty line is checked. Returns a string of missing lines to append.
func MissingPatterns(existing, templateContent string) string {
	var missing []string
	for _, line := range strings.Split(templateContent, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.Contains(existing, trimmed) {
			missing = append(missing, line)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return "\n# mks managed patterns\n" + strings.Join(missing, "\n") + "\n"
}

// Rollback restores all backed-up files to their original locations.
// For new files (no backup), it removes the newly created file.
func Rollback(records []*BackupRecord) error {
	var errs []string

	for _, rec := range records {
		if rec.WasNew {
			if err := os.Remove(rec.OriginalPath); err != nil && !os.IsNotExist(err) {
				errs = append(errs, fmt.Sprintf("removing %q: %v", rec.OriginalPath, err))
			}
			continue
		}

		data, err := os.ReadFile(rec.BackupPath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("reading backup %q: %v", rec.BackupPath, err))
			continue
		}

		if err := os.WriteFile(rec.OriginalPath, data, 0o644); err != nil {
			errs = append(errs, fmt.Sprintf("restoring %q: %v", rec.OriginalPath, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("rollback errors:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return nil
}

// EnsureGitignore appends mks backup patterns to .gitignore if not already present.
func EnsureGitignore(basePath string) error {
	gitignorePath := filepath.Join(basePath, gitignoreFile)

	existing, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading .gitignore: %w", err)
	}

	content := string(existing)

	if strings.Contains(content, ".mks") && strings.Contains(content, "*.bak") {
		return nil
	}

	f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening .gitignore: %w", err)
	}
	defer f.Close()

	if _, err := f.WriteString(gitignoreEntry); err != nil {
		return fmt.Errorf("writing to .gitignore: %w", err)
	}

	return nil
}

// validGitHooks lists all standard client-side git hook names.
var validGitHooks = map[string]bool{
	"pre-commit":         true,
	"prepare-commit-msg": true,
	"commit-msg":         true,
	"post-commit":        true,
	"pre-push":           true,
	"post-checkout":      true,
	"post-merge":         true,
	"pre-rebase":         true,
}

// mksHookPrefix is the marker used to identify hooks installed by mks.
const mksHookPrefix = "#!/bin/bash\nexec bash scripts/"

// InstallGitHooks creates wrapper hooks in .git/hooks/ for scripts matching git hook conventions.
// Scripts with names matching standard git hooks (e.g. pre-push.sh, pre-commit.sh) are installed
// as git hooks. Other scripts are only available via Makefile targets.
// It also cleans up stale hooks that were previously installed by mks but whose scripts no longer exist.
// Returns the list of installed hook names, or nil if no .git directory or no scripts.
func InstallGitHooks(basePath string) ([]string, error) {
	gitHooksDir := filepath.Join(basePath, ".git", "hooks")
	scriptsDir := filepath.Join(basePath, "scripts")

	// Skip if not a git repo
	if _, err := os.Stat(filepath.Join(basePath, ".git")); os.IsNotExist(err) {
		return nil, nil
	}

	// Build set of current scripts
	scriptSet := make(map[string]bool)
	entries, err := os.ReadDir(scriptsDir)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("reading scripts dir: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			scriptSet[entry.Name()] = true
		}
	}

	// Clean up stale mks-installed hooks
	if err := cleanupStaleHooks(gitHooksDir, scriptSet); err != nil {
		return nil, fmt.Errorf("cleaning up stale hooks: %w", err)
	}

	// Nothing to install if no scripts
	if len(scriptSet) == 0 {
		return nil, nil
	}

	if err := os.MkdirAll(gitHooksDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating .git/hooks: %w", err)
	}

	var installed []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		hookName := strings.TrimSuffix(name, ".sh")

		// Only install scripts that match standard git hook names
		if !validGitHooks[hookName] {
			continue
		}

		hookPath := filepath.Join(gitHooksDir, hookName)
		scriptRel := filepath.Join("scripts", name)

		content := fmt.Sprintf("#!/bin/bash\nexec bash %s\n", scriptRel)

		if err := os.WriteFile(hookPath, []byte(content), 0o755); err != nil {
			return installed, fmt.Errorf("writing hook %s: %w", hookName, err)
		}
		installed = append(installed, hookName)
	}

	return installed, nil
}

// cleanupStaleHooks removes hooks in .git/hooks/ that were installed by mks
// but whose corresponding script no longer exists in scripts/.
func cleanupStaleHooks(gitHooksDir string, scriptSet map[string]bool) error {
	hookEntries, err := os.ReadDir(gitHooksDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for _, entry := range hookEntries {
		if entry.IsDir() {
			continue
		}
		hookName := entry.Name()
		if !validGitHooks[hookName] {
			continue
		}

		hookPath := filepath.Join(gitHooksDir, hookName)
		data, err := os.ReadFile(hookPath)
		if err != nil {
			continue
		}

		// Only touch hooks that mks installed (matching our content pattern)
		if !strings.HasPrefix(string(data), mksHookPrefix) {
			continue
		}

		// If the corresponding script still exists, keep the hook
		scriptName := hookName + ".sh"
		if scriptSet[scriptName] {
			continue
		}

		// Script was removed — uninstall the hook
		if err := os.Remove(hookPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("removing stale hook %s: %w", hookName, err)
		}
	}

	return nil
}

// RemoveFile removes a file relative to basePath. Returns true if the file was removed.
func RemoveFile(basePath, relPath string) (bool, error) {
	fullPath := filepath.Join(basePath, relPath)
	if err := os.Remove(fullPath); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("removing %q: %w", fullPath, err)
	}
	return true, nil
}

// FileExists checks if a file exists at the given path.
func FileExists(basePath, relPath string) bool {
	fullPath := filepath.Join(basePath, relPath)
	_, err := os.Stat(fullPath)
	return err == nil
}

// ReadExistingFile reads a file and returns its content, or empty string if not found.
func ReadExistingFile(basePath, relPath string) string {
	fullPath := filepath.Join(basePath, relPath)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return ""
	}
	return string(data)
}
