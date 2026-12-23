// Package skills reads a folder of the user's own skills, checks them and
// packs them in the form an agent needs: each skill gets a `tacktic status`
// check, so it says Tacktic is off outside enrolled repositories.
package skills

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/advt3/tacktic/internal/assets"
)

// Flavor is the form a skill is packed in.
type Flavor int

const (
	// Claude is Claude Code's form: allowed-tools plus a !`cmd` status line.
	Claude Flavor = iota
	// Plain is for agents that run neither: the status check is an
	// instruction and there are no Claude-only settings.
	Plain
)

// Packed is a checked set of skills, ready to write.
type Packed struct {
	Names []string          // skill folder names, sorted
	Files map[string][]byte // path relative to the skills folder -> content
}

// Pack reads every skill folder in src and packs it for the binary at bin in
// the given flavor.
// It stops at the first problem, so a bad source packs nothing.
func Pack(src, bin string, f Flavor) (*Packed, error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return nil, fmt.Errorf("skills source %s: %w", src, err)
	}
	p := &Packed{Files: map[string][]byte{}}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := packSkill(p, filepath.Join(src, e.Name()), e.Name(), bin, f); err != nil {
			return nil, err
		}
		p.Names = append(p.Names, e.Name())
	}
	if len(p.Names) == 0 {
		return nil, fmt.Errorf("skills source %s has no skill folders", src)
	}
	sort.Strings(p.Names)
	return p, nil
}

func packSkill(p *Packed, dir, name, bin string, f Flavor) error {
	main, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return fmt.Errorf("skill %s: SKILL.md: %w", name, err)
	}
	packed, err := packSkillMD(name, string(main), bin, f)
	if err != nil {
		return fmt.Errorf("skill %s: %w", name, err)
	}
	p.Files[path.Join(name, "SKILL.md")] = []byte(packed)
	return filepath.WalkDir(dir, func(f string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || f == filepath.Join(dir, "SKILL.md") {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("skill %s: %s is not a regular file", name, f)
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, f)
		p.Files[path.Join(name, filepath.ToSlash(rel))] = b
		return nil
	})
}

// packSkillMD checks the frontmatter and returns the skill in the given
// flavor: Claude gets the status line and tool permission it needs; Plain
// loses allowed-tools and gets the status as an instruction.
func packSkillMD(name, md, bin string, f Flavor) (string, error) {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	rest, ok := strings.CutPrefix(md, "---\n")
	if !ok {
		return "", fmt.Errorf("SKILL.md must start with --- frontmatter")
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		if front, ok = strings.CutSuffix(rest, "\n---"); !ok {
			return "", fmt.Errorf("SKILL.md frontmatter is not closed with ---")
		}
	}
	var meta struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Tools       any    `yaml:"allowed-tools"`
	}
	if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
		return "", fmt.Errorf("SKILL.md frontmatter is not valid YAML: %w", err)
	}
	if meta.Name != name {
		return "", fmt.Errorf("SKILL.md name is %q but the folder is %q", meta.Name, name)
	}
	if strings.TrimSpace(meta.Description) == "" {
		return "", fmt.Errorf("SKILL.md has no description")
	}
	if f == Plain {
		return packPlain(front, body, bin), nil
	}
	tool := "Bash(" + bin + " status)"
	lines := strings.Split(front, "\n")
	switch s, isStr := meta.Tools.(string); {
	case meta.Tools == nil:
		lines = append(lines, "allowed-tools: "+tool)
	case !isStr || strings.TrimSpace(s) == "":
		return "", fmt.Errorf("allowed-tools must be one line of text")
	default:
		for i, l := range lines {
			if strings.HasPrefix(l, "allowed-tools:") {
				lines[i] = strings.TrimRight(l, " ") + ", " + tool
			}
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "---\n%s\n---\n\nTacktic status for this repository (follow it; if Tacktic is off, this skill does not apply):\n\n!`%s status`\n%s", strings.Join(lines, "\n"), assets.ShellQuote(bin), body)
	return b.String(), nil
}

// packPlain drops the allowed-tools key (and any list lines under it) and
// adds the status instruction, keeping every other frontmatter line.
func packPlain(front, body, bin string) string {
	var keep []string
	skipping := false
	for _, l := range strings.Split(front, "\n") {
		if strings.HasPrefix(l, "allowed-tools:") {
			skipping = true
			continue
		}
		if skipping && (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") || strings.HasPrefix(l, "-")) {
			continue
		}
		skipping = false
		keep = append(keep, l)
	}
	return fmt.Sprintf("---\n%s\n---\n\nRun `%s status` first and follow what it says. If Tacktic is off, this skill does not apply.\n%s", strings.Join(keep, "\n"), assets.ShellQuote(bin), body)
}
