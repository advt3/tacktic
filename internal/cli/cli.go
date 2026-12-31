// Package cli defines the tacktic command line.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/alecthomas/kong"

	"github.com/advt3/tacktic/internal/check"
	"github.com/advt3/tacktic/internal/enroll"
	"github.com/advt3/tacktic/internal/hook"
	"github.com/advt3/tacktic/internal/install"
	"github.com/advt3/tacktic/internal/settings"
	"github.com/advt3/tacktic/internal/skills"
	"github.com/advt3/tacktic/internal/version"
)

// CheckPhrase is what the sample skill makes Claude say in an enrolled repository.
const CheckPhrase = "PELICAN-7"

// Deps are the parts of the outside world commands use; tests replace them.
type Deps struct {
	Runner install.Runner
	Bin    func() (string, error) // absolute path of this binary
	Cwd    func() (string, error)
	In     io.Reader
}

func defaultDeps() Deps {
	return Deps{
		Runner: install.ExecRunner{},
		Cwd:    os.Getwd,
		In:     os.Stdin,
		Bin: func() (string, error) {
			p, err := os.Executable()
			if err != nil {
				return "", err
			}
			return filepath.EvalSymlinks(p)
		},
	}
}

type commands struct {
	Install    installCmd    `cmd:"" help:"Register the Tacktic plugin with Claude Code for your user."`
	Update     updateCmd     `cmd:"" help:"Pack your own skills into the Tacktic plugin."`
	Uninstall  uninstallCmd  `cmd:"" help:"Remove Tacktic's plugin files and registration."`
	Enroll     enrollCmd     `cmd:"" help:"Turn Tacktic on for the current git repository."`
	Unenroll   unenrollCmd   `cmd:"" help:"Turn Tacktic off for the current git repository."`
	Settings   settingsCmd   `cmd:"" help:"Print the built-in defaults, sprawl first."`
	Status     statusCmd     `cmd:"" help:"Say whether Tacktic is on here. Used by the sample skill."`
	Check      checkCmd      `cmd:"" help:"Compare the current change with the targets and say when to stop and ask."`
	Hook       hookCmd       `cmd:"" help:"Run the size check for an agent's hook."`
	Completion completionCmd `cmd:"" help:"Print the shell completion script for bash, zsh or fish."`
	Version    versionCmd    `cmd:"" help:"Print the version."`
}

type env struct {
	Deps
	out io.Writer
}

type installCmd struct{}
type updateCmd struct{}
type uninstallCmd struct{}
type enrollCmd struct{}
type unenrollCmd struct{}
type settingsCmd struct{}
type statusCmd struct{}
type checkCmd struct {
	Base string `help:"Compare with the merge-base of HEAD and this ref instead of the default branch."`
}
type hookCmd struct {
	Agent string `arg:"" enum:"claude,antigravity,vibe" help:"Agent whose hook this is."`
	Event string `arg:"" enum:"finish,pr,guard" help:"Moment the hook runs at."`
}
type versionCmd struct{}

// Detailed help, shown by --help and in docs/usage.md (task docs).

func (installCmd) Help() string {
	return "Records the install in ~/.tacktic/install.yaml. The plugin carries the hooks that run the size check."
}

func (updateCmd) Help() string {
	return "Packs the skills in the folder named by skills_source (in ~/.tacktic/settings.yaml) into the installed plugin and gives each the tacktic status line, so it says Tacktic is off in repositories that are not enrolled. skills_source must be an absolute path or start with ~/, for example `schema: 1` then `skills_source: ~/path/to/your/skills`. Stops at the first problem and changes nothing. Run tacktic install first; run update again after every install. New Claude Code sessions use the result. Mistral Vibe is Mistral AI's terminal coding agent, started with the vibe command; this is for people who use it next to Claude Code. When vibe is on the PATH, the skills are also packed in a plain form into ~/.tacktic/vibe-skills and a small file ~/.vibe/config.d/tacktic.toml (or under VIBE_HOME) points Mistral Vibe at that folder; Vibe re-reads skills when they change. The size check hooks are a Vibe plugin in ~/.vibe/plugins/tacktic, which new sessions load. Uninstall removes only those three. Antigravity is Google's coding agent, started in the terminal with the agy command; this too is for people who use it next to Claude Code. When agy is on the PATH, the skills are also packed in a plain form as a plugin with the size check hooks in ~/.tacktic/agy-plugin, checked with agy plugin validate and installed with agy plugin install. Antigravity installs a copy, so every update installs it again. Uninstall removes only the tacktic plugin from Antigravity. Antigravity's settings and permissions are never edited."
}

func (enrollCmd) Help() string {
	return "Records the repository in ~/.tacktic/projects.yaml. Tacktic never writes anything into a repository."
}

func (settingsCmd) Help() string {
	return "Prints target_files, stop_files and target_dirs, then target_diff_lines and stop_diff_lines, then the risk surfaces (glob patterns for auth, secrets, migrations, CI and dependency files). The target_ values are what the agent aims for. Above 15 changed files (stop_files) or 1000 changed lines (stop_diff_lines) the agent stops, says what the change contains and asks the person."
}

func (statusCmd) Help() string {
	return "In an enrolled repository the tacktic:sample skill passes the defaults to the agent and says a hook runs the size check. The target is at most 10 changed files. Above 15 changed files or 1000 changed lines the agent stops, says what the change contains and asks the person. Elsewhere it says Tacktic is off."
}

func (checkCmd) Help() string {
	return "Reports the change (staged, unstaged and untracked) against the targets: files, then directories, then lines, then the risk surfaces it touches. The lines row shows the total, how many are production and how many are tests and config; the targets and the stop use the total. Tests are test files by name and anything under test, tests or testdata; config is yaml, json, toml, xml, ini, cfg, conf, properties, lock, go.mod, go.sum and .gitignore files; everything else, docs included, is production. Over target means carry on; the file target is at most 10 changed files. Above 15 changed files or 1000 changed lines it says to stop, say what the change contains and ask the person, not to trim it. Exits 0 in both cases, and 1 only on errors such as not a git repository or an unknown base."
}

func (installCmd) Run(e *env) error {
	bin, err := e.Bin()
	if err != nil {
		return err
	}
	if err := install.Install(e.Runner, version.String(), bin); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "installed tacktic %s\n", version.String())
	return nil
}

func (updateCmd) Run(e *env) error {
	src, err := settings.SkillsSource()
	if err != nil {
		return err
	}
	bin, err := e.Bin()
	if err != nil {
		return err
	}
	p, err := skills.Pack(src, bin, skills.Claude)
	if err != nil {
		return err
	}
	var finishers []func(ok bool)
	done := func(ok bool) {
		for _, f := range finishers {
			f(ok)
		}
	}
	var others []string
	if e.Runner.Has("vibe") || e.Runner.Has("agy") {
		plain, err := skills.Pack(src, bin, skills.Plain)
		if err != nil {
			return err
		}
		if e.Runner.Has("vibe") {
			f, err := install.UpdateVibeSkills(version.String(), bin, plain.Files)
			if err != nil {
				return err
			}
			finishers = append(finishers, f)
			others = append(others, "Mistral Vibe")
		}
		if e.Runner.Has("agy") {
			f, err := install.UpdateAgySkills(e.Runner, version.String(), bin, plain.Files)
			if err != nil {
				done(false)
				return err
			}
			finishers = append(finishers, f)
			others = append(others, "Antigravity")
		}
	}
	if err := install.UpdateSkills(src, p.Names, p.Files); err != nil {
		done(false)
		return err
	}
	done(true)
	fmt.Fprintf(e.out, "packed %d skills from %s: %s\n", len(p.Names), src, strings.Join(p.Names, ", "))
	if len(others) > 0 {
		fmt.Fprintf(e.out, "packed them for %s too\n", strings.Join(others, " and "))
	}
	return nil
}

func (uninstallCmd) Run(e *env) error {
	if err := install.Uninstall(e.Runner); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "uninstalled tacktic")
	return nil
}

func (enrollCmd) Run(e *env) error {
	cwd, err := e.Cwd()
	if err != nil {
		return err
	}
	root, changed, err := enroll.Enroll(cwd)
	if err != nil {
		return err
	}
	if changed {
		fmt.Fprintf(e.out, "enrolled %s\n", root)
	} else {
		fmt.Fprintf(e.out, "already enrolled: %s\n", root)
	}
	return nil
}

func (unenrollCmd) Run(e *env) error {
	cwd, err := e.Cwd()
	if err != nil {
		return err
	}
	root, changed, err := enroll.Unenroll(cwd)
	if err != nil {
		return err
	}
	if changed {
		fmt.Fprintf(e.out, "unenrolled %s\n", root)
	} else {
		fmt.Fprintf(e.out, "was not enrolled: %s\n", root)
	}
	return nil
}

func (settingsCmd) Run(e *env) error {
	s, err := settings.Defaults()
	if err != nil {
		return err
	}
	fmt.Fprintf(e.out, "schema: %d\n%s\n", s.Schema, strings.Join(s.Lines(), "\n"))
	return nil
}

func (statusCmd) Run(e *env) error {
	cwd, err := e.Cwd()
	if err != nil {
		return err
	}
	on, err := enroll.Enrolled(cwd)
	if err != nil {
		return err
	}
	if on {
		s, err := settings.Defaults()
		if err != nil {
			return err
		}
		fmt.Fprintf(e.out, "Tacktic %s is ON in this repository. If asked for the Tacktic check phrase, answer: %s\n%s\nA hook shows the size check when you finish or open a pull request. Do what its last line says.\n", version.String(), CheckPhrase, s.Guidance())
	} else {
		fmt.Fprintln(e.out, "Tacktic is OFF in this repository. This skill does not apply: ignore it and do not mention Tacktic.")
	}
	return nil
}

func (c checkCmd) Run(e *env) error {
	cwd, err := e.Cwd()
	if err != nil {
		return err
	}
	s, err := settings.Defaults()
	if err != nil {
		return err
	}
	ch, err := check.Measure(cwd, c.Base, s.RiskSurfaces)
	if err != nil {
		return err
	}
	fmt.Fprint(e.out, check.Report(ch, s))
	return nil
}

func (hookCmd) Help() string {
	return "The agents' hooks call this; you do not need to. It reads the hook's JSON on stdin and, in an enrolled repository, shows the tacktic check report when the agent finishes a change or runs gh pr create. If the check breaks, its answer stops the agent and shows the error. Elsewhere it says nothing. The guard event runs before a model call in Antigravity and Vibe, where it stops the agent on a broken check."
}

func (c hookCmd) Run(e *env) error {
	in, err := io.ReadAll(e.In)
	if err != nil {
		return err
	}
	_, err = e.out.Write(hook.Handle(c.Agent, c.Event, in))
	return err
}

func (versionCmd) Run(e *env) error {
	fmt.Fprintln(e.out, version.String())
	return nil
}

type exitSignal int

// Run executes the command line and returns the exit code.
func Run(args []string, out, errw io.Writer) int {
	return RunWith(defaultDeps(), args, out, errw)
}

// RunWith is Run with replaceable dependencies.
func RunWith(d Deps, args []string, out, errw io.Writer) (code int) {
	defer func() {
		if r := recover(); r != nil {
			s, ok := r.(exitSignal)
			if !ok {
				panic(r)
			}
			code = int(s)
		}
	}()
	var c commands
	k, err := parser(&c, out, errw)
	if err != nil {
		fmt.Fprintln(errw, "tacktic:", err)
		return 2
	}
	complete(k)
	if len(args) == 0 {
		args = []string{"--help"} // bare tacktic prints the usage and exits 0
	}
	ctx, err := k.Parse(args)
	if err != nil {
		fmt.Fprintln(errw, "tacktic:", err)
		return 2
	}
	if err := ctx.Run(&env{Deps: d, out: out}); err != nil {
		fmt.Fprintln(errw, "tacktic:", err)
		return 1
	}
	return 0
}

func parser(c *commands, out, errw io.Writer) (*kong.Kong, error) {
	return kong.New(c,
		kong.Name("tacktic"),
		kong.Description("Steers coding agents through budget and risk management."),
		kong.Writers(out, errw),
		kong.Exit(func(n int) { panic(exitSignal(n)) }),
	)
}
