package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func exploreCall(t *testing.T, s *Server, in exploreRequest, want int) workspace {
	t.Helper()
	body, _ := json.Marshal(in)
	w := httptest.NewRecorder()
	s.handleExplore(w, httptest.NewRequest("POST", "/", bytes.NewReader(body)))
	if w.Code != want {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var result struct{ Space workspace }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Space
}

func TestExploreStreamAndReuse(t *testing.T) {
	r := newTrunkRepo(t)
	fake := filepath.Join(os.Getenv("PATH"), "claude")
	if err := os.WriteFile(fake, []byte(`#!/bin/sh
case "$*" in *--input-format*stream-json*--restricted*--no-session-persistence*"--tools Read,Grep,Glob,AskUserQuestion --permission-mode manual"*) ;; *) exit 4;; esac
count=0
while read -r request; do
 count=$((count+1))
 case "$request" in
 *restore*) case "$request" in *first*) ;; *) exit 3;; esac;;
 *follow*) case "$request" in *first*) exit 5;; esac;;
 esac
 echo '{"type":"stream_event","event":{"delta":{"thinking":"private"}}}'
 echo '{"type":"stream_event","event":{"delta":{"text":"Hi"}}}'
 printf '{"type":"result","result":"turn %s"}\n' "$count"
done`), 0755); err != nil {
		t.Fatal(err)
	}
	in := exploreRequest{Action: "ask", Branch: "main", Text: "first"}
	body, _ := json.Marshal(in)
	req := httptest.NewRequest("POST", "/", bytes.NewReader(body))
	req.Header.Set("Accept", "application/x-ndjson")
	w := httptest.NewRecorder()
	r.s.handleExplore(w, req)
	lines := bytes.Split(bytes.TrimSpace(w.Body.Bytes()), []byte("\n"))
	if len(lines) != 2 || string(lines[0]) != `{"delta":"Hi"}` || !w.Flushed {
		t.Fatalf("unexpected stream %s", w.Body.String())
	}
	var result struct{ Space workspace }
	if err := json.Unmarshal(lines[1], &result); err != nil {
		t.Fatal(err)
	}
	a := result.Space
	in.Chat, in.Version, in.Text = a.Chats[0].ID, a.Version, "follow"
	b := exploreCall(t, r.s, in, 200)
	if b.Chats[0].Turns[1].Answer != "turn 2" {
		t.Fatal("follow-up lost the session")
	}
	r.s.explore.mu.Lock()
	dir := r.s.explore.snapshot
	r.s.explore.mu.Unlock()
	r.git(r.s.repo.Root, "branch", "another")
	in.Version, in.Action, in.Branch = b.Version, "context", "another"
	c := exploreCall(t, r.s, in, 200)
	if _, err := os.Stat(dir); !os.IsNotExist(err) || dir == "" {
		t.Fatal("snapshot survived context change")
	}
	in.Version, in.Action, in.Text = c.Version, "ask", "restore"
	d := exploreCall(t, r.s, in, 200)
	if q := d.Chats[0].Turns[2]; q.Answer != "turn 1" || q.Branch != "another" {
		t.Fatalf("wrong restored context: %+v", q)
	}
}

func TestExploreSnapshot(t *testing.T) {
	r := newTrunkRepo(t)
	root := r.s.repo.Root
	fake := filepath.Join(os.Getenv("PATH"), "claude")
	if err := os.WriteFile(fake, []byte(`#!/bin/sh
case "$*" in *"--restricted"*"--tools Read,Grep,Glob"*) ;; *) exit 2;; esac
[ ! -e .git ] && [ ! -e private ] || exit 3
read -r line < shared.txt
while read -r request; do
 printf '{"type":"result","result":"%s"}\n' "$line"
done`), 0755); err != nil {
		t.Fatal(err)
	}
	r.git(root, "switch", "-c", "other")
	r.write(filepath.Join(root, "shared.txt"), "dirty\n")
	r.write(filepath.Join(root, "private"), "private")
	in := exploreRequest{Action: "ask", Branch: "main~1", Text: "first?"}
	exploreCall(t, r.s, in, 400)
	in.Branch = "main"
	a := exploreCall(t, r.s, in, 200)
	if a.Chats[0].Turns[0].Answer != "one" || r.git(root, "branch", "--show-current") != "other" {
		t.Fatal(a)
	}
	exploreCall(t, r.s, in, 409)
	r.git(root, "commit", "-am", "change")
	r.git(root, "branch", "-f", "main", "HEAD")
	in.Version, in.Chat = a.Version, a.Chats[0].ID
	b := exploreCall(t, r.s, in, 200)
	if b.Chats[0].Turns[1].Answer != "one" {
		t.Fatal("unpinned")
	}
	in.Version, in.Action = b.Version, "refresh"
	c := exploreCall(t, r.s, in, 200)
	in.Version, in.Action = c.Version, "ask"
	d := exploreCall(t, r.s, in, 200)
	if d.Chats[0].Turns[2].Answer != "dirty" || d.Chats[0].Turns[0].Commit == d.Chats[0].Commit {
		t.Fatal("refresh")
	}
	if tickets := r.s.ticketViews(); len(tickets) > 0 {
		t.Fatal("unexpected tickets")
	}
}

func TestExploreResearch(t *testing.T) {
	r := newTrunkRepo(t)
	a := exploreCall(t, r.s, exploreRequest{Action: "folder", Title: "Queues", Branch: "main"}, 200)
	f := a.Folders[0]
	b := exploreCall(t, r.s, exploreRequest{Action: "thread", Folder: f.ID, Title: "Cost", Branch: "main", Version: a.Version}, 200)
	b.Chats[1].Turns = []question{{Answer: "same"}}
	b.Chats = append(b.Chats, &conversation{ID: "q", Turns: []question{{Answer: "private"}}})
	if err := r.s.saveExplore(&b); err != nil {
		t.Fatal(err)
	}
	if got := b.research(b.Chats[0]); len(got.Related) != 1 || got.Related[0].Answer != "same" {
		t.Fatal(got)
	}
	c := exploreCall(t, r.s, exploreRequest{Action: "promote", Chat: "q", Folder: f.ID, Version: b.Version}, 200)
	if len(c.research(c.Chats[0]).Related) != 2 || len(c.Chats[2].Turns) != 1 {
		t.Fatal("lost history")
	}
}

func TestExploreDocuments(t *testing.T) {
	r := newTrunkRepo(t)
	a := exploreCall(t, r.s, exploreRequest{Action: "folder", Title: "Scaling", Branch: "main"}, 200)
	in := exploreRequest{Action: "document", Chat: a.Chats[0].ID, Folder: a.Folders[0].ID, Title: "Design", Text: "original", Version: a.Version}
	b := exploreCall(t, r.s, in, 200)
	doc := b.Folders[0].Documents[0]
	in.Version, in.Document, in.Text = b.Version, doc.ID, "new"
	c := exploreCall(t, r.s, in, 200)
	if got := c.research(c.Chats[0]).Documents["Design"]; got != "new" {
		t.Fatal(got)
	}
	w := httptest.NewRecorder()
	r.s.handleResearchRevision(w, httptest.NewRequest("GET", "/?id="+doc.History[0].ID, nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("original")) {
		t.Fatal(w.Body.String())
	}
	in.Version, in.Document = c.Version, "../outside"
	exploreCall(t, r.s, in, 400)
}

func TestExploreExperiment(t *testing.T) {
	r := newTrunkRepo(t)
	a := exploreCall(t, r.s, exploreRequest{Action: "folder", Title: "Scaling", Branch: "main"}, 200)
	in := exploreRequest{Action: "experiment", Chat: a.Chats[0].ID, Title: "Try batching", Version: a.Version}
	b := exploreCall(t, r.s, in, 200)
	c := b.Chats[0]
	if err := r.s.verifyExperiment(c); err != nil {
		t.Fatal(err)
	}
	if r.git(c.Experiment, "rev-parse", "HEAD") != a.Chats[0].Commit {
		t.Fatal("incorrect base")
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "claude"), []byte(`#!/bin/sh
case "$*" in *Write,Edit*acceptEdits*) read -r request;echo prototype > result.txt;echo '{"type":"result","result":"done"}' ;; *) exit 2;; esac`), 0755); err != nil {
		t.Fatal(err)
	}
	in.Version, in.Chat, in.Text, in.Action = b.Version, c.ID, "try it", "ask"
	exploreCall(t, r.s, in, 400)
	in.Action = "context"
	in.Branch = "main"
	exploreCall(t, r.s, in, 400)
	in.Action = "prototype"
	d := exploreCall(t, r.s, in, 200)
	if _, err := os.Stat(filepath.Join(c.Experiment, "result.txt")); err != nil {
		t.Fatal(err)
	}
	if r.git(r.s.repo.Root, "status", "--porcelain") != "" || len(r.s.ticketViews()) > 0 {
		t.Fatal("affected main or board")
	}
	in.Version, in.Action = d.Version, "retire"
	exploreCall(t, r.s, in, 400)
	r.git(c.Experiment, "add", "result.txt")
	r.git(c.Experiment, "commit", "-m", "save prototype")
	e := exploreCall(t, r.s, in, 200)
	if !e.Chats[0].Retired || !r.s.repo.HasBranch(c.Branch) {
		t.Fatal("lost experiment branch")
	}
}

func TestExploreHandoff(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	r := newTrunkRepo(t)
	a := exploreCall(t, r.s, exploreRequest{Action: "folder", Title: "Scaling", Branch: "main"}, 200)
	in := exploreRequest{Action: "jira", Chat: a.Chats[0].ID, Folder: a.Folders[0].ID, Version: a.Version, Text: "ABC-123"}
	fake := filepath.Join(os.Getenv("PATH"), "acli")
	if err := os.WriteFile(fake, []byte(`#!/bin/sh
case "$*" in
 "jira auth status") echo "Site: example.atlassian.net";;
 "jira workitem view ABC-123 --json --fields summary") echo '{"key":"ABC-123","fields":{"summary":"Explore scaling"}}';;
 *) exit 2;;
esac`), 0755); err != nil {
		t.Fatal(err)
	}
	a = exploreCall(t, r.s, in, 200)
	if a.Folders[0].Jira.Summary != "Explore scaling" {
		t.Fatal("wrong issue")
	}
	in.Version, in.Action, in.Text = a.Version, "conclude", "No change"
	a = exploreCall(t, r.s, in, 200)
	if len(r.s.board.List()) != 0 {
		t.Fatal("unexpected board work")
	}
	in.Version, in.Action, in.Text, in.Title = a.Version, "document", "original", "Design"
	b := exploreCall(t, r.s, in, 200)
	doc := b.Folders[0].Documents[0]
	body := `{"revision":"` + doc.History[0].ID + `","title":"Deliver"}`
	w := httptest.NewRecorder()
	r.s.handleExploreHandoff(w, httptest.NewRequest("POST", "/", bytes.NewBufferString(body)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	in.Version, in.Document, in.Text = b.Version, doc.ID, "updated"
	exploreCall(t, r.s, in, 200)
	ticket := r.s.board.List()[0]
	if ticket.Stage != "inbox" || ticket.Worktree != "" || ticket.Design.Text != "original" || !bytes.Contains([]byte(r.s.planPromptFor(ticket)), []byte("original")) {
		t.Fatal(ticket)
	}
}

func TestExploreArtifact(t *testing.T) {
	var exports artifactExports
	defer exports.cleanup()
	doc := &researchDocument{Text: "selected", History: []researchRevision{{ID: "old"}, {ID: "latest"}}}
	f := &investigation{Documents: []*researchDocument{doc}, Conclusion: "private"}
	space := workspace{Folders: []*investigation{f}}
	if _, err := exports.stage(space, "old"); err == nil {
		t.Fatal("accepted stale design")
	}
	dir, err := exports.stage(space, "latest")
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	data, err := os.ReadFile(filepath.Join(dir, "design.md"))
	if len(entries) != 1 || err != nil || string(data) != "selected" {
		t.Fatal(entries, err)
	}
	if err := linkArtifact(f, "old", "https://claude.ai.example.org/artifacts/x"); err == nil {
		t.Fatal("bad host")
	}
	if err := linkArtifact(f, "old", "https://claude.ai/artifacts/x"); err != nil || doc.History[1].Artifact != "" {
		t.Fatal("wrong revision")
	}
}

func TestExploreSwitchCheckpoint(t *testing.T) {
	r := newTrunkRepo(t)
	root := r.s.repo.Root
	base := r.git(root, "rev-parse", "HEAD")
	r.git(root, "switch", "-c", "feature")
	r.write(filepath.Join(root, "shared.txt"), "feature\n")
	r.git(root, "commit", "-am", "change")
	tip := r.git(root, "rev-parse", "HEAD")
	space := workspace{Chats: []*conversation{{ID: "legacy", Branch: "main", Commit: base, Turns: []question{{Text: "before", Commit: base}}}}}
	if err := r.s.saveExplore(&space); err != nil {
		t.Fatal(err)
	}
	in := exploreRequest{Version: space.Version, Action: "context", Chat: "legacy", Branch: "main"}
	for _, invalid := range []string{"main~1", "--help", tip, tip[:7]} {
		in.Commit = invalid
		exploreCall(t, r.s, in, 400)
	}
	in.Branch, in.Commit = "feature", base
	chat := exploreCall(t, r.s, in, 200).Chats[0]
	if chat.Branch != "feature" || chat.Commit != base || chat.Turns[0].Branch != "main" || chat.Turns[0].Commit != base || r.git(root, "rev-parse", "HEAD") != tip {
		t.Fatalf("changed historical or working context: %+v", chat)
	}
}
