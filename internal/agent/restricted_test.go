package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"dv/internal/permit"
)

func TestRestrictedArguments(t *testing.T) {
	for _, edit := range []bool{false, true} {
		s := NewRestrictedSession(t.TempDir(), "system", "opus", "max", edit)
		args := s.p.args("")
		for _, forbidden := range []string{"--resume", "--session-id", "--dangerously-skip-permissions"} {
			if slices.Contains(args, forbidden) {
				t.Fatalf("restricted session has %s", forbidden)
			}
		}
		tools := "Read,Grep,Glob,AskUserQuestion --permission-mode manual"
		if edit {
			tools = "Read,Grep,Glob,Write,Edit,AskUserQuestion --permission-mode acceptEdits"
		}
		for _, flag := range []string{"--restricted", "--safe-mode", "--strict-mcp-config", "--no-session-persistence", "--permission-prompt-tool stdio", "--tools " + tools, "--model opus --effort max"} {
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
	_, err := s.Turn(ctx, "stop", func(event RestrictedEvent) {
		if event.Delta == "partial" {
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

func TestRestrictedActivity(t *testing.T) {
	for _, editable := range []bool{false, true} {
		s := NewRestrictedSession(t.TempDir(), "test", "", "", editable)
		var events []RestrictedEvent
		emit := func(e RestrictedEvent) { events = append(events, e) }
		for _, line := range []string{
			`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"thinking","thinking":"hidden"}}}`,
			`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"thinking":"hidden"}}}`,
			`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","name":"Read"}}}`,
			`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Read","input":{"file_path":"app.go","offset":42}},{"type":"tool_use","id":"b","name":"Grep","input":{"pattern":"fetch"}}]}}`,
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"b","is_error":true,"content":"hidden output"},{"type":"tool_result","tool_use_id":"a","content":"hidden source"}]}}`,
			`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c","name":"Edit","input":{"file_path":"app.go","old_string":"hidden diff"}},{"type":"tool_use","id":"d","name":"Write","input":{"file_path":"new.go","content":"hidden file"}}]}}`,
		} {
			var m message
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				t.Fatal(err)
			}
			s.activity(&m, emit)
		}
		data, err := json.Marshal(events)
		if err != nil || strings.Contains(string(data), "hidden") {
			t.Fatalf("unsafe activity: %s %v", data, err)
		}
		want := 6
		if editable {
			want = 8
		}
		if len(events) != want || events[0].Block.Kind != "thinking" || events[1].Block.Tool != "Read" || events[2].Call.ToolID != "a" || events[4].Call.ToolID != "b" || !events[4].Call.Result.IsError || events[5].Call.Result.IsError {
			t.Fatalf("unexpected activity: %s", data)
		}
	}
}

func TestRestrictedQuestion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(`#!/bin/sh
 read -r turn
 echo '{"type":"control_request","request_id":"other","request":{"subtype":"can_use_tool","tool_name":"Edit","input":{"file_path":"test"}}}'
 read -r reply
 case "$reply" in *deny*) ;; *) exit 1;; esac
 echo '{"type":"control_request","request_id":"q","request":{"subtype":"can_use_tool","tool_name":"AskUserQuestion","input":{"questions":[{"question":"Which?","options":[{"label":"A"},{"label":"B"}]}]},"permission_suggestions":[{"type":"setMode"}]}}'
 read -r reply
 case "$reply" in *updatedPermissions*) exit 2;; *updatedInput*answers*Which*A*) echo '{"type":"result","result":"received"}';; *) exit 3;; esac
`), 0755); err != nil {
		t.Fatal(err)
	}
	s := NewRestrictedSession(dir, "test", "", "", false)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := s.Turn(ctx, "choose", func(event RestrictedEvent) {
		if event.Questions == nil || len(*event.Questions) == 0 {
			return
		}
		q := (*event.Questions)[0]
		i := 0
		a := permit.Answer{Allow: true, Answers: map[string]string{"Which?": "A"}, Suggestion: &i}
		if q.Tool != "AskUserQuestion" || s.Answer("stale", a) || !s.Answer(q.ID, a) || s.Answer(q.ID, a) {
			t.Fatal("expected one answer for the pending question")
		}
	})
	if err != nil || result != "received" {
		t.Fatalf("got %q, %v", result, err)
	}
}
