package generator

import (
	"testing"

	"github.com/sirawong/mks/internal/model"
)

func TestRender_Golang(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language:    "golang",
		ProjectName: "test-svc",
		Spec: model.Spec{
			GoVersion: "1.24",
			Port:      8080,
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
			PackageManager: "pnpm",
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have at least Dockerfile, Makefile, .gitignore, CI files
	if len(results) < 5 {
		t.Errorf("expected at least 5 results, got: %d", len(results))
	}

	// Check Dockerfile exists and has content
	found := false
	for _, r := range results {
		if r.OutputPath == "Dockerfile" {
			found = true
			if r.Mode != ModeOverwrite {
				t.Errorf("expected Dockerfile to be ModeOverwrite, got: %d", r.Mode)
			}
			if r.Content == "" {
				t.Error("Dockerfile content is empty")
			}
		}
	}
	if !found {
		t.Error("Dockerfile not found in results")
	}
}

func TestRender_TsNode(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language:    "ts-node",
		ProjectName: "ts-api",
		Spec: model.Spec{
			NodeVersion:    "22",
			Port:           3000,
			PackageManager: "pnpm",
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results) < 5 {
		t.Errorf("expected at least 5 results, got: %d", len(results))
	}
}

func TestRender_Python(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language:    "python",
		ProjectName: "py-svc",
		Spec: model.Spec{
			PythonVersion:  "3.13",
			Port:           8080,
			PackageManager: "poetry",
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results) < 5 {
		t.Errorf("expected at least 5 results, got: %d", len(results))
	}
}

func TestRender_PulumiDeployOff(t *testing.T) {
	fl := false
	cfg := &model.ProjectConfig{
		Language:    "golang",
		ProjectName: "test",
		Spec: model.Spec{
			GoVersion:      "1.24",
			Port:           8080,
			PackageManager: "pnpm",
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
		},
		Features: model.Features{
			CICD: model.CICD{
				PulumiDeploy: &fl,
			},
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, r := range results {
		if r.OutputPath == ".github/workflows/gcp-deploy-non-prd.yaml" {
			t.Error("deploy CI should not be generated when pulumi_deploy is false")
		}
	}
}

func TestRender_CreateOnlyMode(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language:    "golang",
		ProjectName: "test",
		Spec: model.Spec{
			GoVersion:      "1.24",
			Port:           8080,
			PackageManager: "pnpm",
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
		},
		Features: model.Features{
			LocalLint: true,
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	foundGolangci := false
	for _, r := range results {
		if r.OutputPath == ".golangci.yml" {
			foundGolangci = true
			if r.Mode != ModeCreateOnly {
				t.Errorf("expected .golangci.yml to be ModeCreateOnly, got: %d", r.Mode)
			}
		}
		if r.OutputPath == ".gitignore" && r.Mode != ModeAppend {
			t.Errorf("expected .gitignore to be ModeAppend, got: %d", r.Mode)
		}
	}
	if !foundGolangci {
		t.Error(".golangci.yml not found in results when local_lint is true")
	}
}

func TestRender_LocalLintFalse(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language:    "golang",
		ProjectName: "test",
		Spec: model.Spec{
			GoVersion:      "1.24",
			Port:           8080,
			PackageManager: "pnpm",
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
		},
		Features: model.Features{
			LocalLint: false,
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, r := range results {
		if r.OutputPath == ".golangci.yml" {
			t.Error(".golangci.yml should not be generated when local_lint is false")
		}
	}
}

func TestRender_OverwriteDockerfileFalse(t *testing.T) {
	fl := false
	cfg := &model.ProjectConfig{
		Language:    "golang",
		ProjectName: "test",
		Spec: model.Spec{
			GoVersion:      "1.24",
			Port:           8080,
			PackageManager: "pnpm",
			Entrypoints: []model.Entrypoint{
				{Name: "server", Path: "."},
			},
		},
		Overrides: model.ProjectOverrides{
			OverwriteDockerfile: &fl,
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, r := range results {
		if r.OutputPath == "Dockerfile" && r.Mode != ModeCreateOnly {
			t.Errorf("expected Dockerfile to be ModeCreateOnly when overwrite_dockerfile=false, got: %d", r.Mode)
		}
	}
}

func TestRender_SonarPropertiesOnlyWhenEnabled(t *testing.T) {
	// sonarqube disabled — should NOT generate sonar-project.properties
	cfg := &model.ProjectConfig{
		Language:    "golang",
		ProjectName: "test",
		Spec: model.Spec{
			GoVersion:      "1.24",
			Port:           8080,
			PackageManager: "pnpm",
			Entrypoints:    []model.Entrypoint{{Name: "server", Path: "."}},
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, r := range results {
		if r.OutputPath == "sonar-project.properties" {
			t.Error("sonar-project.properties should not be generated when sonarqube is false")
		}
	}

	// sonarqube enabled — SHOULD generate sonar-project.properties
	cfg.Features.CICD.Sonarqube = true
	cfg.Features.CICD.SonarConfig.ProjectKey = "test-key"

	results, err = Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range results {
		if r.OutputPath == "sonar-project.properties" {
			found = true
			if r.Mode != ModeCreateOnly {
				t.Errorf("expected ModeCreateOnly, got: %d", r.Mode)
			}
		}
	}
	if !found {
		t.Error("sonar-project.properties should be generated when sonarqube is true")
	}
}

func TestRender_TsNodeCreateOnlyFiles(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language:    "ts-node",
		ProjectName: "ts-api",
		Spec: model.Spec{
			NodeVersion:    "22",
			Port:           3000,
			PackageManager: "pnpm",
			Entrypoints:    []model.Entrypoint{{Name: "server", Path: "."}},
		},
		Features: model.Features{
			LocalLint: true,
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedCreateOnly := map[string]bool{
		"eslint.config.js":   false,
		"prettier.config.js": false,
		".prettierignore":    false,
		"tsconfig.json":      false,
	}

	for _, r := range results {
		if _, ok := expectedCreateOnly[r.OutputPath]; ok {
			expectedCreateOnly[r.OutputPath] = true
			if r.Mode != ModeCreateOnly {
				t.Errorf("expected %s to be ModeCreateOnly, got: %d", r.OutputPath, r.Mode)
			}
		}
	}

	for file, found := range expectedCreateOnly {
		if !found {
			t.Errorf("%s not found in results", file)
		}
	}
}

func TestRender_MksSetupAlwaysGenerated(t *testing.T) {
	cfg := &model.ProjectConfig{
		Language:    "golang",
		ProjectName: "test",
		Spec: model.Spec{
			GoVersion:      "1.24",
			Port:           8080,
			PackageManager: "pnpm",
			Entrypoints:    []model.Entrypoint{{Name: "server", Path: "."}},
		},
	}

	results, err := Render(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	found := false
	for _, r := range results {
		if r.OutputPath == "scripts/mks-setup.sh" {
			found = true
			if r.Mode != ModeOverwrite {
				t.Errorf("expected scripts/mks-setup.sh to be ModeOverwrite, got: %d", r.Mode)
			}
			if r.Content == "" {
				t.Error("scripts/mks-setup.sh content is empty")
			}
		}
	}
	if !found {
		t.Error("scripts/mks-setup.sh not found in results")
	}
}

func TestRender_InvalidLanguage(t *testing.T) {
	cfg := &model.ProjectConfig{Language: "ruby"}
	_, err := Render(cfg)
	if err == nil {
		t.Error("expected error for unsupported language")
	}
}
