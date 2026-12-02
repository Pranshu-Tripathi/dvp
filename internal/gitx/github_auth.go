package gitx

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// gitRemoteIn runs a fetch or push with the repository's usual transport.
// A hub may have a gh login even when its SSH agent has no GitHub key.
func gitRemoteIn(dir string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := gitInContext(ctx, dir, args...)
	if err == nil || !githubKeyDenied(err.Error()) {
		return out, err
	}
	if _, missing := exec.LookPath("gh"); missing != nil {
		return "", fmt.Errorf("%w\nConfigure a GitHub SSH key, or install gh and run gh auth login --hostname github.com", err)
	}

	// Keep the remote name, its refspecs, and any separate push URL. Only
	// this Git invocation translates the standard GitHub SSH URLs to HTTPS.
	config := []string{
		"-c", "credential.https://github.com.helper=",
		"-c", "credential.https://github.com.helper=!gh auth git-credential",
	}
	for _, prefix := range []string{"git@github.com:", "ssh://git@github.com/", "ssh://git@github.com:22/", "ssh://git@ssh.github.com:443/"} {
		config = append(config, "-c", "url.https://github.com/.insteadOf="+prefix)
	}
	out, err = gitInContext(ctx, dir, append(config, args...)...)
	if err != nil {
		return "", fmt.Errorf("GitHub rejected the SSH key. The HTTPS retry with gh failed: %w\nCheck gh auth status --hostname github.com and the account's repository access", err)
	}
	return out, nil
}

func githubKeyDenied(message string) bool {
	for line := range strings.SplitSeq(message, "\n") {
		host, reason, _ := strings.Cut(strings.ToLower(strings.TrimSpace(line)), ": ")
		if (host == "git@github.com" || host == "git@ssh.github.com") && strings.HasPrefix(reason, "permission denied (") && strings.Contains(reason, "publickey") {
			return true
		}
	}
	return false
}
