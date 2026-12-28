package remotemachines

import (
	"bytes"
	_ "embed"
	"strings"
	"text/template"

	"github.com/kandev/kandev/internal/remotemachines/wire"
)

//go:embed bootstrap.sh.tmpl
var bootstrapTemplateSource string

var bootstrapTemplate = template.Must(template.New("bootstrap").Parse(bootstrapTemplateSource))

const unavailableBootstrap = "#!/bin/sh\necho 'kandev: this enrollment link is unavailable. Ask an administrator for a new link.' >&2\nexit 1\n"

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// renderBootstrap produces the script for an active link. Only platforms with
// a known digest get a case arm; any other platform fails before download.
func renderBootstrap(pairingURL, code string, helpers []HelperDownload) string {
	var out bytes.Buffer
	data := struct {
		PairingURL, Code, Supported string
		Helpers                     []HelperDownload
	}{shellQuote(pairingURL), shellQuote(code), strings.Join(wire.SupportedPlatforms, ", "), helpers}
	// The template and its inputs are fixed shapes; execution cannot fail.
	_ = bootstrapTemplate.Execute(&out, data)
	return out.String()
}

// renderUnavailableBootstrap is identical for unknown, expired, and closed
// codes, so the endpoint cannot be used to probe codes.
func renderUnavailableBootstrap() string { return unavailableBootstrap }
