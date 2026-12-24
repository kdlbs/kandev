package spritelogin

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

const Key = "sprites_github_login"

var githubLoginPattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$")

// A host login and a profile token are mutually exclusive Git identities.
func ValidSpriteLogin(t models.ExecutorType, config map[string]string, env []models.ProfileEnvVar) bool {
	login := config[Key]
	if login == "" {
		return true
	}
	if t != models.ExecutorTypeSprites || !githubLoginPattern.MatchString(login) || strings.HasSuffix(login, "-") || strings.Contains(login, "--") {
		return false
	}
	var secrets map[string]string
	if raw := config["remote_auth_secrets"]; raw != "" && (json.Unmarshal([]byte(raw), &secrets) != nil || secrets["gh_cli_env"] != "") {
		return false
	}
	for _, v := range env {
		if IsGitHubTokenKey(v.Key) {
			return false
		}
	}
	return true
}

func IsGitHubTokenKey(key string) bool {
	switch strings.ToUpper(strings.TrimSpace(key)) {
	case "GH_TOKEN", "GITHUB_TOKEN":
		return true
	}
	return false
}
