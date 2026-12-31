// Package assets embeds the Claude Code plugin Tacktic installs.
package assets

import (
	"embed"
	"encoding/json"
	"io/fs"
	"strings"

	"github.com/advt3/tacktic/internal/hook"
)

//go:embed plugin
var files embed.FS

// Names shared with the install package.
const (
	Marketplace = "tacktic"
	Plugin      = "tacktic"
)

// Render returns the marketplace tree (relative path -> content) for the given
// binary path and version. The plugin lives in the plugin/ subfolder.
func Render(version, bin string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(files, "plugin", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		s := strings.NewReplacer("{{VERSION}}", version, "{{BIN}}", ShellQuote(bin), "{{BIN_RAW}}", bin).Replace(string(b))
		out[p] = []byte(s)
		return nil
	})
	if err != nil {
		return nil, err
	}
	manifests := map[string]any{
		".claude-plugin/marketplace.json": map[string]any{
			"name":  Marketplace,
			"owner": map[string]string{"name": "Tacktic"},
			"plugins": []map[string]string{{
				"name": Plugin, "source": "./plugin", "version": version,
				"description": "Budget and risk guidance for coding agents",
			}},
		},
		"plugin/.claude-plugin/plugin.json": map[string]any{
			"name": Plugin, "version": version,
			"description": "Budget and risk guidance for coding agents",
		},
	}
	for p, v := range manifests {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return nil, err
		}
		out[p] = append(b, '\n')
	}
	out["plugin/hooks/hooks.json"] = hook.ClaudeConfig(bin)
	return out, nil
}

// ShellQuote quotes s for use in a POSIX shell command.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
