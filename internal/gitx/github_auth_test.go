package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestGitHubSSHRetry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX transport fixtures")
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	up := tempRepo(t, map[string]string{"a": "first"})
	commitAll(t, up, "initial")
	pushRepo := filepath.Join(t.TempDir(), "published.git")
	git(t, up, "init", "-q", "--bare", pushRepo)
	dir := filepath.Join(t.TempDir(), "checkout")
	git(t, up, "clone", "-q", up.Root, dir)
	repo, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	const fetchURL = "git@github.com:example/project.git"
	const pushURL = "ssh://git@github.com/example/fork.git"
	git(t, repo, "remote", "set-url", "origin", fetchURL)
	git(t, repo, "remote", "set-url", "--push", "origin", pushURL)
	config := func() string {
		b, err := os.ReadFile(filepath.Join(dir, ".git", "config"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	original := config()
	write(t, up, "b", "second")
	commitAll(t, up, "next")
	execDir, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Exercise Git's real remote rewriting, credential lookup, fetch,
	// and push against local repositories. Only the network is replaced.
	script("test-ssh", `
if [ "${DV_TEST_SSH_WORKS:-}" = yes ]; then exec git-upload-pack "$DV_TEST_FETCH"; fi
echo "${DV_TEST_SSH_FAILURE:-git@github.com: Permission denied (publickey).}" >&2
exit 255`)
	script("gh", `
test "$1 $2 $3" = "auth git-credential get" || exit 0
cat >/dev/null
echo helper >> "$DV_TEST_LOG"
printf 'username=test\npassword=test-only\n'`)
	script("git-remote-https", `
case "$2" in
  https://github.com/example/project.git) export DV_TEST_REPO="$DV_TEST_FETCH" ;;
  https://github.com/example/fork.git) export DV_TEST_REPO="$DV_TEST_PUSH" ;;
  *) exit 1 ;;
esac
reply=$(printf 'protocol=https\nhost=github.com\n\n' | git credential fill)
case "$reply" in *password=test-only*) ;; *) exit 1 ;; esac
exec git remote-ext "$1" 'dv-test-service %S'`)
	script("dv-test-service", `exec "$1" "$DV_TEST_REPO"`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+strings.TrimSpace(string(execDir))+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_EXEC_PATH", bin)
	t.Setenv("GIT_SSH_COMMAND", "test-ssh")
	t.Setenv("GIT_SSH_VARIANT", "ssh")
	t.Setenv("DV_TEST_FETCH", up.Root)
	t.Setenv("DV_TEST_PUSH", pushRepo)
	log := filepath.Join(bin, "calls")
	t.Setenv("DV_TEST_LOG", log)
	if err := repo.FetchStale(time.Second); err != nil {
		t.Fatal(err)
	}
	output := func(r *Repo, args ...string) string {
		t.Helper()
		out, err := r.run(args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	branch := up.Head().Branch
	tip := output(up, "rev-parse", "HEAD")
	if got := output(repo, "rev-parse", "origin/"+branch); got != tip {
		t.Fatal("remote-tracking ref was not updated")
	}
	if config() != original {
		t.Fatal("fetch changed repository configuration")
	}
	git(t, repo, "checkout", "-qb", "ticket-test", "origin/"+branch)
	if err := Push(dir, "ticket-test"); err != nil {
		t.Fatal(err)
	}
	if got := output(repo, "--git-dir", pushRepo, "rev-parse", "refs/heads/ticket-test"); got != tip {
		t.Fatal("pushed to the wrong destination")
	}
	if got := output(repo, "config", "branch.ticket-test.remote"); got != "origin" {
		t.Fatal("lost tracking remote", got)
	}
	if got := output(repo, "remote", "get-url", "--push", "origin"); got != pushURL {
		t.Fatal("rewrote push URL", got)
	}

	t.Setenv("DV_TEST_SSH_FAILURE", "Host key verification failed.")
	if err := repo.Fetch(); err == nil || !strings.Contains(err.Error(), "Host key verification failed") {
		t.Fatal("expected original verification error", err)
	}
	t.Setenv("DV_TEST_SSH_WORKS", "yes")
	if err := repo.Fetch(); err != nil {
		t.Fatal("working SSH transport failed", err)
	}
	calls, err := os.ReadFile(log)
	if err != nil || strings.Count(string(calls), "helper\n") != 2 {
		t.Fatalf("unexpected credential calls: %q, %v", calls, err)
	}
}

func TestGitHubKeyDenied(t *testing.T) {
	for _, input := range []string{
		"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.",
		"  git@ssh.github.com: Permission denied (publickey,keyboard-interactive).",
	} {
		if !githubKeyDenied(input) {
			t.Errorf("missed %q", input)
		}
	}
	for _, input := range []string{
		"git@other.example: Permission denied (publickey).",
		"git@github.com.example: Permission denied (publickey).",
		"Host key verification failed.",
		"ERROR: Repository not found.",
		" ! [rejected] main -> main (non-fast-forward)",
	} {
		if githubKeyDenied(input) {
			t.Errorf("unexpected retry for %q", input)
		}
	}
}
