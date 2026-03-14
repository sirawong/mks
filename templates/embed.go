package templates

import "embed"

//go:embed all:be-golang all:be-python all:be-ts-node all:fe-ts-next all:shared all:ci
var TemplateFS embed.FS
