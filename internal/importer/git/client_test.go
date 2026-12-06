package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	c := &Client{}
	ok := []string{
		"https://github.com/owner/repo.git",
		"https://github.com/owner/repo",
		"ssh://git@github.com/owner/repo.git",
		"git@github.com:owner/repo.git",
	}
	for _, u := range ok {
		if err := c.validateURL(u); err != nil {
			t.Errorf("validateURL(%q) = %v, want nil", u, err)
		}
	}
	bad := []string{
		"",
		"--upload-pack=touch /tmp/x",
		"-oProxyCommand=x",
		"http://github.com/owner/repo",
		"file:///etc",
		"/local/path",
		"ext::sh -c touch% /tmp/x",
		"https:///owner/repo",
		"ssh://-oProxyCommand=x/repo",
		"git@host:-oProxyCommand",
		"https://github.com/owner/repo name",
	}
	for _, u := range bad {
		if err := c.validateURL(u); err == nil {
			t.Errorf("validateURL(%q) = nil, want error", u)
		}
	}
}

func TestRepoName(t *testing.T) {
	cases := map[string]string{
		"https://github.com/owner/repo.git": "repo",
		"https://github.com/owner/repo/":    "repo",
		"git@github.com:owner/my.repo.git":  "my.repo",
		"ssh://git@host/a/b%20c":            "b-c",
		"https://github.com/":               "repo",
		"git@host:../../etc":                "etc",
	}
	for in, want := range cases {
		if got := RepoName(in); got != want {
			t.Errorf("RepoName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedact(t *testing.T) {
	if got, want := Redact("https://user:tok@github.com/o/r.git"), "https://***@github.com/o/r.git"; got != want {
		t.Errorf("Redact = %q, want %q", got, want)
	}
	if got, want := Redact("ssh://git@github.com:22/o/r.git"), "ssh://***@github.com:22/o/r.git"; got != want {
		t.Errorf("Redact = %q, want %q", got, want)
	}
	if got, want := Redact("https://github.com/o/r.git"), "https://github.com/o/r.git"; got != want {
		t.Errorf("Redact changed a URL without credentials: %q", got)
	}
	if got := redactAll("fatal: unable to access 'https://tok@github.com/o/r/'"); strings.Contains(got, "tok") {
		t.Errorf("redactAll leaked the token: %q", got)
	}
	if got := Redact("git@github.com:o/r.git"); got != "git@github.com:o/r.git" {
		t.Errorf("redact changed an scp-style URL: %q", got)
	}
}

// gitRun runs git in dir with a fixed identity, failing the test on error.
func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// newSourceRepo makes a local repository to clone, with a hook that would
// leave a marker file if hooks ran.
func newSourceRepo(t *testing.T) (src, marker string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	src = t.TempDir()
	marker = filepath.Join(t.TempDir(), "hook-ran")
	gitRun(t, src, "init", "--quiet", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "node_modules", "x.js"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, src, "add", ".")
	gitRun(t, src, "commit", "--quiet", "-m", "init")
	return src, marker
}

func TestCloneChecksOutAndRemoves(t *testing.T) {
	src, _ := newSourceRepo(t)
	work := t.TempDir()
	c, err := NewClient(work)
	if err != nil {
		t.Fatal(err)
	}
	c.allowLocal = true

	dir, err := c.Clone(context.Background(), "file://"+src, CloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(dir) != work || !strings.HasPrefix(filepath.Base(dir), filepath.Base(src)+"-") {
		t.Errorf("clone folder = %q, want %s/%s-*", dir, work, filepath.Base(src))
	}
	if _, err := os.Stat(filepath.Join(dir, "main.go")); err != nil {
		t.Errorf("main.go not checked out: %v", err)
	}
	if err := c.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("clone still on disk after Remove: %v", err)
	}
}

func TestCloneDoesNotRunHooks(t *testing.T) {
	src, marker := newSourceRepo(t)
	// A global post-checkout hook in the environment's git config would run
	// on a normal clone; the client must disable hooks.
	hooks := t.TempDir()
	hook := filepath.Join(hooks, "post-checkout")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.hooksPath")
	t.Setenv("GIT_CONFIG_VALUE_0", hooks)

	c, err := NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.allowLocal = true
	if _, err := c.Clone(context.Background(), "file://"+src, CloneOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a hook ran during clone")
	}
}

func TestCloneFailureLeavesNothing(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	work := t.TempDir()
	c, err := NewClient(work)
	if err != nil {
		t.Fatal(err)
	}
	c.allowLocal = true
	if _, err := c.Clone(context.Background(), "file://"+filepath.Join(t.TempDir(), "missing"), CloneOptions{}); err == nil {
		t.Fatal("want error cloning a missing repo")
	}
	entries, _ := os.ReadDir(work)
	if len(entries) != 0 {
		t.Errorf("work folder not empty after failed clone: %v", entries)
	}
}

func TestCloneRefusesLocalByDefault(t *testing.T) {
	c, err := NewClient(t.TempDir())
	if err != nil {
		t.Skip("git not installed")
	}
	if _, err := c.Clone(context.Background(), "file:///etc", CloneOptions{}); err == nil {
		t.Error("want error for file:// URL")
	}
}

func TestRemoveRefusesOutsideWorkDir(t *testing.T) {
	c := &Client{workDir: t.TempDir()}
	other := t.TempDir()
	if err := c.Remove(other); err == nil {
		t.Error("Remove outside the work folder: want error")
	}
	if err := c.Remove(c.workDir); err == nil {
		t.Error("Remove of the work folder itself: want error")
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("folder outside work dir was touched: %v", err)
	}
}

func TestPrune(t *testing.T) {
	work := t.TempDir()
	c := &Client{workDir: work}
	for _, name := range []string{"a-1", "b-2"} {
		if err := os.MkdirAll(filepath.Join(work, name, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Prune(); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(work)
	if len(entries) != 0 {
		t.Errorf("work folder not empty after Prune: %v", entries)
	}
	if _, err := os.Stat(work); err != nil {
		t.Errorf("work folder itself was removed: %v", err)
	}
}
