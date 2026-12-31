package hook

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// command is the shell command of one hook. When the binary itself cannot run
// or crashes, the shell prints the output that stops the agent.
func command(bin, agent, event string) string {
	msg := fmt.Sprintf("tacktic hook could not run: run %s hook %s %s to see why", bin, agent, event)
	out := encode(agent, broken(agent, event, input{}, msg))
	return fmt.Sprintf("%s hook %s %s || printf '%%s' %s", quote(bin), agent, event, quote(strings.TrimSpace(string(out))))
}

// quote quotes s for use in a POSIX shell command.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func handler(bin, agent, event string) map[string]any {
	return map[string]any{"type": "command", "command": command(bin, agent, event)}
}

func group(matcher, bin, agent string) []any {
	return []any{map[string]any{"matcher": matcher, "hooks": []any{handler(bin, agent, PR)}}}
}

func indent(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil { // only strings, slices and maps go in
		panic(err)
	}
	return append(b, '\n')
}

// ClaudeConfig is the Claude Code plugin's hooks/hooks.json.
func ClaudeConfig(bin string) []byte {
	return indent(map[string]any{"hooks": map[string]any{
		"Stop":       []any{map[string]any{"hooks": []any{handler(bin, Claude, Finish)}}},
		"PreToolUse": group("Bash", bin, Claude),
	}})
}

// AntigravityConfig is the Antigravity plugin's hooks.json.
func AntigravityConfig(bin string) []byte {
	return indent(map[string]any{"tacktic": map[string]any{
		"PreInvocation": []any{handler(bin, Antigravity, Guard)},
		"PreToolUse":    group("run_command", bin, Antigravity),
		"Stop":          []any{handler(bin, Antigravity, Finish)},
	}})
}

// VibeConfig is the Vibe plugin's ai.mistral.vibe/hooks.toml.
func VibeConfig(bin string) []byte {
	var b strings.Builder
	for _, h := range []struct{ event, kind, match string }{
		{Guard, "pre_llm", ""},
		{PR, "pre_tool", "re:bash|process_start"},
		{Finish, "post_agent", "main"},
	} {
		fmt.Fprintf(&b, "[[hooks]]\nname = %q\ntype = %q\n", h.event, h.kind)
		if h.match != "" {
			fmt.Fprintf(&b, "match = %q\n", h.match)
		}
		fmt.Fprintf(&b, "command = %s\n\n", strconv.Quote(command(bin, Vibe, h.event)))
	}
	return []byte(b.String())
}
