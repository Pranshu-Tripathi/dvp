package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRestrictedArguments(t *testing.T) {
	for _, edit := range []bool{false, true} {
		s := NewRestrictedSession(t.TempDir(), "system", "opus", "max", edit)
		args := s.p.args("")
		for _, forbidden := range []string{"--resume", "--session-id", "--permission-prompt-tool", "--dangerously-skip-permissions"} {
			if slices.Contains(args, forbidden) {
				t.Fatalf("restricted session has %s", forbidden)
			}
		}
		tools := "Read,Grep,Glob --permission-mode dontAsk"
		if edit {
			tools = "Read,Grep,Glob,Write,Edit --permission-mode acceptEdits"
		}
		for _, flag := range []string{"--restricted", "--safe-mode", "--strict-mcp-config", "--no-session-persistence", "--tools " + tools, "--model opus --effort max"} {
			if !strings.Contains(strings.Join(args, " "), flag) {
				t.Fatalf("missing %s in %v", flag, args)
			}
		}
	}
}

func TestRestrictedCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(`#!/bin/sh
 read -r turn
 echo '{"type":"control_request","request_id":"1","request":{"subtype":"can_use_tool","tool_name":"Bash"}}'
 read -r reply
 case "$reply" in *deny*) ;; *) exit 1;; esac
 echo '{"type":"stream_event","event":{"delta":{"text":"partial"}}}'
 read -r next
`), 0755); err != nil {
		t.Fatal(err)
	}
	s := NewRestrictedSession(dir, "test", "", "", false)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := s.Turn(ctx, "stop", func(text string) {
		if text == "partial" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled turn: %v", err)
	}
	s.Close()
	if s.Alive() {
		t.Fatal("process survived cancellation")
	}
	if _, err := s.Turn(context.Background(), "again", nil); err == nil {
		t.Fatal("closed session restarted")
	}
}
