package data

import "embed"

//go:embed claude-paths.json claude-protected.json claude-browser-domains.json
var ClaudeClean embed.FS
