package server

import (
	"cmp"
	"encoding/json"
	"net/http"

	"dv/internal/gitx"
	"dv/internal/store"
)

// Once a PR exists its live GitHub base wins over the original choice.
func ticketBaseBranch(t store.Ticket) string {
	if t.PR != 0 && t.GitHub.Base != "" {
		return t.GitHub.Base
	}
	return t.BaseBranch
}

func (s *Server) validateBoardBase(branch string) error {
	if branch == "" {
		return nil
	}
	if branch == "HEAD" || s.repo.Origin() == nil || s.repo.ValidBranch(branch) != nil {
		return store.TicketError("choose a valid remote base branch")
	}
	return nil
}

func (s *Server) handleBoardBases(w http.ResponseWriter, r *http.Request) {
	branches, err := s.repo.OriginBranches()
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"branches": branches, "defaultBranch": s.repo.DefaultBranch()})
}

type publication struct {
	Action     string `json:"action"`
	BaseBranch string `json:"baseBranch"`
	BaseSHA    string `json:"baseSha"`
	Head       string `json:"head"`
}

type publicationPreview struct {
	BaseSHA string `json:"baseSha"`
	Head    string `json:"head"`
	Commits int    `json:"commits"`
	Files   int    `json:"files"`
	Rebase  bool   `json:"rebase"`
}

func (s *Server) previewPublication(t store.Ticket, branch string) (publicationPreview, error) {
	var p publicationPreview
	if !s.drivesBoard() {
		return p, errNotDriver
	}
	if t.Stage != "review" || t.Archived || t.PR != 0 || t.Worktree == "" || t.Slice != 0 || t.Nothing != nil {
		return p, store.TicketError("choose an unpublished ticket in Your review")
	}
	if branch == "" || branch == t.Branch {
		return p, store.TicketError("choose a base different from the source branch")
	}
	if err := s.validateBoardBase(branch); err != nil {
		return p, err
	}
	if t.StackOn != "" {
		parent, err := s.board.Get(t.StackOn)
		if err != nil || parent.Branch != branch || parent.Stage == "merged" || parent.GitHub.State == "closed" {
			return p, store.TicketError("this ticket must target its stack parent. Check the stack before publishing")
		}
	}
	wt, err := gitx.Open(t.Worktree)
	if err != nil {
		return p, err
	}
	p.Head = s.headOf(t)
	p.BaseSHA, err = wt.FetchBranchTip(branch)
	if err != nil {
		return p, err
	}
	if t.StackOn != "" && p.BaseSHA != t.Base {
		return p, store.TicketError("the stack parent changed. Restack before publishing")
	}
	p.Commits, p.Files, err = wt.PublicationStats(t.Branch, p.Head, p.BaseSHA)
	if err != nil {
		return p, err
	}
	if p.Commits == 0 {
		return p, store.TicketError("there are no commits to publish against that base")
	}
	// If the new target lacks commits from the old base, simply changing
	// --base would publish unrelated work. Offer a separate local rebase.
	if t.StackOn == "" && branch != cmp.Or(t.BaseBranch, s.repo.DefaultBranch()) {
		if t.Base == "" {
			return p, store.TicketError("the original base commit is unknown. Check the branch before changing its target")
		}
		p.Rebase = wt.Count(p.BaseSHA, t.Base) > 0
	}
	return p, nil
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	var req publication
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Action != "preview" {
		s.boardMu.Lock()
		defer s.boardMu.Unlock()
	}
	t, err := s.board.Get(r.PathValue("id"))
	if err != nil {
		writeErr(w, ticketStatus(err), err)
		return
	}
	preview, err := s.previewPublication(t, req.BaseBranch)
	if err != nil {
		writeErr(w, ticketStatus(err), err)
		return
	}
	if req.Action == "preview" {
		writeJSON(w, http.StatusOK, preview)
		return
	}
	if req.Head != preview.Head || req.BaseSHA != preview.BaseSHA {
		writeErr(w, http.StatusConflict, store.TicketError("the source or base changed. Refresh the preview and confirm again"))
		return
	}
	t, err = s.confirmPublication(t, req, preview.Rebase)
	if err != nil {
		writeErr(w, ticketStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// Caller holds boardMu. Only a confirmed target is saved. Rewriting history
// is a separate action and never publishes or approves the result.
func (s *Server) confirmPublication(t store.Ticket, req publication, rebase bool) (store.Ticket, error) {
	if (req.Action == "rebase") != rebase || (!rebase && req.Action != "approve" && req.Action != "publish") {
		return t, store.TicketError("refresh the base preview before proceeding")
	}
	if t.StackOn != "" && req.Action != "publish" {
		return t, store.TicketError("merge the stack parent first")
	}
	if rebase {
		wt, err := gitx.Open(t.Worktree)
		if err != nil {
			return t, err
		}
		head, err := wt.UpdatePRBranch(&gitx.PR{Head: t.Branch, HeadSHA: req.Head, Base: req.BaseBranch, BaseSHA: req.BaseSHA}, true, t.Base)
		if err != nil {
			return t, err
		}
		return s.board.Update(t.ID, func(x *store.Ticket) error {
			x.BaseBranch, x.Base, x.HandedAt = req.BaseBranch, req.BaseSHA, head
			x.ReviewedAt, x.Problem, x.Merging = "", "", false
			return nil
		})
	}
	if t.StackOn == "" && t.BaseBranch != req.BaseBranch {
		if _, err := s.board.Update(t.ID, func(x *store.Ticket) error { x.BaseBranch = req.BaseBranch; return nil }); err != nil {
			return t, err
		}
	}
	stage := "github"
	if req.Action == "approve" {
		stage = "merged"
	}
	return s.moveTicketLocked(t.ID, stage, "")
}
