package config

import (
	"testing"

	"github.com/sirawong/mks/internal/model"
)

func TestValidate_EmptyLanguage(t *testing.T) {
	cfg := &model.ProjectConfig{}
	if err := Validate(cfg); err != nil {
		t.Errorf("expected no error for empty language, got: %v", err)
	}
}

func TestValidate_ValidGolang(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language: "golang",
		Spec: model.Spec{
			GoVersion: "1.24",
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
		},
	}
	if err := Validate(cfg); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestValidate_InvalidLanguage(t *testing.T) {
	cfg := &model.ProjectConfig{Language: "java"}
	if err := Validate(cfg); err == nil {
		t.Error("expected error for invalid language")
	}
}

func TestValidate_InvalidPackageManager(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language: "ts-node",
		Spec: model.Spec{
			NodeVersion:    "22",
			PackageManager: "yarn",
		},
	}
	if err := Validate(cfg); err == nil {
		t.Error("expected error for invalid package manager")
	}
}

func TestValidate_InvalidPythonPackageManager(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language: "python",
		Spec: model.Spec{
			PythonVersion:  "3.13",
			PackageManager: "conda",
		},
	}
	if err := Validate(cfg); err == nil {
		t.Error("expected error for invalid python package manager")
	}
}

func TestValidate_EmptyEntrypointName(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language: "golang",
		Spec: model.Spec{
			GoVersion: "1.24",
			Entrypoints: []model.Entrypoint{
				{Name: "", Path: "."},
			},
		},
	}
	if err := Validate(cfg); err == nil {
		t.Error("expected error for empty entrypoint name")
	}
}

func TestValidate_PulumiDeploy(t *testing.T) {
	cfg := &model.ProjectConfig{}
	cicd := cfg.Features.CICD

	// nil = default true
	if !cicd.IsPulumiDeploy() {
		t.Error("expected IsPulumiDeploy true for nil")
	}

	// explicit true
	tr := true
	cicd.PulumiDeploy = &tr
	if !cicd.IsPulumiDeploy() {
		t.Error("expected IsPulumiDeploy true for explicit true")
	}

	// explicit false
	fl := false
	cicd.PulumiDeploy = &fl
	if cicd.IsPulumiDeploy() {
		t.Error("expected IsPulumiDeploy false for explicit false")
	}
}
