package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dv/internal/store"
)

func boardBaseRequest(t *testing.T, handler http.HandlerFunc, id string, body any, want int) []byte {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b))
	req.SetPathValue("id", id)
	w := httptest.NewRecorder()
	handler(w, req)
	if w.Code != want {
		t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
	}
	return w.Body.Bytes()
}

func TestPublicationBaseFromInbox(t *testing.T) {
	r := newTrunkRepo(t)
	s := r.s
	r.git(r.other, "switch", "-c", "release/v2")
	r.write(filepath.Join(r.other, "release.txt"), "different")
	r.git(r.other, "add", ".")
	r.git(r.other, "commit", "-qm", "release")
	r.git(r.other, "push", "origin", "release/v2")
	branches, err := s.repo.OriginBranches()
	if err != nil || !slices.Contains(branches, "release/v2") {
		t.Fatal(branches, err)
	}
	out := boardBaseRequest(t, s.handleAddTicket, "", map[string]string{"title": "Feature", "baseBranch": "main"}, 200)
	var tk store.Ticket
	if err := json.Unmarshal(out, &tk); err != nil || tk.BaseBranch != "main" {
		t.Fatal(tk, err)
	}
	boardBaseRequest(t, s.handlePatchTicket, tk.ID, map[string]string{"baseBranch": "--bad"}, 400)
	boardBaseRequest(t, s.handlePatchTicket, tk.ID, map[string]string{"baseBranch": "release/v2"}, 200)
	tk, err = s.moveTicket(tk.ID, "review", "")
	if err != nil || tk.BaseBranch != "release/v2" || s.headOf(tk) != r.git(r.other, "rev-parse", "HEAD") {
		t.Fatal(tk, err)
	}
	boardBaseRequest(t, s.handlePatchTicket, tk.ID, map[string]string{"baseBranch": "main"}, 400)
	r.write(filepath.Join(tk.Worktree, "change.txt"), "ours")
	r.git(tk.Worktree, "add", ".")
	r.git(tk.Worktree, "commit", "-qm", "ours")
	if files := r.git(tk.Worktree, "diff", "--name-only", s.baseOf(tk)+"...HEAD"); files != "change.txt" {
		t.Fatal(files)
	}
	tk, err = s.board.Update(tk.ID, func(x *store.Ticket) error { x.HandedAt = s.headOf(tk); return nil })
	if err != nil {
		t.Fatal(err)
	}
	fakeGH(t)
	boardBaseRequest(t, s.handleMoveTicket, tk.ID, map[string]string{"stage": "github"}, 409)
	boardBaseRequest(t, s.handleMoveTicket, tk.ID, map[string]string{"stage": "merged"}, 409)
	boardBaseRequest(t, s.handlePublish, tk.ID, publication{Action: "preview", BaseBranch: tk.Branch}, 400)
	var p publicationPreview
	preview := publication{Action: "preview", BaseBranch: tk.BaseBranch}
	if err := json.Unmarshal(boardBaseRequest(t, s.handlePublish, tk.ID, preview, 200), &p); err != nil || p.Commits != 1 || p.Files != 1 || p.Rebase {
		t.Fatal(err, p)
	}
	if out := r.git(r.other, "ls-remote", "origin", "refs/heads/"+tk.Branch); out != "" {
		t.Fatal("preview pushed", out)
	}
	req := publication{Action: "publish", BaseBranch: tk.BaseBranch, Head: p.Head, BaseSHA: "stale"}
	boardBaseRequest(t, s.handlePublish, tk.ID, req, 409)
	req.Head, req.BaseSHA = "stale", p.BaseSHA
	boardBaseRequest(t, s.handlePublish, tk.ID, req, 409)
	req.Head, req.Action = p.Head, "approve"
	boardBaseRequest(t, s.handlePublish, tk.ID, req, 200)
	got, _ := s.board.Get(tk.ID)
	if got.PR != 7 || !got.Merging || got.GitHub.Base != "release/v2" {
		t.Fatal(got)
	}
}

func TestPublicationBaseChange(t *testing.T) {
	r := newTrunkRepo(t)
	s := r.s
	fakeGH(t)
	r.git(r.other, "push", "origin", "main:release")
	tk := r.ticketOn("normal", "review", "a", "one")
	p, err := s.previewPublication(tk, "release")
	if err != nil || p.Rebase {
		t.Fatal(p, err)
	}
	boardBaseRequest(t, s.handlePublish, tk.ID, publication{"publish", "release", p.BaseSHA, p.Head}, 200)
	got, _ := s.board.Get(tk.ID)
	if got.Merging || got.GitHub.Base != "release" || got.BaseBranch != "release" || got.PR != 7 {
		t.Fatal(got)
	}
	// The old base includes work that is missing from release.
	r.land("main-only", "unrelated", "main work")
	tk = r.ticketOn("diverged", "review", "b", "ours")
	p, err = s.previewPublication(tk, "release")
	if err != nil || !p.Rebase || p.Commits != 2 {
		t.Fatal(p, err)
	}
	req := publication{"publish", "release", p.BaseSHA, p.Head}
	boardBaseRequest(t, s.handlePublish, tk.ID, req, 400)
	req.Action = "rebase"
	boardBaseRequest(t, s.handlePublish, tk.ID, req, 200)
	got, _ = s.board.Get(tk.ID)
	if got.BaseBranch != "release" || got.PR != 0 || got.Stage != "review" || got.Merging || got.HandedAt == p.Head {
		t.Fatal(got)
	}
	if _, err = os.Stat(filepath.Join(tk.Worktree, "main-only")); !os.IsNotExist(err) {
		t.Fatal("published unrelated work", err)
	}
	if out := r.git(r.other, "ls-remote", "origin", "refs/heads/diverged"); strings.TrimSpace(out) != "" {
		t.Fatal("pushed local rebase", out)
	}
	p, err = s.previewPublication(got, "release")
	if err != nil || p.Rebase || p.Commits != 1 || p.Files != 1 {
		t.Fatal(p, err)
	}
}
