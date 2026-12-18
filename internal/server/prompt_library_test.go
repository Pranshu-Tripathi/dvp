package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"dv/internal/gitx"
	"dv/internal/store"
)

func TestPromptArchiveSelectsSourceFolder(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for path, data := range map[string]string{"board/system.md": "shared", "board/plan-review.md": "role", "board/skills/helper/run": "\x00\xff", "board2/system.md": "other", "board/README.md": "ignore"} {
		header := zip.FileHeader{Name: "owner-sha/" + path}
		if path == "board/skills/helper/run" {
			header.SetMode(0755)
		}
		f, err := z.CreateHeader(&header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	files, err := promptArchive(buf.Bytes(), "board")
	if err != nil || len(files) != 3 || string(files["skills/helper/run"].Data) != "\x00\xff" || string(files["plan-review.md"].Data) != "role" {
		t.Fatalf("archive selection: %v, %v", files, err)
	}
	if !files["skills/helper/run"].Executable {
		t.Fatal("lost the helper executable permission")
	}
	if _, err := promptArchive(buf.Bytes(), "missing"); err == nil {
		t.Fatal("accepted a missing folder")
	}
}

func TestApplyPreviewKeepsOtherGroupAndLastWorkingCopy(t *testing.T) {
	board, err := store.OpenBoard(t.TempDir(), "", "test")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{board: board, repo: &gitx.Repo{GitDir: ".git", CommonDir: ".git"}}
	source := store.PromptSource{Repo: "owner/repo", Folder: "project"}
	initial := store.PromptLibrary{Version: "previous", Source: source, Groups: map[string]store.PromptGroup{
		"prompts": {Commit: "a", Source: source, Files: map[string]store.PromptFile{"system.md": {Data: []byte("old")}, "build.md": {Data: []byte("removed")}}},
		"skills":  {Commit: "a", Source: source, Files: map[string]store.PromptFile{"skills/tool/SKILL.md": {Data: []byte("keep")}}},
	}}
	if err := board.SavePromptLibrary(initial); err != nil {
		t.Fatal(err)
	}
	preview := previewPrompts(initial, source, "b", map[string]store.PromptFile{"system.md": {Data: []byte("new")}, "scope.md": {Data: []byte("scope")}})
	changes := preview.Groups["prompts"].Changes
	if len(changes) != 3 || changes[0].Status != "Removed" || changes[1].Status != "Added" || changes[2].Status != "Modified" || changes[2].Before != "old" {
		t.Fatalf("changes: %+v", changes)
	}
	s.prompts.pending = preview
	apply := func(id string, names []string, want int) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"id": id, "groups": names})
		w := httptest.NewRecorder()
		s.handleApplyPrompts(w, httptest.NewRequest("POST", "/", bytes.NewReader(body)))
		if w.Code != want {
			t.Fatalf("apply: %d %s", w.Code, w.Body.String())
		}
	}
	apply("stale", []string{"prompts"}, 409)
	apply(preview.ID, []string{"prompts", "invalid"}, 400)
	preserved, _ := board.PromptLibrary()
	if preserved.Version != "previous" {
		t.Fatal("failed apply changed library")
	}
	apply(preview.ID, []string{"prompts"}, 200)
	apply(preview.ID, []string{"prompts"}, 409)
	got, err := board.PromptLibrary()
	if err != nil || got.Groups["prompts"].Commit != "b" || string(got.Groups["prompts"].Files["system.md"].Data) != "new" || got.Groups["skills"].Commit != "a" || string(got.Groups["skills"].Files["skills/tool/SKILL.md"].Data) != "keep" {
		t.Fatalf("saved library %+v, %v", got, err)
	}
}

func TestPromptSourceRejectsUnsafeFiles(t *testing.T) {
	for _, name := range []string{"skills/../outside", "skills/tool/link"} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		header := zip.FileHeader{Name: "root/" + name}
		if strings.HasSuffix(name, "link") {
			header.SetMode(os.ModeSymlink | 0777)
		}
		if _, err := z.CreateHeader(&header); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := promptArchive(b.Bytes(), ""); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
}

func TestEditPromptVersions(t *testing.T) {
	board, err := store.OpenBoard(t.TempDir(), "", "test")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{board: board, repo: &gitx.Repo{GitDir: ".git", CommonDir: ".git"}}
	save := func(body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		s.handleEditPrompt(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	save(`{"name":"../build.md"}`, 400)
	save(`{"name":"build.md","text":"run tests"}`, 200)
	save(`{"name":"build.md","text":"stale"}`, 409)
	lib, _ := board.PromptLibrary()
	save(`{"name":"build.md","version":"`+lib.Version+`","reset":true}`, 200)
	next, _ := board.PromptLibrary()
	edits := next.Edits["build.md"]
	if next.Version == lib.Version || len(edits) != 2 || edits[0].Text != "run tests" || !edits[1].Reset {
		t.Fatal(next)
	}
}
