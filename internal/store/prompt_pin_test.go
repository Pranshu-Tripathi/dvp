package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestTicketFamilyKeepsItsPromptSnapshot(t *testing.T) {
	root := t.TempDir()
	board, err := OpenBoard(root, "", "repo")
	if err != nil {
		t.Fatal(err)
	}
	add := func(parent string) Ticket {
		t.Helper()
		ticket, err := board.Add(Ticket{Title: "Work", Parent: parent})
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
	pin := func(ticket Ticket) PromptPin {
		t.Helper()
		p, err := board.PinPrompts(ticket.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	without := add("")
	if got := pin(without); got != (PromptPin{}) {
		t.Fatal(got)
	}

	lib := PromptLibrary{Version: "first", Groups: map[string]PromptGroup{
		"prompts": {Commit: "p1", Files: map[string]PromptFile{"system.md": {Data: []byte("shared")}}},
		"skills":  {Commit: "s1", Files: map[string]PromptFile{"skills/example/tools/run": {Data: []byte{0, 1, 2}, Executable: true}}},
	}}
	if err := board.SavePromptLibrary(lib); err != nil {
		t.Fatal(err)
	}
	parent := add("")
	before := add(parent.ID)
	want := PromptPin{Version: "first", Prompts: "p1", Skills: "s1"}
	if got := pin(before); got != want {
		t.Fatal(got)
	}
	if got := pin(parent); got != want {
		t.Fatal(got)
	}
	lib.Version = "second"
	lib.Groups["prompts"] = PromptGroup{Commit: "p2"}
	if err := board.SavePromptLibrary(lib); err != nil {
		t.Fatal(err)
	}
	board, err = OpenBoard(root, "", "repo")
	if err != nil {
		t.Fatal(err)
	}
	child := add(parent.ID)
	if child.PromptPin == nil || *child.PromptPin != want || pin(child) != want {
		t.Fatalf("child pin %v", child.PromptPin)
	}
	if got := pin(without); got != (PromptPin{}) {
		t.Fatal(got)
	}
	if got := pin(add("")); got != (PromptPin{Version: "second", Prompts: "p2", Skills: "s1"}) {
		t.Fatal(got)
	}
	dir, err := board.PromptDir(want.Version)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "system.md")); err != nil || string(raw) != "shared" {
		t.Fatalf("old prompt %q, %v", raw, err)
	}
	asset := filepath.Join(dir, "plugin", "skills", "example", "tools", "run")
	if raw, err := os.ReadFile(asset); err != nil || !bytes.Equal(raw, []byte{0, 1, 2}) {
		t.Fatalf("asset %v, %v", raw, err)
	}
	if info, err := os.Stat(asset); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("asset mode %v, %v", info, err)
	}
}

func TestInvalidSkillPathLeavesTicketUnpinned(t *testing.T) {
	board, err := OpenBoard(t.TempDir(), "", "repo")
	if err != nil {
		t.Fatal(err)
	}
	lib := PromptLibrary{Version: "bad", Groups: map[string]PromptGroup{"skills": {Files: map[string]PromptFile{"skills/../.claude-plugin/hooks.json": {}}}}}
	if err := board.SavePromptLibrary(lib); err != nil {
		t.Fatal(err)
	}
	ticket, err := board.Add(Ticket{Title: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := board.PinPrompts(ticket.ID); err == nil {
		t.Fatal("accepted traversal")
	}
	got, err := board.Get(ticket.ID)
	if err != nil || got.PromptPin != nil {
		t.Fatalf("pin %v, %v", got.PromptPin, err)
	}
	dir, _ := board.PromptDir(lib.Version)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("failed snapshot published: %v", err)
	}
}
