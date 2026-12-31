// Package settings holds Tacktic's built-in defaults: the targets the agent
// aims for, and the sizes above which it stops and asks.
package settings

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/advt3/tacktic/internal/home"
)

//go:embed defaults.yaml
var defaultsYAML []byte

// Settings is the defaults document.
type Settings struct {
	Schema int `yaml:"schema"`
	Sprawl struct {
		TargetFiles target `yaml:"target_files"`
		StopFiles   target `yaml:"stop_files"`
		TargetDirs  target `yaml:"target_dirs"`
	} `yaml:"sprawl"`
	Size struct {
		TargetDiffLines target `yaml:"target_diff_lines"`
		StopDiffLines   target `yaml:"stop_diff_lines"`
	} `yaml:"size"`
	RiskSurfaces []string `yaml:"risk_surfaces"`
}

// target is a whole number; a fractional value is a type error, not truncated.
type target int

func (t *target) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!int" {
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: cannot unmarshal %s `%s` into int", n.Line, n.Tag, n.Value)}}
	}
	var i int
	if err := n.Decode(&i); err != nil {
		return err
	}
	*t = target(i)
	return nil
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
	for _, c := range []struct {
		key string
		v   target
	}{{"sprawl.target_files", s.Sprawl.TargetFiles}, {"sprawl.stop_files", s.Sprawl.StopFiles}, {"sprawl.target_dirs", s.Sprawl.TargetDirs}, {"size.target_diff_lines", s.Size.TargetDiffLines}, {"size.stop_diff_lines", s.Size.StopDiffLines}} {
		if c.v < 1 {
			return s, fmt.Errorf("%s: %s is missing or below 1", name, c.key)
		}
	}
	if len(s.RiskSurfaces) == 0 {
		return s, fmt.Errorf("%s: risk_surfaces is missing or empty", name)
	}
	return s, nil
}

// Lines renders the defaults, sprawl first, one fact per line.
func (s Settings) Lines() []string {
	return []string{
		fmt.Sprintf("sprawl.target_files: %d", s.Sprawl.TargetFiles),
		fmt.Sprintf("sprawl.stop_files: %d", s.Sprawl.StopFiles),
		fmt.Sprintf("sprawl.target_dirs: %d", s.Sprawl.TargetDirs),
		fmt.Sprintf("size.target_diff_lines: %d", s.Size.TargetDiffLines),
		fmt.Sprintf("size.stop_diff_lines: %d", s.Size.StopDiffLines),
		"risk_surfaces: " + strings.Join(s.RiskSurfaces, ", "),
		"(risk_surfaces are glob patterns, ** matches any depth)",
	}
}

// StopRule says when the agent stops and asks the person.
func (s Settings) StopRule() string {
	return fmt.Sprintf("Above %d changed files or %d changed lines, stop, say what the change contains and ask the person; do not trim it to fit.", s.Sprawl.StopFiles, s.Size.StopDiffLines)
}

// Guidance is the text the sample skill hands the agent in an enrolled repo.
func (s Settings) Guidance() string {
	return fmt.Sprintf(`Budgets are targets to aim for: when over one, carry on.
%s
Sprawl comes first: aim to change at most %d files in at most %d directories. Prefer one place and one purpose per increment, and split the work when it grows beyond that.
Size comes second: aim for about %d changed lines.
Go slowly on risk surfaces (auth, secrets, migrations, CI, dependency files); paths like: %s (glob patterns, ** matches any depth).`,
		s.StopRule(), s.Sprawl.TargetFiles, s.Sprawl.TargetDirs, s.Size.TargetDiffLines, strings.Join(s.RiskSurfaces, ", "))
}

// User is the optional ~/.tacktic/settings.yaml, which overrides defaults.
type User struct {
	Schema       int    `yaml:"schema"`
	SkillsSource string `yaml:"skills_source"`
}

// SkillsSource returns the folder of the user's own skills. It must be an
// absolute path or start with ~/.
func SkillsSource() (string, error) {
	p, err := home.Path("settings.yaml")
	if err != nil {
		return "", err
	}
	var u User
	if _, err := home.Load(p, &u); err != nil {
		return "", err
	}
	if u.SkillsSource == "" {
		return "", fmt.Errorf("skills_source is not set: add it to %s", p)
	}
	src := u.SkillsSource
	if rest, ok := strings.CutPrefix(src, "~/"); ok {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		src = filepath.Join(h, rest)
	}
	if !filepath.IsAbs(src) {
		return "", fmt.Errorf("%s: skills_source must be an absolute path or start with ~/, got %q", p, u.SkillsSource)
	}
	return src, nil
}
