package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"dv/internal/agent"
	"dv/internal/permit"
	"dv/internal/secret"
)

type question struct {
	Branch string `json:"branch"`
	exploreChoice
	Text   string `json:"text"`
	Answer string `json:"answer"`
	Commit string `json:"commit"`
}
type investigation struct {
	Jira       *researchIssue      `json:"jira,omitempty"`
	Conclusion string              `json:"conclusion,omitempty"`
	Documents  []*researchDocument `json:"documents,omitempty"`
	ID         string              `json:"id"`
	Title      string              `json:"title"`
}
type conversation struct {
	Experiment string     `json:"experiment,omitempty"`
	Retired    bool       `json:"retired,omitempty"`
	Folder     string     `json:"folder,omitempty"`
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Branch     string     `json:"branch"`
	Commit     string     `json:"commit"`
	Turns      []question `json:"turns"`
}
type workspace struct {
	Folders []*investigation `json:"folders"`
	Version string           `json:"version"`
	Chats   []*conversation  `json:"chats"`
}
type exploreRequest struct {
	exploreChoice
	Version, Action, Chat, Branch, Commit, Text, Title, Folder, Document string
}

func (s *Server) exploreDir() string { return filepath.Join(s.repo.CommonDir, "dv", "explore") }

func (s *Server) workspace() (workspace, error) {
	var space workspace
	data, err := os.ReadFile(filepath.Join(s.exploreDir(), "index.json"))
	if errors.Is(err, os.ErrNotExist) {
		return space, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &space)
	}
	// Older conversations could only change commit, never branch.
	for _, chat := range space.Chats {
		for i := range chat.Turns {
			if chat.Turns[i].Branch == "" {
				chat.Turns[i].Branch = chat.Branch
			}
		}
	}
	return space, err
}

var checkpointID = regexp.MustCompile("^[a-f0-9]{40}([a-f0-9]{24})?$")

func (s *Server) checkpoint(ctx context.Context, tip, commit string) (string, error) {
	if tip == "" {
		return "", errors.New("choose a local branch")
	}
	if commit == "" || commit == tip {
		return tip, nil
	}
	if !checkpointID.MatchString(commit) || len(commit) != len(tip) ||
		exec.CommandContext(ctx, "git", "-C", s.repo.Root, "merge-base", "--is-ancestor", commit, tip).Run() != nil {
		return "", errors.New("checkpoint is not on this local branch")
	}
	return commit, nil
}

// A hub can open the same project through several linked worktrees.
var exploreWrite sync.Mutex
var explorePending sync.Map
var staleExplore = errors.New("Explore changed elsewhere. Reload before saving")

func (s *Server) saveExplore(space *workspace) error {
	exploreWrite.Lock()
	defer exploreWrite.Unlock()
	current, err := s.workspace()
	if err != nil {
		return err
	}
	if current.Version != space.Version {
		return staleExplore
	}
	space.Version = rand.Text()
	data, err := json.Marshal(space)
	if err != nil {
		return err
	}
	return secret.WritePrivate(filepath.Join(s.exploreDir(), "index.json"), data, true)
}

// A clarification answers the pending turn. It cannot enter the project
// write queue because the turn itself holds that reservation.
func (s *Server) handleExploreAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string
		Answer permit.Answer
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	s.explore.mu.Lock()
	live := s.explore.live
	s.explore.mu.Unlock()
	if live == nil || !live.Answer(in.ID, in.Answer) {
		writeErr(w, 409, errors.New("question is no longer pending"))
		return
	}
	writeJSON(w, 200, true)
}

func (s *Server) handleExplore(w http.ResponseWriter, r *http.Request) {
	if !s.repo.IsGit() {
		writeErr(w, 400, errors.New("Explore requires a Git project"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	if r.Method == http.MethodPost {
		// Reserve the project before any action with side effects. In particular,
		// two tabs must not retire or edit a checkout at the same time.
		dir := s.exploreDir()
		if _, busy := explorePending.LoadOrStore(dir, true); busy {
			writeErr(w, 409, errors.New("another Explore action is running in this project"))
			return
		}
		defer explorePending.Delete(dir)
	}
	space, err := s.workspace()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	out, err := exec.CommandContext(ctx, "git", "-C", s.repo.Root, "for-each-ref", "--sort=-committerdate", "--format=%(refname:strip=2) %(objectname)", "refs/heads/").Output()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	tips := map[string]string{}
	for line := range strings.Lines(string(out)) {
		branch, id, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok {
			tips[branch] = id
		}
	}
	var selected string
	var stream *json.Encoder
	if r.Method == http.MethodPost {
		var in exploreRequest
		if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeErr(w, 400, err)
			return
		}
		if in.Version != space.Version {
			writeErr(w, 409, staleExplore)
			return
		}
		var emit func(agent.RestrictedEvent)
		if (in.Action == "ask" || in.Action == "prototype") && r.Header.Get("Accept") == "application/x-ndjson" {
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.Header().Set("Cache-Control", "no-store")
			stream = json.NewEncoder(w)
			emit = func(event agent.RestrictedEvent) {
				if stream.Encode(event) != nil {
					cancel()
					return
				}
				http.NewResponseController(w).Flush()
			}
		}
		selected, err = s.exploreAction(ctx, &space, in, tips, emit)
		status := 400
		if err == nil {
			status = 409
			err = s.saveExplore(&space)
			if err != nil {
				s.explore.forget(selected)
			}
		}
		if err != nil {
			if stream != nil {
				stream.Encode(map[string]string{"error": err.Error()})
			} else {
				writeErr(w, status, err)
			}
			return
		}
	}
	result := map[string]any{"space": space, "tips": tips, "trunk": s.repo.DefaultBranch(), "selected": selected}
	if stream != nil {
		stream.Encode(result)
		return
	}
	writeJSON(w, 200, result)
}

func (s *Server) exploreAction(ctx context.Context, space *workspace, in exploreRequest, tips map[string]string, emit func(agent.RestrictedEvent)) (string, error) {
	var chat *conversation
	for _, c := range space.Chats {
		if c.ID == in.Chat {
			chat = c
			break
		}
	}
	if in.Chat != "" && chat == nil {
		return "", errors.New("unknown conversation")
	}
	var folder *investigation
	for _, f := range space.Folders {
		if f.ID == in.Folder {
			folder = f
			break
		}
	}
	if in.Folder != "" && folder == nil {
		return "", errors.New("unknown investigation")
	}
	title := strings.TrimSpace(in.Title)
	switch in.Action {
	case "folder", "thread", "rename":
		if title == "" || len(title) > 240 {
			return "", errors.New("choose a short name")
		}
		if in.Action == "rename" {
			if folder == nil {
				return "", errors.New("select an investigation")
			}
			folder.Title = title
			return in.Chat, nil
		}
		if in.Action == "folder" {
			folder = &investigation{ID: rand.Text(), Title: title}
			space.Folders = append([]*investigation{folder}, space.Folders...)
		}
		if folder == nil || tips[in.Branch] == "" {
			return "", errors.New("choose an investigation and a local branch")
		}
		chat = &conversation{ID: rand.Text(), Title: title, Folder: folder.ID, Branch: in.Branch, Commit: tips[in.Branch]}
		space.Chats = append([]*conversation{chat}, space.Chats...)
	case "promote":
		if chat == nil || chat.Folder != "" {
			return "", errors.New("choose a Quick Ask conversation")
		}
		if folder == nil {
			if title == "" || len(title) > 240 {
				return "", errors.New("choose a short name")
			}
			folder = &investigation{ID: rand.Text(), Title: title}
			space.Folders = append([]*investigation{folder}, space.Folders...)
		}
		chat.Folder = folder.ID

	case "jira", "conclude":
		if folder == nil || chat == nil || folder.ID != chat.Folder {
			return "", errors.New("select an investigation")
		}
		if in.Action == "jira" {
			issue, err := s.researchIssue(ctx, strings.TrimSpace(in.Text))
			if err != nil {
				return "", err
			}
			folder.Jira = issue
		} else {
			if len(in.Text) > 8192 {
				return "", errors.New("limit the conclusion to 8 KiB")
			}
			folder.Conclusion = strings.TrimSpace(in.Text)
		}
	case "artifact":
		if folder == nil || chat == nil || chat.Folder != folder.ID {
			return "", errors.New("select an investigation")
		}
		return chat.ID, linkArtifact(folder, in.Document, in.Text)
	case "document":
		if folder == nil || chat == nil || folder.ID != chat.Folder {
			return "", errors.New("select an investigation thread")
		}
		return chat.ID, s.saveDocument(folder, in, chat.Commit)
	case "experiment":
		if chat == nil || chat.Folder == "" || chat.Experiment != "" || title == "" || len(title) > 120 {
			return "", errors.New("name the experiment from an investigation thread")
		}
		exp, err := s.createExperiment(chat, title)
		if err != nil {
			return "", err
		}
		space.Chats = append([]*conversation{exp}, space.Chats...)
		return exp.ID, nil
	case "retire":
		s.explore.forget(in.Chat)
		if err := s.retireExperiment(ctx, chat); err != nil {
			return "", err
		}
	case "context":
		if chat == nil || chat.Experiment != "" {
			return "", errors.New("select a read-only conversation")
		}
		commit, err := s.checkpoint(ctx, tips[in.Branch], in.Commit)
		if err != nil {
			return "", err
		}
		s.explore.forget(chat.ID)
		chat.Branch, chat.Commit = in.Branch, commit
	case "refresh":
		if chat == nil || chat.Experiment != "" || tips[chat.Branch] == "" {
			return "", errors.New("branch no longer available")
		}
		s.explore.forget(chat.ID)
		chat.Commit = tips[chat.Branch]
	case "ask", "prototype":
		experiment := chat != nil && chat.Experiment != ""
		if experiment != (in.Action == "prototype") {
			return "", errors.New("use the experiment editor only inside an experiment")
		}
		in.Text = strings.TrimSpace(in.Text)
		if in.Text == "" || len(in.Text) > 32768 {
			return "", errors.New("enter a question up to 32 KiB")
		}
		if chat == nil {
			commit, err := s.checkpoint(ctx, tips[in.Branch], in.Commit)
			if err != nil {
				return "", err
			}
			title := []rune(strings.Join(strings.Fields(in.Text), " "))
			chat = &conversation{ID: rand.Text(), Branch: in.Branch, Commit: commit, Title: string(title[:min(72, len(title))])}
			space.Chats = append([]*conversation{chat}, space.Chats...)
		}
		pick, err := in.exploreChoice.resolve(s.modelsFor(""))
		if err != nil {
			return "", err
		}
		answer, err := s.askExplore(ctx, chat, pick, in.Text, space.research(chat), emit)
		if err != nil {
			return "", err
		}
		chat.Turns = append(chat.Turns, question{Branch: chat.Branch, exploreChoice: pick, Text: in.Text, Answer: answer, Commit: chat.Commit})
	default:
		return "", errors.New("unknown Explore action")
	}
	return chat.ID, nil
}
