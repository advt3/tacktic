package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/advt3/tacktic/internal/version"
)

type fakeClaude struct {
	calls  [][]string
	failOn string // fail when the joined args contain this
}

func (f *fakeClaude) Run(args ...string) error {
	j := strings.Join(args, " ")
	f.calls = append(f.calls, args)
	if f.failOn != "" && strings.Contains(j, f.failOn) {
		return errors.New("boom: " + j)
	}
	return nil
}

type rig struct {
	t      *testing.T
	home   string
	cwd    string
	claude *fakeClaude
}

func newRig(t *testing.T) *rig {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(h, ".claude"))
	return &rig{t: t, home: h, cwd: h, claude: &fakeClaude{}}
}

func (r *rig) repo(name string) string {
	d := filepath.Join(r.home, "work", name)
	if err := os.MkdirAll(filepath.Join(d, ".git"), 0o755); err != nil {
		r.t.Fatal(err)
	}
	return d
}

func (r *rig) run(args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	d := Deps{
		Claude: r.claude,
		Cwd:    func() (string, error) { return r.cwd, nil },
		Bin:    func() (string, error) { return "/opt/tacktic bin/tacktic", nil },
	}
	code := RunWith(d, args, &out, &errb)
	return out.String(), errb.String(), code
}

func (r *rig) must(args ...string) string {
	r.t.Helper()
	out, errs, code := r.run(args...)
	if code != 0 {
		r.t.Fatalf("tacktic %v exited %d: %s", args, code, errs)
	}
	return out
}

func (r *rig) read(rel string) string {
	b, err := os.ReadFile(filepath.Join(r.home, rel))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

func (r *rig) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(r.home, rel))
	return err == nil
}

// listing returns every path under dir with its size, to detect any change.
func listing(t *testing.T, dir string) string {
	var sb strings.Builder
	filepath.Walk(dir, func(p string, i os.FileInfo, err error) error {
		if err == nil {
			sb.WriteString(p + " " + i.ModTime().String() + "\n")
		}
		return nil
	})
	return sb.String()
}

func TestVersionPrintsSemverWithBuildTimestamp(t *testing.T) {
	r := newRig(t)
	old, oldB := version.Number, version.Built
	defer func() { version.Number, version.Built = old, oldB }()
	version.Number, version.Built = "0.1.0", "20261222T0704Z"
	if got := strings.TrimSpace(r.must("version")); got != "0.1.0+20261222T0704Z" {
		t.Fatalf("got %q", got)
	}
}

func TestEnrollAddsNoFilesToRepoAndIsIdempotent(t *testing.T) {
	r := newRig(t)
	repo := r.repo("a")
	r.cwd = repo
	before := listing(t, repo)
	r.must("enroll")
	if listing(t, repo) != before {
		t.Fatal("enroll changed the repository")
	}
	first := r.read(".tacktic/projects.yaml")
	if !strings.Contains(first, "schema: 1") || !strings.Contains(first, repo) {
		t.Fatalf("projects.yaml: %s", first)
	}
	st1, _ := os.Stat(filepath.Join(r.home, ".tacktic/projects.yaml"))
	out := r.must("enroll")
	st2, _ := os.Stat(filepath.Join(r.home, ".tacktic/projects.yaml"))
	if !strings.Contains(out, "already enrolled") || r.read(".tacktic/projects.yaml") != first || !st1.ModTime().Equal(st2.ModTime()) {
		t.Fatal("second enroll changed something")
	}
}

func TestEnrollOutsideGitFailsAndWritesNothing(t *testing.T) {
	r := newRig(t)
	r.cwd = t.TempDir()
	_, errs, code := r.run("enroll")
	if code == 0 || !strings.Contains(errs, "not inside a git repository") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if r.exists(".tacktic") {
		t.Fatal("wrote ~/.tacktic")
	}
}

func TestUnenroll(t *testing.T) {
	r := newRig(t)
	r.cwd = r.repo("a")
	r.must("enroll")
	r.must("unenroll")
	if strings.Contains(r.read(".tacktic/projects.yaml"), "work/a") {
		t.Fatal("still enrolled")
	}
	if !strings.Contains(r.must("status"), "OFF") {
		t.Fatal("status should be OFF")
	}
}

func TestStatusOnlyOnInEnrolledRepo(t *testing.T) {
	r := newRig(t)
	a, b := r.repo("a"), r.repo("b")
	r.cwd = a
	r.must("enroll")
	sub := filepath.Join(a, "src", "deep")
	os.MkdirAll(sub, 0o755)
	r.cwd = sub
	if out := r.must("status"); !strings.Contains(out, "ON") || !strings.Contains(out, CheckPhrase) {
		t.Fatalf("enrolled subdir: %s", out)
	}
	for _, cwd := range []string{b, t.TempDir()} {
		r.cwd = cwd
		if out := r.must("status"); !strings.Contains(out, "OFF") || strings.Contains(out, CheckPhrase) {
			t.Fatalf("%s: %s", cwd, out)
		}
	}
}

func TestInstallWritesPluginWithBinaryVersion(t *testing.T) {
	r := newRig(t)
	old, oldB := version.Number, version.Built
	defer func() { version.Number, version.Built = old, oldB }()
	version.Number, version.Built = "0.1.0", "20261222T0704Z"
	r.must("install")
	v := "0.1.0+20261222T0704Z"
	for _, f := range []string{
		".tacktic/claude-plugin/.claude-plugin/marketplace.json",
		".tacktic/claude-plugin/plugin/.claude-plugin/plugin.json",
		".tacktic/claude-plugin/plugin/skills/sample/SKILL.md",
		".tacktic/install.yaml",
	} {
		if !strings.Contains(r.read(f), v) {
			t.Errorf("%s lacks version %s", f, v)
		}
	}
	if s := r.read(".tacktic/claude-plugin/plugin/skills/sample/SKILL.md"); !strings.Contains(s, "'/opt/tacktic bin/tacktic' status") || strings.Contains(s, "{{") {
		t.Errorf("skill not rendered: %s", s)
	}
	if !strings.Contains(r.read(".tacktic/install.yaml"), "schema: 1") {
		t.Error("install.yaml has no schema")
	}
	if strings.Contains(r.read(".tacktic/claude-plugin/plugin/skills/sample/SKILL.md"), CheckPhrase) {
		t.Error("check phrase must come from the binary, not the skill text")
	}
}

func TestFailedInstallWritesNothing(t *testing.T) {
	for _, failOn := range []string{"--version", "marketplace add", "plugin install"} {
		r := newRig(t)
		r.claude.failOn = failOn
		if _, _, code := r.run("install"); code == 0 {
			t.Fatalf("%s: expected failure", failOn)
		}
		if r.exists(".tacktic/claude-plugin") || r.exists(".tacktic/claude-plugin.new") || r.exists(".tacktic/install.yaml") {
			t.Fatalf("%s: left files behind", failOn)
		}
	}
}

func TestInstallNewerVersionReplacesOld(t *testing.T) {
	r := newRig(t)
	old, oldB := version.Number, version.Built
	defer func() { version.Number, version.Built = old, oldB }()
	version.Number, version.Built = "0.1.0", "20261222T0704Z"
	r.must("install")
	version.Number, version.Built = "0.2.0", "20270101T0000Z"
	r.must("install")
	if strings.Contains(r.read(".tacktic/install.yaml"), "0.1.0") || !strings.Contains(r.read(".tacktic/install.yaml"), "0.2.0+20270101T0000Z") {
		t.Fatal("install.yaml not updated")
	}
	if strings.Contains(r.read(".tacktic/claude-plugin/plugin/.claude-plugin/plugin.json"), "0.1.0") {
		t.Fatal("old plugin files remain")
	}
	// the old registration was removed before the new one was added
	var seq []string
	for _, c := range r.claude.calls {
		seq = append(seq, strings.Join(c[:min(2, len(c))], " "))
	}
	if got := strings.Join(seq, ","); !strings.Contains(got, "plugin uninstall,plugin marketplace,plugin marketplace,plugin install") {
		t.Fatalf("call order: %s", got)
	}
}

func TestUninstallRemovesOnlyTacktic(t *testing.T) {
	r := newRig(t)
	r.cwd = r.repo("a")
	r.must("enroll")
	other := filepath.Join(r.home, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.WriteFile(other, []byte(`{"hooks":{}}`), 0o644)
	r.must("install")
	r.must("uninstall")
	if r.exists(".tacktic/claude-plugin") || r.exists(".tacktic/install.yaml") {
		t.Fatal("tacktic files remain")
	}
	if !r.exists(".tacktic/projects.yaml") || r.read(".claude/settings.json") != `{"hooks":{}}` {
		t.Fatal("uninstall touched something it does not own")
	}
	if _, _, code := r.run("uninstall"); code == 0 {
		t.Fatal("uninstall when not installed should fail")
	}
}

func TestNewerSchemaIsRefusedAndNothingWritten(t *testing.T) {
	for _, file := range []string{"projects.yaml", "install.yaml"} {
		r := newRig(t)
		r.cwd = r.repo("a")
		os.MkdirAll(filepath.Join(r.home, ".tacktic"), 0o755)
		content := "schema: 2\nfuture: true\n"
		os.WriteFile(filepath.Join(r.home, ".tacktic", file), []byte(content), 0o644)
		cmd := "enroll"
		if file == "install.yaml" {
			cmd = "install"
		}
		_, errs, code := r.run(cmd)
		if code == 0 || !strings.Contains(errs, "schema 2") {
			t.Fatalf("%s: code=%d err=%q", file, code, errs)
		}
		if r.read(".tacktic/"+file) != content {
			t.Fatalf("%s was modified", file)
		}
		if file == "install.yaml" && (r.exists(".tacktic/claude-plugin") || len(r.claude.calls) > 1) {
			t.Fatal("install wrote or registered something")
		}
	}
}
