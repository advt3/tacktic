// Package hook runs the size check from the agents' own hooks, so the report
// appears without the agent asking for it. A check that breaks stops the agent
// and shows the error.
package hook

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/advt3/tacktic/internal/check"
	"github.com/advt3/tacktic/internal/enroll"
	"github.com/advt3/tacktic/internal/settings"
)

// Agents and the moments their hooks call Tacktic.
const (
	Claude      = "claude"
	Antigravity = "antigravity"
	Vibe        = "vibe"

	Finish = "finish" // the agent finished its turn
	PR     = "pr"     // the agent is about to run a shell command
	Guard  = "guard"  // the agent is about to call the model
)

var openPR = regexp.MustCompile(`\bgh\s+pr\s+create\b`)

// marker carries the pull request report to Antigravity's next model call,
// because its tool hooks cannot show text.
const marker = "tacktic-pr-report"

type input struct {
	Cwd       string         `json:"cwd"`
	ToolInput map[string]any `json:"tool_input"` // Claude Code and Vibe
	ToolCall  struct {
		Args map[string]any `json:"args"`
	} `json:"toolCall"` // Antigravity
	ArtifactDir        string `json:"artifactDirectoryPath"`
	ContinuationActive bool   `json:"continuationActive"`
	TerminationReason  string `json:"terminationReason"`
}

func (in input) opensPR() bool {
	for _, v := range []any{in.ToolInput["command"], in.ToolCall.Args["CommandLine"]} {
		if s, ok := v.(string); ok && openPR.MatchString(s) {
			return true
		}
	}
	return false
}

// Handle returns what the agent's hook prints for the event on stdin. It never
// fails: an error becomes the output that stops the agent and shows it.
func Handle(agent, event string, stdin []byte) []byte {
	var in input
	err := json.Unmarshal(stdin, &in)
	if err != nil {
		err = fmt.Errorf("cannot read the hook input: %w", err)
	}
	var out map[string]any
	if err == nil {
		out, err = handle(agent, event, in)
	}
	if err != nil {
		out = broken(agent, event, in, "tacktic check broke: "+err.Error())
	}
	return encode(agent, out)
}

func handle(agent, event string, in input) (map[string]any, error) {
	if event == PR && !in.opensPR() {
		return nil, nil
	}
	if agent == Antigravity && event == Finish && (in.ContinuationActive || in.TerminationReason != "NO_TOOL_CALL") {
		return nil, nil
	}
	on, err := enroll.Enrolled(in.Cwd)
	if err != nil || !on {
		return nil, err
	}
	s, err := settings.Defaults()
	if err != nil {
		return nil, err
	}
	c, err := check.Measure(in.Cwd, "", s.RiskSurfaces)
	if err != nil {
		return nil, err
	}
	report := "Tacktic check of this change:\n" + check.Report(c, s)
	switch {
	case event == Guard && agent == Antigravity:
		return pending(in)
	case event == Guard:
		return nil, nil
	case event == Finish && len(c.Paths) == 0:
		return nil, nil
	case agent == Claude && event == PR:
		return map[string]any{"systemMessage": report, "hookSpecificOutput": map[string]any{"hookEventName": "PreToolUse", "additionalContext": report}}, nil
	case agent == Claude:
		return map[string]any{"systemMessage": report}, nil
	case agent == Vibe:
		return map[string]any{"system_message": report}, nil
	case event == Finish:
		return map[string]any{"decision": "continue", "reason": "Show the person this report as it is. " + report}, nil
	}
	return nil, os.WriteFile(filepath.Join(in.ArtifactDir, marker), []byte(report), 0o600)
}

// pending hands Antigravity the report a pull request hook left behind, to
// both the person and the agent.
func pending(in input) (map[string]any, error) {
	p := filepath.Join(in.ArtifactDir, marker)
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := os.Remove(p); err != nil {
		return nil, err
	}
	return map[string]any{"injectSteps": []any{map[string]any{"systemMessage": map[string]any{
		"systemMessage": string(b),
		"metadata":      map[string]string{"user_markdown": "```\n" + string(b) + "```"},
	}}}}, nil
}

// broken is the output that stops the agent with msg.
func broken(agent, event string, in input, msg string) map[string]any {
	switch {
	case agent == Claude:
		return map[string]any{"continue": false, "stopReason": msg}
	case agent == Vibe && event == Finish: // the turn is over: show it
		return map[string]any{"system_message": msg}
	case agent == Vibe:
		return map[string]any{"decision": "deny", "reason": msg}
	case event == Guard:
		return map[string]any{
			"injectSteps":         []any{map[string]any{"errorMessage": map[string]any{"userMessage": msg}}},
			"terminationBehavior": "terminate",
		}
	case event == Finish && !in.ContinuationActive && in.TerminationReason == "NO_TOOL_CALL":
		// The next model call runs the guard, which stops the agent.
		return map[string]any{"decision": "continue", "reason": msg}
	case event == PR:
		return map[string]any{"decision": "deny", "reason": msg}
	}
	return nil
}

// encode renders out; Antigravity wants an object even when there is nothing to say.
func encode(agent string, out map[string]any) []byte {
	if out == nil {
		if agent != Antigravity {
			return nil
		}
		out = map[string]any{}
	}
	b, err := json.Marshal(out)
	if err != nil { // only strings, slices and maps go in
		panic(err)
	}
	return append(b, '\n')
}
