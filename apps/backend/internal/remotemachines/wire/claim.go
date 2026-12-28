package wire

import (
	"net/url"
	"strings"
)

// Paths shared by the bootstrap script, the helper, and the server.
const (
	BootstrapPathPrefix = "/m/"
	ClaimPath           = "/api/v1/remote-machines/claims"
	ConnectPath         = "/api/v1/remote-machines/connect"
	HelperPathPrefix    = "/api/v1/remote-machines/helpers/"
)

// RejectedCode is the single error code for every refused claim, so a caller
// cannot tell an unknown link from a wrong secret or a closed link.
const RejectedCode = "enrollment_rejected"

// SupportedPlatforms are the helper platforms this batch supports.
var SupportedPlatforms = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"}

// IsSupportedPlatform reports whether os/arch is a supported helper platform.
func IsSupportedPlatform(goos, goarch string) bool {
	for _, p := range SupportedPlatforms {
		if p == goos+"/"+goarch {
			return true
		}
	}
	return false
}

// ClaimRequest is one machine's enrollment request. The secret travels only in
// this body, never in a URL or argument.
type ClaimRequest struct {
	Code          string `json:"code"`
	Secret        string `json:"secret"`
	ClaimID       string `json:"claim_id"`
	PublicKey     string `json:"public_key"`
	Hostname      string `json:"hostname"`
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	LocalUser     string `json:"local_user"`
	ProjectDir    string `json:"project_dir"`
	HelperVersion string `json:"helper_version"`
}

// ClaimResponse identifies the machine that the claim created or matched.
type ClaimResponse struct {
	MachineID   string `json:"machine_id"`
	Fingerprint string `json:"fingerprint"`
	State       string `json:"state"`
	ControlURL  string `json:"control_url"`
}

// ParseLinkURL splits "<pairing-url>/m/<code>" into its pairing URL and code,
// and applies the address policy to the pairing URL.
func ParseLinkURL(raw string) (pairingURL, code string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", ErrAddress
	}
	i := strings.LastIndex(u.Path, BootstrapPathPrefix)
	if i < 0 {
		return "", "", ErrAddress
	}
	code = strings.ToLower(strings.Trim(u.Path[i+len(BootstrapPathPrefix):], "/"))
	if code == "" || strings.Contains(code, "/") {
		return "", "", ErrAddress
	}
	u.Path = u.Path[:i]
	u.RawPath = ""
	pairingURL, err = NormalizeAddress(u.String())
	return pairingURL, code, err
}
