package generator

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingPatterns(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		template string
		wantLen  int
	}{
		{
			name:     "all patterns present",
			existing: "node_modules/\n.env\n",
			template: "node_modules/\n.env\n",
			wantLen:  0,
		},
		{
			name:     "missing one pattern",
			existing: "node_modules/\n",
			template: "node_modules/\n.env\n",
			wantLen:  1, // returns non-empty string
		},
		{
			name:     "all missing",
			existing: "",
			template: "node_modules/\n.env\n",
			wantLen:  2,
		},
		{
			name:     "comments skipped",
			existing: "",
			template: "# comment\nnode_modules/\n",
			wantLen:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MissingPatterns(tt.existing, tt.template)
			if tt.wantLen == 0 && result != "" {
				t.Errorf("expected empty result, got: %q", result)
			}
			if tt.wantLen > 0 && result == "" {
				t.Errorf("expected non-empty result")
			}
		})
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()

	if err := WriteFile(dir, "subdir/test.txt", "hello world"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "subdir", "test.txt"))
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "hello world" {
		t.Errorf("expected 'hello world', got: %q", string(data))
	}
}

func TestBackupAndRollback(t *testing.T) {
	dir := t.TempDir()
	testFile := "test.txt"
	original := "original content"

	// Write original file
	if err := os.WriteFile(filepath.Join(dir, testFile), []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	// Backup
	rec, err := BackupFile(dir, testFile)
	if err != nil {
		t.Fatal(err)
	}
	if rec.WasNew {
		t.Error("expected WasNew=false")
	}

	// Overwrite
	if err := WriteFile(dir, testFile, "new content"); err != nil {
		t.Fatal(err)
	}

	// Rollback
	if err := Rollback([]*BackupRecord{rec}); err != nil {
		t.Fatal(err)
	}

	// Verify original restored
	data, err := os.ReadFile(filepath.Join(dir, testFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != original {
		t.Errorf("expected original content after rollback, got: %q", string(data))
	}
}

func TestBackupFile_NewFile(t *testing.T) {
	dir := t.TempDir()

	rec, err := BackupFile(dir, "new-file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !rec.WasNew {
		t.Error("expected WasNew=true for non-existent file")
	}
}

func TestAppendToFile(t *testing.T) {
	dir := t.TempDir()
	testFile := "append.txt"

	if err := os.WriteFile(filepath.Join(dir, testFile), []byte("line1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := AppendToFile(dir, testFile, "line2\n"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, testFile))
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "line1\nline2\n" {
		t.Errorf("expected 'line1\\nline2\\n', got: %q", string(data))
	}
}

func TestInstallGitHooks_ValidHookNames(t *testing.T) {
	dir := t.TempDir()

	// Create .git dir
	os.MkdirAll(filepath.Join(dir, ".git"), 0o755)

	// Create scripts dir with valid and invalid hook names
	scriptsDir := filepath.Join(dir, "scripts")
	os.MkdirAll(scriptsDir, 0o755)
	os.WriteFile(filepath.Join(scriptsDir, "pre-push.sh"), []byte("#!/bin/bash\necho test"), 0o755)
	os.WriteFile(filepath.Join(scriptsDir, "deploy.sh"), []byte("#!/bin/bash\necho deploy"), 0o755)
	os.WriteFile(filepath.Join(scriptsDir, "pre-commit.sh"), []byte("#!/bin/bash\necho lint"), 0o755)

	installed, err := InstallGitHooks(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Should only install pre-push and pre-commit, not deploy
	hookMap := make(map[string]bool)
	for _, h := range installed {
		hookMap[h] = true
	}

	if !hookMap["pre-push"] {
		t.Error("expected pre-push to be installed")
	}
	if !hookMap["pre-commit"] {
		t.Error("expected pre-commit to be installed")
	}
	if hookMap["deploy"] {
		t.Error("deploy should not be installed as git hook")
	}
}

func TestInstallGitHooks_NoGitDir(t *testing.T) {
	dir := t.TempDir()
	installed, err := InstallGitHooks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if installed != nil {
		t.Error("expected nil when no .git directory")
	}
}

func TestInstallGitHooks_CleansUpStaleHooks(t *testing.T) {
	dir := t.TempDir()
	gitHooksDir := filepath.Join(dir, ".git", "hooks")
	scriptsDir := filepath.Join(dir, "scripts")
	os.MkdirAll(gitHooksDir, 0o755)
	os.MkdirAll(scriptsDir, 0o755)

	// Step 1: Install pre-push hook via scripts/pre-push.sh
	os.WriteFile(filepath.Join(scriptsDir, "pre-push.sh"), []byte("#!/bin/bash\necho test"), 0o755)
	installed, err := InstallGitHooks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0] != "pre-push" {
		t.Fatalf("expected [pre-push], got: %v", installed)
	}

	// Verify hook file exists
	hookPath := filepath.Join(gitHooksDir, "pre-push")
	if _, err := os.Stat(hookPath); os.IsNotExist(err) {
		t.Fatal("pre-push hook should exist after install")
	}

	// Step 2: Remove the script (simulating pre_push: false)
	os.Remove(filepath.Join(scriptsDir, "pre-push.sh"))

	// Step 3: Run InstallGitHooks again — should clean up the stale hook
	installed, err = InstallGitHooks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 0 {
		t.Errorf("expected no hooks installed, got: %v", installed)
	}

	// Verify hook file was removed
	if _, err := os.Stat(hookPath); !os.IsNotExist(err) {
		t.Error("pre-push hook should have been removed after script was deleted")
	}
}

func TestInstallGitHooks_PreservesUserHooks(t *testing.T) {
	dir := t.TempDir()
	gitHooksDir := filepath.Join(dir, ".git", "hooks")
	scriptsDir := filepath.Join(dir, "scripts")
	os.MkdirAll(gitHooksDir, 0o755)
	os.MkdirAll(scriptsDir, 0o755)

	// Create a user-managed pre-commit hook (NOT created by mks)
	userHookContent := "#!/bin/bash\n# my custom hook\necho custom"
	hookPath := filepath.Join(gitHooksDir, "pre-commit")
	os.WriteFile(hookPath, []byte(userHookContent), 0o755)

	// Run InstallGitHooks with no scripts — should NOT delete user's hook
	installed, err := InstallGitHooks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 0 {
		t.Errorf("expected no hooks installed, got: %v", installed)
	}

	// Verify user hook still exists with original content
	data, err := os.ReadFile(hookPath)
	if err != nil {
		t.Fatal("user hook should still exist")
	}
	if string(data) != userHookContent {
		t.Errorf("user hook content was modified: %q", string(data))
	}
}
