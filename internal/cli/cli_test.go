package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/advt3/tacktic/internal/install"
	"github.com/advt3/tacktic/internal/version"
)

type fakeClaude struct {
	mu       sync.Mutex
	calls    [][]string
	failOn   string // fail when the joined args contain this
	failOnce bool   // clear failOn after it has failed once
	vibe     bool   // report vibe as on the PATH
	agy      bool   // report agy as on the PATH
	missing  string // report "already not registered" when the joined args contain this
}

func (f *fakeClaude) Has(name string) bool { return name == "vibe" && f.vibe || name == "agy" && f.agy }

func (f *fakeClaude) Run(name string, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	j := strings.Join(args, " ")
	f.calls = append(f.calls, args)
	if f.missing != "" && strings.Contains(j, f.missing) {
		return install.ErrNotRegistered
	}
	if f.failOn != "" && strings.Contains(j, f.failOn) {
		if f.failOnce {
			f.failOn = ""
		}
		return errors.New("boom: " + j)
	}
	return nil
}

type rig struct {
	in     string // what a command reads on stdin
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
	if err := os.MkdirAll(d, 0o755); err != nil {
		r.t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", d).CombinedOutput(); err != nil {
		r.t.Fatalf("git init: %v\n%s", err, out)
	}
	return d
}

func (r *rig) run(args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	d := Deps{
		Runner: r.claude,
		Cwd:    func() (string, error) { return r.cwd, nil },
		Bin:    func() (string, error) { return "/opt/tacktic bin/tacktic", nil },
		In:     strings.NewReader(r.in),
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
	for _, want := range []string{"at most 10 files", "3 directories", "500 changed lines", "auth", "secrets", "migrations", "CI", "dependency files", "carry on", "Above 15 changed files or 1000 changed lines, stop", "glob patterns"} {
		if !strings.Contains(r.must("status"), want) {
			t.Fatalf("enrolled status lacks %q", want)
		}
	}
	for _, cwd := range []string{b, t.TempDir()} {
		r.cwd = cwd
		if out := r.must("status"); !strings.Contains(out, "OFF") || strings.Contains(out, CheckPhrase) || strings.Contains(out, "sprawl") {
			t.Fatalf("%s: %s", cwd, out)
		}
	}
}

func TestSettingsPrintsDefaultsSprawlFirst(t *testing.T) {
	out := newRig(t).must("settings")
	i, j, k := strings.Index(out, "sprawl.target_files: 10"), strings.Index(out, "size.target_diff_lines: 500"), strings.Index(out, "risk_surfaces:")
	if i < 0 || j < i || k < j || !strings.Contains(out, "sprawl.target_dirs: 3") || !strings.Contains(out, "size.stop_diff_lines: 1000") || !strings.Contains(out, "sprawl.stop_files: 15") {
		t.Fatalf("settings output: %s", out)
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

func TestFailedUpgradeRestoresPreviousInstall(t *testing.T) {
	r := newRig(t)
	old, oldB := version.Number, version.Built
	defer func() { version.Number, version.Built = old, oldB }()
	version.Number, version.Built = "0.1.0", "20261222T0704Z"
	r.must("install")
	before := r.read(".tacktic/claude-plugin/plugin/.claude-plugin/plugin.json")
	record := r.read(".tacktic/install.yaml")

	version.Number, version.Built = "0.2.0", "20270101T0000Z"
	r.claude.calls = nil
	r.claude.failOn = "plugin install"
	r.claude.failOnce = true
	if _, _, code := r.run("install"); code == 0 {
		t.Fatal("expected the upgrade to fail")
	}
	if got := r.read(".tacktic/claude-plugin/plugin/.claude-plugin/plugin.json"); got != before {
		t.Fatalf("old plugin files not restored:\n%s", got)
	}
	if r.read(".tacktic/install.yaml") != record {
		t.Fatal("install.yaml changed")
	}
	if r.exists(".tacktic/claude-plugin.new") || r.exists(".tacktic/claude-plugin.old") {
		t.Fatal("left staging directories behind")
	}
	// the old version is registered again: the last two calls re-add it
	n := len(r.claude.calls)
	if n < 2 || r.claude.calls[n-1][1] != "install" || r.claude.calls[n-2][2] != "add" {
		t.Fatalf("old install not re-registered: %v", r.claude.calls)
	}
}

func TestUpgradeFailureThatCannotRestoreDropsTheRecord(t *testing.T) {
	r := newRig(t)
	r.must("install")
	r.claude.failOn = "plugin install" // new and restore both fail
	if _, _, code := r.run("install"); code == 0 {
		t.Fatal("expected failure")
	}
	if r.exists(".tacktic/install.yaml") {
		t.Fatal("record claims an install that is not there")
	}
}

func TestUninstallRecoversFromPartialState(t *testing.T) {
	// plugin already removed by hand
	r := newRig(t)
	r.must("install")
	r.claude.missing = "plugin uninstall"
	r.must("uninstall")
	if r.exists(".tacktic/claude-plugin") || r.exists(".tacktic/install.yaml") {
		t.Fatal("files remain")
	}

	// marketplace remove fails once: the first uninstall reports it and keeps
	// the record, the second finishes the job
	r = newRig(t)
	r.must("install")
	r.claude.failOn, r.claude.failOnce = "marketplace remove", true
	if _, _, code := r.run("uninstall"); code == 0 {
		t.Fatal("expected failure")
	}
	if !r.exists(".tacktic/install.yaml") {
		t.Fatal("record dropped while registration is unresolved")
	}
	r.claude.missing = "plugin uninstall" // the plugin step already worked
	r.must("uninstall")
	if r.exists(".tacktic/claude-plugin") || r.exists(".tacktic/install.yaml") {
		t.Fatal("files remain")
	}
}

func TestWorktreeIsEnrolledWithItsRepository(t *testing.T) {
	r := newRig(t)
	repo := r.repo("main")
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("commit", "-q", "--allow-empty", "-m", "x")
	wt := filepath.Join(r.home, "work", "wt")
	git("worktree", "add", "-q", wt)

	r.cwd = wt
	if out := r.must("status"); !strings.Contains(out, "OFF") {
		t.Fatalf("before enroll: %s", out)
	}
	r.cwd = repo
	r.must("enroll")
	r.cwd = wt
	if out := r.must("status"); strings.Contains(out, "OFF") {
		t.Fatalf("worktree not ON after enrolling its repo: %s", out)
	}
	// enrolling from the worktree adds no second entry
	r.must("enroll")
	if strings.Count(r.read(".tacktic/projects.yaml"), "/work/") != 1 {
		t.Fatalf("worktree counted as a separate repo:\n%s", r.read(".tacktic/projects.yaml"))
	}
}

func TestEmptyGitDirectoryIsNotARepo(t *testing.T) {
	r := newRig(t)
	d := filepath.Join(r.home, "work", "fake")
	os.MkdirAll(filepath.Join(d, ".git"), 0o755)
	r.cwd = d
	if _, _, code := r.run("enroll"); code == 0 {
		t.Fatal("an empty .git directory must not enroll")
	}
}

func TestParallelEnrollsKeepEveryEntry(t *testing.T) {
	r := newRig(t)
	const n = 16
	var repos []string
	for i := 0; i < n; i++ {
		repos = append(repos, r.repo(fmt.Sprintf("r%d", i)))
	}
	var wg sync.WaitGroup
	for _, d := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out, errb bytes.Buffer
			deps := Deps{Runner: r.claude, Cwd: func() (string, error) { return d, nil }, Bin: func() (string, error) { return "/bin/x", nil }}
			if code := RunWith(deps, []string{"enroll"}, &out, &errb); code != 0 {
				t.Errorf("enroll %s: %s", d, errb.String())
			}
		}()
	}
	wg.Wait()
	if got := strings.Count(r.read(".tacktic/projects.yaml"), "/work/r"); got != n {
		t.Fatalf("kept %d of %d entries:\n%s", got, n, r.read(".tacktic/projects.yaml"))
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func put(t *testing.T, repo, rel, content string) {
	t.Helper()
	p := filepath.Join(repo, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkRepo is a repository on main with one committed file.
func (r *rig) checkRepo() string {
	d := r.repo("chk")
	gitIn(r.t, d, "checkout", "-q", "-b", "main")
	put(r.t, d, "README.md", "hi\n")
	gitIn(r.t, d, "add", ".")
	gitIn(r.t, d, "commit", "-q", "-m", "init")
	r.cwd = d
	return d
}

func TestCheckSmallChangeIsWithinTarget(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	put(t, d, "README.md", "hi\nthere\n")
	out := r.must("check")
	for _, want := range []string{"files: 1 changed (aim for 10 or fewer): within target", "directories: 1 touched (aim for 3 or fewer): within target", "lines: 1 changed, 1 production and 0 tests and config (aim for 500 or fewer): within target", "risk surfaces: none"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "over target") {
		t.Fatalf("unexpected over target:\n%s", out)
	}
}

func TestCheckOverTargetStillExitsZero(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	for i := 0; i < 9; i++ { // 9 files in 4 directories
		put(t, d, fmt.Sprintf("d%d/f.txt", i%4), fmt.Sprintf("x%d\n", i))
		put(t, d, fmt.Sprintf("d%d/g%d.txt", i%4, i), "y\n")
	}
	put(t, d, "big.txt", strings.Repeat("line\n", 600))
	out := r.must("check")
	for _, want := range []string{"files: 14 changed (aim for 10 or fewer): over target", "directories: 5 touched (aim for 3 or fewer): over target", "lines: ", "(aim for 500 or fewer): over target"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestCheckAsksOnlyAboveTheStopSize(t *testing.T) {
	for _, c := range []struct {
		lines       int
		state, last string
	}{
		{700, "over target", "carry on."},
		{1000, "over target", "carry on."},
		{1001, "over target", "stop and ask:"},
		{1200, "over target", "stop and ask:"},
	} {
		r := newRig(t)
		d := r.checkRepo()
		put(t, d, "big.txt", strings.Repeat("line\n", c.lines))
		out := r.must("check") // must fails on a non-zero exit
		want := fmt.Sprintf("lines: %d changed, %d production and 0 tests and config (aim for 500 or fewer): %s\n", c.lines, c.lines, c.state)
		if !strings.Contains(out, want) || !strings.Contains(out, "\n"+c.last) || !strings.Contains(out, "do not trim it to fit") {
			t.Fatalf("%d lines:\n%s", c.lines, out)
		}
	}
}

func TestCheckAsksOnlyAboveTheFileStop(t *testing.T) {
	for _, c := range []struct {
		files int
		last  string
	}{
		{15, "carry on."},
		{16, "stop and ask:"},
	} {
		r := newRig(t)
		d := r.checkRepo()
		for i := 0; i < c.files; i++ {
			put(t, d, fmt.Sprintf("f%d.txt", i), "x\n")
		}
		out := r.must("check") // must fails on a non-zero exit
		want := fmt.Sprintf("files: %d changed (aim for 10 or fewer): over target\n", c.files)
		if !strings.Contains(out, want) || !strings.Contains(out, "\n"+c.last) || !strings.Contains(out, "do not trim it to fit") {
			t.Fatalf("%d files:\n%s", c.files, out)
		}
	}
}

func TestCheckListsRiskPathsOnly(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	put(t, d, "services/api/go.mod", "module x\n")
	put(t, d, "internal/auth/login.go", "package auth\n")
	put(t, d, "internal/ok/main.go", "package ok\n")
	out := r.must("check")
	if !strings.Contains(out, "  services/api/go.mod") || !strings.Contains(out, "  internal/auth/login.go") || strings.Contains(out, "internal/ok/main.go") {
		t.Fatalf("risk list wrong:\n%s", out)
	}
}

func TestCheckCountsUntrackedStagedAndBinaryFiles(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	put(t, d, "new.txt", "a\nb\nc")           // untracked, 3 lines, no trailing newline
	put(t, d, "blob.bin", "\x00\x01\x02\n\n") // untracked binary: a file, no lines
	put(t, d, "staged.txt", "s\n")
	gitIn(t, d, "add", "staged.txt") // staged: 1 line
	out := r.must("check")
	if !strings.Contains(out, "files: 3 changed") || !strings.Contains(out, "lines: 4 changed") {
		t.Fatalf("counts wrong:\n%s", out)
	}
}

func TestCheckBinaryChangeToTrackedFileAddsNoLines(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	put(t, d, "b.bin", "\x00a\n")
	gitIn(t, d, "add", ".")
	gitIn(t, d, "commit", "-q", "-m", "bin")
	put(t, d, "b.bin", "\x00bb\n\x00")
	if out := r.must("check"); !strings.Contains(out, "files: 1 changed") || !strings.Contains(out, "lines: 0 changed") {
		t.Fatalf("binary:\n%s", out)
	}
}

func TestCheckBaseFlagAndMergeBase(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	gitIn(t, d, "checkout", "-q", "-b", "feature")
	put(t, d, "a.txt", "a\n")
	gitIn(t, d, "add", ".")
	gitIn(t, d, "commit", "-q", "-m", "a")
	if out := r.must("check"); !strings.Contains(out, "files: 1 changed") { // committed work counts against main
		t.Fatalf("default base:\n%s", out)
	}
	if out := r.must("check", "--base", "HEAD"); !strings.Contains(out, "files: 0 changed") {
		t.Fatalf("--base HEAD:\n%s", out)
	}
}

func TestCheckErrorsExitOne(t *testing.T) {
	r := newRig(t)
	r.cwd = t.TempDir()
	if _, errs, code := r.run("check"); code != 1 || !strings.Contains(errs, "not inside a git repository") {
		t.Fatalf("outside repo: %d %q", code, errs)
	}
	r.checkRepo()
	if _, errs, code := r.run("check", "--base", "nope"); code != 1 || !strings.Contains(errs, `unknown base "nope"`) {
		t.Fatalf("unknown base: %d %q", code, errs)
	}
}

func TestStatusAndSkillLeaveTheCheckToTheHook(t *testing.T) {
	r := newRig(t)
	r.cwd = r.repo("e")
	r.must("enroll")
	if out := r.must("status"); strings.Contains(out, "tacktic check`") || !strings.Contains(out, "A hook shows the size check") {
		t.Fatalf("status:\n%s", out)
	}
	r.must("install")
	skill := r.read(".tacktic/claude-plugin/plugin/skills/sample/SKILL.md")
	if strings.Contains(skill, "tacktic check") || !strings.Contains(skill, "at most 10 changed files") || !strings.Contains(skill, "Above 15\nchanged files or 1000 changed lines, stop") {
		t.Fatalf("skill:\n%s", skill)
	}
	if hooks := r.read(".tacktic/claude-plugin/plugin/hooks/hooks.json"); !strings.Contains(hooks, "hook claude finish") {
		t.Fatalf("hooks:\n%s", hooks)
	}
}

func TestHookCommandReadsTheHookInput(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	r.cwd = d
	r.must("enroll")
	put(t, d, "new.go", "x\n")
	in, err := json.Marshal(map[string]string{"cwd": d})
	if err != nil {
		t.Fatal(err)
	}
	r.in = string(in)
	if out := r.must("hook", "claude", "finish"); !strings.Contains(out, `"systemMessage"`) || !strings.Contains(out, "lines: 1 changed") {
		t.Fatalf("hook:\n%s", out)
	}
}

func TestCheckRiskPatternsMatchLikeGlobs(t *testing.T) {
	r := newRig(t)
	d := r.checkRepo()
	risky := []string{"go.mod", "a/b/go.mod", "auth/x.go", "internal/auth/login.go", "svc/authn.go", "a/my_oauth_client.go", "secrets.yaml", "db/migrations/001.sql", ".github/workflows/ci.yml"}
	plain := []string{"main.go", "a/go.mod.bak", "x/.github/workflows/ci.yml", "internal/ok/main.go"}
	for _, p := range append(append([]string{}, risky...), plain...) {
		put(t, d, p, "x\n")
	}
	out := r.must("check")
	for _, p := range risky {
		if !strings.Contains(out, "\n  "+p+"\n") {
			t.Errorf("%s should be listed:\n%s", p, out)
		}
	}
	for _, p := range plain {
		if strings.Contains(out, "\n  "+p+"\n") {
			t.Errorf("%s should not be listed:\n%s", p, out)
		}
	}
}

func TestUpdatePacksSkillsFromTheSource(t *testing.T) {
	r := newRig(t)
	if _, e, code := r.run("update"); code != 1 || !strings.Contains(e, "skills_source is not set") {
		t.Fatalf("no setting: %d %s", code, e)
	}
	src := filepath.Join(r.home, "skills")
	os.MkdirAll(filepath.Join(r.home, ".tacktic"), 0o755)
	os.WriteFile(filepath.Join(r.home, ".tacktic", "settings.yaml"), []byte("schema: 1\nskills_source: "+src+"\n"), 0o644)
	if _, e, code := r.run("update"); code != 1 || !strings.Contains(e, "skills source") {
		t.Fatalf("missing source: %d %s", code, e)
	}
	os.MkdirAll(filepath.Join(src, "mine"), 0o755)
	os.WriteFile(filepath.Join(src, "mine", "SKILL.md"), []byte("---\nname: mine\ndescription: Mine.\n---\nbody\n"), 0o644)
	if _, e, code := r.run("update"); code != 1 || !strings.Contains(e, "run tacktic install first") {
		t.Fatalf("not installed: %d %s", code, e)
	}
	r.must("install")
	out := r.must("update")
	if !strings.Contains(out, "packed 1 skills") {
		t.Fatalf("out: %s", out)
	}
	b, err := os.ReadFile(filepath.Join(r.home, ".tacktic", "claude-plugin", "plugin", "skills", "mine", "SKILL.md"))
	if err != nil || !strings.Contains(string(b), "'/opt/tacktic bin/tacktic' status") {
		t.Fatalf("packed skill: %v %s", err, b)
	}
}

func TestBareTackticPrintsUsageAndExitsZero(t *testing.T) {
	r := newRig(t)
	out, errs, code := r.run()
	helpOut, _, helpCode := r.run("--help")
	if code != 0 || helpCode != 0 || errs != "" {
		t.Fatalf("bare: code %d, help code %d, stderr %q", code, helpCode, errs)
	}
	if out != helpOut || !strings.Contains(out, "Usage: tacktic") {
		t.Fatalf("bare output differs from --help:\n%s", out)
	}
}

func TestUnknownCommandKeepsItsError(t *testing.T) {
	r := newRig(t)
	if _, errs, code := r.run("nope"); code != 2 || !strings.Contains(errs, "unexpected argument nope") {
		t.Fatalf("unknown command: %d %q", code, errs)
	}
}

func TestCompletionPrintsScriptPerShell(t *testing.T) {
	r := newRig(t)
	for shell, want := range map[string]string{
		"bash": "complete -C tacktic tacktic",
		"zsh":  "bashcompinit",
		"fish": "complete -f -c tacktic",
	} {
		if out := r.must("completion", shell); !strings.Contains(out, want) {
			t.Fatalf("%s script lacks %q:\n%s", shell, want, out)
		}
	}
	if _, errs, code := r.run("completion", "powershell"); code != 2 || errs == "" {
		t.Fatalf("unknown shell: %d %q", code, errs)
	}
	if _, errs, code := r.run("completion"); code != 2 || errs == "" {
		t.Fatalf("missing shell: %d %q", code, errs)
	}
}

func TestCompletionAnswersShellRequests(t *testing.T) {
	r := newRig(t)
	t.Setenv("COMP_LINE", "tacktic en")
	t.Setenv("COMP_POINT", "10")
	out, _, code := r.run()
	if code != 0 || !strings.Contains(out, "enroll") || strings.Contains(out, "install") {
		t.Fatalf("completion: %d %q", code, out)
	}
	t.Setenv("COMP_LINE", "tacktic check --b")
	t.Setenv("COMP_POINT", "17")
	if out, _, _ := r.run(); !strings.Contains(out, "--base") {
		t.Fatalf("flag completion: %q", out)
	}
}

func vibeRig(t *testing.T, withVibe bool) (*rig, string) {
	r := newRig(t)
	r.claude.vibe = withVibe
	vh := filepath.Join(r.home, "vibehome")
	t.Setenv("VIBE_HOME", vh)
	src := filepath.Join(r.home, "skills")
	os.MkdirAll(filepath.Join(src, "mine"), 0o755)
	os.WriteFile(filepath.Join(src, "mine", "SKILL.md"), []byte("---\nname: mine\ndescription: Mine.\nallowed-tools: Bash(ls)\n---\nbody\n"), 0o644)
	os.MkdirAll(filepath.Join(r.home, ".tacktic"), 0o755)
	os.WriteFile(filepath.Join(r.home, ".tacktic", "settings.yaml"), []byte("schema: 1\nskills_source: "+src+"\n"), 0o644)
	os.MkdirAll(filepath.Join(vh, "config.d"), 0o755)
	os.WriteFile(filepath.Join(vh, "config.d", "other.toml"), []byte("x = 1\n"), 0o644)
	r.must("install")
	return r, vh
}

func TestUpdateWithoutVibeWritesNothingForVibe(t *testing.T) {
	r, vh := vibeRig(t, false)
	r.must("update")
	if _, err := os.Stat(filepath.Join(r.home, ".tacktic", "vibe-skills")); err == nil {
		t.Fatal("vibe-skills written without vibe")
	}
	if _, err := os.Stat(filepath.Join(vh, "config.d", "tacktic.toml")); err == nil {
		t.Fatal("fragment written without vibe")
	}
}

func TestUpdatePacksPlainSkillsForVibeAndUninstallRemovesOnlyThose(t *testing.T) {
	r, vh := vibeRig(t, true)
	r.must("update")
	dir := filepath.Join(r.home, ".tacktic", "vibe-skills")
	b, err := os.ReadFile(filepath.Join(dir, "mine", "SKILL.md"))
	if err != nil || strings.Contains(string(b), "allowed-tools") || strings.Contains(string(b), "!`") || !strings.Contains(string(b), "status` first") {
		t.Fatalf("not plain: %v %s", err, b)
	}
	frag, _ := os.ReadFile(filepath.Join(vh, "config.d", "tacktic.toml"))
	if !strings.Contains(string(frag), "skill_paths = ["+strconv.Quote(dir)+"]") || !strings.Contains(string(frag), "schema 1") {
		t.Fatalf("fragment: %s", frag)
	}
	cl, _ := os.ReadFile(filepath.Join(r.home, ".tacktic", "claude-plugin", "plugin", "skills", "mine", "SKILL.md"))
	if !strings.Contains(string(cl), "allowed-tools") {
		t.Fatalf("claude flavor changed: %s", cl)
	}
	r.must("uninstall")
	for _, p := range []string{dir, filepath.Join(vh, "config.d", "tacktic.toml")} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s left behind", p)
		}
	}
	if o, _ := os.ReadFile(filepath.Join(vh, "config.d", "other.toml")); string(o) != "x = 1\n" {
		t.Fatalf("other fragment changed: %q", o)
	}
}

func TestVibeUpdateIsUndoneWhenClaudeUpdateFails(t *testing.T) {
	r, vh := vibeRig(t, true)
	r.must("update")
	skill := filepath.Join(r.home, "skills", "mine", "SKILL.md")
	os.WriteFile(skill, []byte("---\nname: mine\ndescription: Changed.\n---\nbody\n"), 0o644)
	os.WriteFile(filepath.Join(r.home, ".tacktic", "skills.yaml"), []byte("schema: 1\nbogus: 1\n"), 0o644) // makes the Claude step fail
	if _, _, code := r.run("update"); code != 1 {
		t.Fatalf("code %d", code)
	}
	b, _ := os.ReadFile(filepath.Join(r.home, ".tacktic", "vibe-skills", "mine", "SKILL.md"))
	if !strings.Contains(string(b), "description: Mine.") {
		t.Fatalf("vibe skills not restored: %s", b)
	}
	if _, err := os.Stat(filepath.Join(vh, "config.d", "tacktic.toml")); err != nil {
		t.Fatal("fragment lost")
	}
}

func agyRig(t *testing.T, withAgy bool) *rig {
	r, _ := vibeRig(t, false)
	r.claude.agy = withAgy
	return r
}

// agyCalls returns the recorded commands that are agy's: they name the
// agy-plugin folder or uninstall the plain name "tacktic".
func (f *fakeClaude) agyCalls() []string {
	var out []string
	for _, c := range f.calls {
		j := strings.Join(c, " ")
		if strings.Contains(j, "agy-plugin") || j == "plugin uninstall tacktic" {
			out = append(out, j)
		}
	}
	return out
}

func TestUpdateWithoutAgyWritesNothingForAgy(t *testing.T) {
	r := agyRig(t, false)
	r.must("update")
	if _, err := os.Stat(filepath.Join(r.home, ".tacktic", "agy-plugin")); err == nil {
		t.Fatal("agy-plugin written without agy")
	}
	if len(r.claude.agyCalls()) != 0 {
		t.Fatalf("agy commands run without agy: %v", r.claude.agyCalls())
	}
}

func TestUpdatePacksPlainPluginForAgyAndUninstallRemovesIt(t *testing.T) {
	r := agyRig(t, true)
	out, _, _ := r.run("update")
	if !strings.Contains(out, "Antigravity") {
		t.Fatalf("output: %q", out)
	}
	dir := filepath.Join(r.home, ".tacktic", "agy-plugin")
	b, err := os.ReadFile(filepath.Join(dir, "skills", "mine", "SKILL.md"))
	if err != nil || strings.Contains(string(b), "allowed-tools") || !strings.Contains(string(b), "status` first") {
		t.Fatalf("not plain: %v %s", err, b)
	}
	if got := r.claude.agyCalls(); len(got) != 2 || got[0] != "plugin validate "+dir || got[1] != "plugin install "+dir {
		t.Fatalf("agy calls: %v", got)
	}
	r.must("uninstall")
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("agy-plugin left behind")
	}
}

func TestAgyUpdateIsUndoneWhenClaudeUpdateFails(t *testing.T) {
	r := agyRig(t, true)
	r.must("update")
	os.WriteFile(filepath.Join(r.home, "skills", "mine", "SKILL.md"), []byte("---\nname: mine\ndescription: Changed.\n---\nbody\n"), 0o644)
	os.WriteFile(filepath.Join(r.home, ".tacktic", "skills.yaml"), []byte("schema: 1\nbogus: 1\n"), 0o644)
	if _, _, code := r.run("update"); code != 1 {
		t.Fatalf("code %d", code)
	}
	b, _ := os.ReadFile(filepath.Join(r.home, ".tacktic", "agy-plugin", "skills", "mine", "SKILL.md"))
	if !strings.Contains(string(b), "description: Mine.") {
		t.Fatalf("agy plugin not restored: %s", b)
	}
}

func TestCheckShowsProductionApartFromTests(t *testing.T) {
	for _, c := range []struct {
		production, tests int
		row, last         string
	}{
		{300, 400, "lines: 700 changed, 300 production and 400 tests and config (", "carry on."},
		{600, 600, "lines: 1200 changed, 600 production and 600 tests and config (", "stop and ask:"},
	} {
		r := newRig(t)
		d := r.checkRepo()
		put(t, d, "a.go", strings.Repeat("line\n", c.production))
		put(t, d, "a_test.go", strings.Repeat("line\n", c.tests))
		out := r.must("check")
		if !strings.Contains(out, c.row) || !strings.Contains(out, "\n"+c.last) {
			t.Fatalf("%d and %d lines:\n%s", c.production, c.tests, out)
		}
	}
}
