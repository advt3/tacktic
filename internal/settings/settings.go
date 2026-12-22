// Package settings holds Tacktic's built-in defaults. Every value is a target
// the agent aims for, never a hard stop.
package settings

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/advt3/tacktic/internal/home"
)

//go:embed defaults.yaml
var defaultsYAML []byte

// Settings is the defaults document.
type Settings struct {
	Schema int `yaml:"schema"`
	Sprawl struct {
		TargetFiles int `yaml:"target_files"`
		TargetDirs  int `yaml:"target_dirs"`
	} `yaml:"sprawl"`
	Size struct {
		TargetDiffLines int `yaml:"target_diff_lines"`
	} `yaml:"size"`
	RiskSurfaces []string `yaml:"risk_surfaces"`
}

// Defaults returns the embedded defaults, or an error naming the bad key.
func Defaults() (Settings, error) { return parse("defaults.yaml", defaultsYAML) }

func parse(name string, b []byte) (Settings, error) {
	var s Settings
	if err := home.Decode(name, b, &s); err != nil {
		return s, err
	}
	if s.Schema < 1 {
		return s, fmt.Errorf("%s: schema is missing", name)
	}
	if s.Sprawl.TargetFiles < 1 || s.Sprawl.TargetDirs < 1 || s.Size.TargetDiffLines < 1 {
		return s, fmt.Errorf("%s: sprawl.target_files, sprawl.target_dirs and size.target_diff_lines must be at least 1", name)
	}
	return s, nil
}

// Lines renders the defaults, sprawl first, one fact per line.
func (s Settings) Lines() []string {
	return []string{
		fmt.Sprintf("sprawl.target_files: %d", s.Sprawl.TargetFiles),
		fmt.Sprintf("sprawl.target_dirs: %d", s.Sprawl.TargetDirs),
		fmt.Sprintf("size.target_diff_lines: %d", s.Size.TargetDiffLines),
		"risk_surfaces: " + strings.Join(s.RiskSurfaces, ", "),
	}
}

// Guidance is the text the sample skill hands the agent in an enrolled repo.
func (s Settings) Guidance() string {
	return fmt.Sprintf(`Budgets are targets to aim for, not limits: going over needs no plan and no approval.
Sprawl comes first: aim to change at most %d files in at most %d directories. Prefer one place and one purpose per increment, and split the work when it grows beyond that.
Size comes second: aim for about %d changed lines.
Go slowly on risk surfaces (auth, secrets, migrations, CI, dependency files); paths like: %s.`,
		s.Sprawl.TargetFiles, s.Sprawl.TargetDirs, s.Size.TargetDiffLines, strings.Join(s.RiskSurfaces, ", "))
}
