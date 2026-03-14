package model

// ProjectConfig is the top-level configuration read from .mks-config.yaml.
type ProjectConfig struct {
	ProjectName string           `yaml:"project_name"`
	Registry    string           `yaml:"registry"`
	Language    string           `yaml:"language"`
	Features    Features         `yaml:"features"`
	Spec        Spec             `yaml:"spec"`
	Overrides   ProjectOverrides `yaml:"overrides"`
}

type Features struct {
	LocalLint bool     `yaml:"local_lint"`
	CICD      CICD     `yaml:"ci_cd"`
	GitHooks  GitHooks `yaml:"git_hooks"`
}

type CICD struct {
	Lint         bool        `yaml:"lint"`
	Test         bool        `yaml:"test"`
	Sonarqube    bool        `yaml:"sonarqube"`
	PulumiDeploy *bool       `yaml:"pulumi_deploy"`
	MigrateDB    bool        `yaml:"migrate_db"`
	SonarConfig  SonarConfig `yaml:"sonar_config"`
}

type SonarConfig struct {
	ProjectKey    string `yaml:"project_key"`
	Sources       string `yaml:"sources"`
	Exclusions    string `yaml:"exclusions"`
	TestInclusion string `yaml:"test_inclusions"`
	QualityGate   bool   `yaml:"quality_gate"`
}

type GitHooks struct {
	PrePush bool `yaml:"pre_push"`
}

type Entrypoint struct {
	Name string `yaml:"name"`
	Path string `yaml:"path"`
}

type DockerCopy struct {
	Src string `yaml:"src"`
	Dst string `yaml:"dst"`
}

type Spec struct {
	GoVersion         string       `yaml:"go_version"`
	NodeVersion       string       `yaml:"node_version"`
	PythonVersion     string       `yaml:"python_version"`
	Port              int          `yaml:"port"`
	PackageManager    string       `yaml:"package_manager"`
	FrontendFramework string       `yaml:"frontend_framework"`
	Entrypoints       []Entrypoint `yaml:"entrypoints"`
	DockerCopies      []DockerCopy `yaml:"docker_copies"`
	Pulumi            PulumiSpec   `yaml:"pulumi"`
	Database          DBSpec       `yaml:"database"`
}

// ProjectOverrides controls which files mks manages.
type ProjectOverrides struct {
	OverwriteDockerfile *bool `yaml:"overwrite_dockerfile"`
}

// IsOverwriteDockerfile returns true if nil (default) or explicitly true.
func (o ProjectOverrides) IsOverwriteDockerfile() bool {
	return o.OverwriteDockerfile == nil || *o.OverwriteDockerfile
}

type PulumiSpec struct {
	IACRepository string `yaml:"iac_repository"`
	Project       string `yaml:"project"`
	Stack         string `yaml:"stack"`
	AutoApprove   bool   `yaml:"auto_approve"`
}

type DBSpec struct {
	Name     string `yaml:"name"`
	Instance string `yaml:"instance"`
}

// IsPulumiDeploy returns true if PulumiDeploy is nil (default) or explicitly true.
func (c CICD) IsPulumiDeploy() bool {
	return c.PulumiDeploy == nil || *c.PulumiDeploy
}
