package process

import (
	"os"
	"strings"
)

var allowedEnv = map[string]bool{
	"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "SYSTEMDRIVE": true,
	"WINDIR": true, "COMSPEC": true, "TEMP": true, "TMP": true,
	"HOME": true, "USERPROFILE": true, "APPDATA": true, "LOCALAPPDATA": true,
	"LANG": true, "LC_ALL": true, "TERM": true,
	"ANTHROPIC_API_KEY": true, "ANTHROPIC_AUTH_TOKEN": true, "ANTHROPIC_BASE_URL": true,
	"ANTHROPIC_MODEL": true, "ANTHROPIC_REASONING_MODEL": true,
	"ANTHROPIC_DEFAULT_HAIKU_MODEL": true, "ANTHROPIC_DEFAULT_SONNET_MODEL": true,
	"ANTHROPIC_DEFAULT_OPUS_MODEL": true,
}

// SafeEnv intentionally excludes runtime tokens, database URLs, and other
// server secrets. Only OS basics plus the CLI's own model credentials pass.
func SafeEnv() []string {
	env := make([]string, 0, 20)
	for _, entry := range os.Environ() {
		key, _, found := strings.Cut(entry, "=")
		if !found {
			continue
		}
		if allowedEnv[strings.ToUpper(key)] || strings.HasPrefix(strings.ToUpper(key), "CLAUDE_CODE_") {
			env = append(env, entry)
		}
	}
	return env
}
