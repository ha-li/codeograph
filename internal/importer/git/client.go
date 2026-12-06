// Package git clones repositories with the git command-line tool. It is the
// low-level client the importer package uses for URL imports.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Client clones repositories into a working folder.
type Client struct {
	gitPath string
	workDir string
	// allowLocal permits local paths and file:// URLs. Only this package's
	// tests set it: the app clones remote repositories, and imports local
	// folders without git.
	allowLocal bool
}

// NewClient returns a Client that clones into workDir, creating it if needed.
// It fails if git is not installed.
func NewClient(workDir string) (*Client, error) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("git is not installed: %w", err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, fmt.Errorf("create work folder: %w", err)
	}
	return &Client{gitPath: gitPath, workDir: workDir}, nil
}

// CloneOptions control a clone.
type CloneOptions struct {
	// Branch to check out; empty means the remote's default branch.
	Branch string
	// Depth of history to fetch; zero means 1 (the latest commit only).
	Depth int
}

// Clone clones rawURL into a new folder under the work folder and returns the
// folder's path. On failure nothing is left behind.
//
// The repository is untrusted, so the clone runs with hooks disabled, local
// and ext:: transports refused, Git LFS downloads skipped, symlinks written as
// plain files, and no interactive credential prompts.
func (c *Client) Clone(ctx context.Context, rawURL string, opts CloneOptions) (string, error) {
	if err := c.validateURL(rawURL); err != nil {
		return "", err
	}
	if strings.HasPrefix(opts.Branch, "-") {
		return "", fmt.Errorf("invalid branch %q", opts.Branch)
	}
	depth := opts.Depth
	if depth <= 0 {
		depth = 1
	}

	dest, err := os.MkdirTemp(c.workDir, RepoName(rawURL)+"-")
	if err != nil {
		return "", fmt.Errorf("create clone folder: %w", err)
	}

	fileProtocol := "never"
	if c.allowLocal {
		fileProtocol = "always"
	}
	args := []string{
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.symlinks=false",
		"-c", "protocol.file.allow=" + fileProtocol,
		"-c", "protocol.ext.allow=never",
		"clone", "--quiet", "--no-tags", "--single-branch",
		"--depth", strconv.Itoa(depth),
	}
	if opts.Branch != "" {
		args = append(args, "--branch", opts.Branch)
	}
	args = append(args, "--", rawURL, dest)

	cmd := exec.CommandContext(ctx, c.gitPath, args...)
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_LFS_SKIP_SMUDGE=1",
	)
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(dest)
		msg := strings.TrimSpace(stderr.String())
		return "", fmt.Errorf("git clone %s: %w: %s", Redact(rawURL), err, redactAll(msg))
	}
	return dest, nil
}

// Remove deletes a clone made by this client. It refuses paths outside the
// work folder.
func (c *Client) Remove(dir string) error {
	rel, err := relPath(c.workDir, dir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("%q is not a clone in %q", dir, c.workDir)
	}
	return os.RemoveAll(dir)
}

// Prune deletes every clone in the work folder, such as those left by an
// earlier run. The work folder itself stays.
func (c *Client) Prune() error {
	entries, err := os.ReadDir(c.workDir)
	if err != nil {
		return fmt.Errorf("read work folder: %w", err)
	}
	var errs []error
	for _, e := range entries {
		if err := c.Remove(filepath.Join(c.workDir, e.Name())); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// relPath returns target relative to base, after making both absolute.
func relPath(base, target string) (string, error) {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	return filepath.Rel(absBase, absTarget)
}

// scpLikePattern matches the user@host:path form ssh remotes use, e.g.
// git@github.com:owner/repo.git.
const scpLikePattern = `^[A-Za-z0-9._-]+@[A-Za-z0-9][A-Za-z0-9.-]*:[^-/][^\s]*$`

func (c *Client) validateURL(rawURL string) error {
	if rawURL == "" {
		return errors.New("repository URL is empty")
	}
	if strings.HasPrefix(rawURL, "-") || strings.ContainsAny(rawURL, " \t\r\n") {
		return fmt.Errorf("invalid repository URL %q", Redact(rawURL))
	}
	if c.allowLocal {
		return nil
	}
	if regexp.MustCompile(scpLikePattern).MatchString(rawURL) {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid repository URL %q", Redact(rawURL))
	}
	switch u.Scheme {
	case "https", "ssh":
	default:
		return fmt.Errorf("unsupported repository URL %q: use https://, ssh:// or user@host:path", Redact(rawURL))
	}
	if u.Host == "" || strings.HasPrefix(u.Host, "-") {
		return fmt.Errorf("repository URL %q has no host", Redact(rawURL))
	}
	return nil
}

// unsafeNamePattern matches runs of characters not safe in a folder name.
const unsafeNamePattern = `[^A-Za-z0-9._-]+`

// RepoName derives a short, file-system-safe name from a clone URL:
// "https://github.com/owner/repo.git" gives "repo".
func RepoName(rawURL string) string {
	p := rawURL
	if u, err := url.Parse(rawURL); err == nil && u.Scheme != "" {
		p = u.Path
	} else if i := strings.LastIndex(rawURL, ":"); i >= 0 {
		p = rawURL[i+1:]
	}
	name := path.Base(strings.TrimRight(p, "/"))
	name = strings.TrimSuffix(name, ".git")
	name = strings.Trim(regexp.MustCompile(unsafeNamePattern).ReplaceAllString(name, "-"), "-.")
	if name == "" {
		return "repo"
	}
	return name
}

// Redact hides credentials embedded in a URL (https://token@host/...).
func Redact(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.User == nil || u.Scheme == "" {
		return rawURL
	}
	// Rebuild without the user info and put a plain placeholder in its
	// place: url.User("***") would be escaped to %2A%2A%2A.
	u.User = nil
	return strings.Replace(u.String(), "://", "://***@", 1)
}

// urlCredsPattern matches the user-info part of URLs in free text.
const urlCredsPattern = `(://)[^/@\s]+@`

// redactAll hides credentials in any URLs within s, such as git's stderr.
func redactAll(s string) string {
	return regexp.MustCompile(urlCredsPattern).ReplaceAllString(s, "${1}***@")
}
