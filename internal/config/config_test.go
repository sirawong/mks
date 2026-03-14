package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirawong/mks/internal/model"
)

func TestLoad_NoFile(t *testing.T) {
	cfg, err := Load("nonexistent-config.yaml")
	if err != nil {
		t.Fatalf("expected no error for missing file, got: %v", err)
	}
	if cfg.Language != "" {
		t.Errorf("expected empty language, got: %q", cfg.Language)
	}
	if cfg.Spec.Port != 8080 {
		t.Errorf("expected default port 8080, got: %d", cfg.Spec.Port)
	}
	if cfg.Spec.PackageManager != "pnpm" {
		t.Errorf("expected default package_manager pnpm, got: %q", cfg.Spec.PackageManager)
	}
	if len(cfg.Spec.Entrypoints) != 1 || cfg.Spec.Entrypoints[0].Name != "server" {
		t.Errorf("expected default entrypoint [server], got: %v", cfg.Spec.Entrypoints)
	}
}

func TestLoad_ValidConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	content := `language: golang
project_name: my-svc
spec:
  port: 9090
  go_version: "1.22"
  entrypoints:
    - name: api
      path: ./cmd/api
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Language != "golang" {
		t.Errorf("expected golang, got: %q", cfg.Language)
	}
	if cfg.Spec.Port != 9090 {
		t.Errorf("expected port 9090, got: %d", cfg.Spec.Port)
	}
	if cfg.Spec.GoVersion != "1.22" {
		t.Errorf("expected go_version 1.22, got: %q", cfg.Spec.GoVersion)
	}
	if len(cfg.Spec.Entrypoints) != 1 || cfg.Spec.Entrypoints[0].Name != "api" {
		t.Errorf("unexpected entrypoints: %v", cfg.Spec.Entrypoints)
	}
}

func TestLoad_InvalidLanguage(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("language: rust\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(cfgPath)
	if err == nil {
		t.Fatal("expected validation error for invalid language")
	}
}

func TestApplyDefaults_Golang(t *testing.T) {
	cfg := &model.ProjectConfig{Language: "golang"}
	applyDefaults(cfg)

	if cfg.Spec.GoVersion != "1.24" {
		t.Errorf("expected go_version 1.24, got: %q", cfg.Spec.GoVersion)
	}
	if cfg.Spec.Port != 8080 {
		t.Errorf("expected port 8080, got: %d", cfg.Spec.Port)
	}
}

func TestApplyDefaults_TsNode(t *testing.T) {
	cfg := &model.ProjectConfig{Language: "ts-node"}
	applyDefaults(cfg)

	if cfg.Spec.NodeVersion != "22" {
		t.Errorf("expected node_version 22, got: %q", cfg.Spec.NodeVersion)
	}
}

func TestApplyDefaults_Python(t *testing.T) {
	cfg := &model.ProjectConfig{Language: "python"}
	applyDefaults(cfg)

	if cfg.Spec.PythonVersion != "3.13" {
		t.Errorf("expected python_version 3.13, got: %q", cfg.Spec.PythonVersion)
	}
	if cfg.Spec.PackageManager != "poetry" {
		t.Errorf("expected package_manager poetry for python, got: %q", cfg.Spec.PackageManager)
	}
}

func TestSaveLanguage_NewFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")

	if err := SaveLanguage(cfgPath, "golang"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	content := string(data)
	if !contains(content, "language: golang") {
		t.Error("expected 'language: golang' in file")
	}
	if !contains(content, "# spec:") {
		t.Error("expected annotated spec section")
	}
}

func TestSaveLanguage_ExistingFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("language: python\nproject_name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := SaveLanguage(cfgPath, "golang"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	content := string(data)
	if !contains(content, "language: golang") {
		t.Error("expected updated language")
	}
	if !contains(content, "project_name: test") {
		t.Error("expected project_name preserved")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstr(s, substr))
}

func containsSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
