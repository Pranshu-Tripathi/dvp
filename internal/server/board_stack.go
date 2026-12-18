package server

import (
	"fmt"
	"time"

	"dv/internal/gitx"
	"dv/internal/store"
)

// A stack starts from the published commit, never from a builder's
// unpublished changes. Its base stays pinned until a manual restack.
func (s *Server) stackStart(t store.Ticket) (string, error) {
	p, err := s.board.Get(t.StackOn)
	if err != nil {
		return "", err
	}
	if p.Archived || p.Stage == "merged" || p.GitHub.State == "closed" {
		return "", store.TicketError("select an open base in the Inbox")
	}
	return s.repo.FetchBranchTip(p.Branch)
}

func (s *Server) updateBase(t store.Ticket) (string, error) {
	if t.StackOn != "" {
		return "", store.TicketError("restack the ticket first")
	}
	if branch := ticketBaseBranch(t); branch != "" && branch != s.repo.DefaultBranch() {
		if _, err := s.repo.FetchBranchTip(branch); err != nil {
			return "", err
		}
		return s.baseOf(t), nil
	}
	return s.baseRef(true), nil
}

// Restack one level at a time. Exclude the old parent even when its history
// was rewritten or GitHub squashed its changes on merge.
func (s *Server) restack(t store.Ticket, req prAction) (store.Ticket, error) {
	p, err := s.board.Get(t.StackOn)
	if err != nil {
		return t, err
	}
	parent, err := s.repo.ViewPR(p.PR)
	if err != nil {
		return t, err
	}
	merged := parent.State == "merged"
	if parent.Number != p.PR || parent.Head != p.Branch {
		return t, store.TicketError("parent PR branch changed. Check the stack on GitHub")
	}
	if !merged && parent.State != "open" && parent.State != "draft" {
		return t, store.TicketError("the parent PR is closed without merging")
	}
	target := p.Branch
	if merged {
		target = parent.Base
	}
	if target == "" || target != req.Base || t.Base == "" {
		return t, store.TicketError("stack target changed. Refresh the board and retry")
	}
	pr := &gitx.PR{Head: t.Branch, HeadSHA: s.headOf(t), Base: target}
	if t.PR != 0 {
		pr, err = s.repo.ViewPR(t.PR)
		if err != nil {
			return t, err
		}
		if (pr.State != "open" && pr.State != "draft") || (pr.Base != p.Branch && pr.Base != target) || pr.Head != t.Branch || pr.Number != t.PR {
			return t, store.TicketError("check the PR state and target on GitHub before restacking")
		}
	}
	if pr.HeadSHA == "" || pr.HeadSHA != req.Head {
		return t, store.TicketError("the child changed. Refresh before restacking")
	}
	retarget := t.PR != 0 && pr.Base != target
	pr.Base = target
	pr.BaseSHA, err = s.repo.FetchBranchTip(target)
	if err != nil {
		return t, err
	}
	wt, err := gitx.Open(t.Worktree)
	if err != nil {
		return t, err
	}
	head, err := wt.UpdatePRBranch(pr, true, t.Base)
	if err != nil {
		return t, err
	}
	if head == pr.HeadSHA && !merged && t.Base == pr.BaseSHA {
		return t, nil
	}
	var editErr error
	if retarget {
		editErr = s.repo.RetargetPR(t.PR, target)
	}
	updated, err := s.board.Update(t.ID, func(x *store.Ticket) error {
		x.Base, x.HandedAt, x.ReviewedAt = pr.BaseSHA, head, pr.HeadSHA
		x.Stage, x.Merging, x.Problem = "review", false, ""
		if t.PR != 0 {
			x.Reached = "github"
			x.GitHub = store.PRStatus{State: pr.State, Base: target, HeadSHA: head}
			x.PushedAt, x.CI = time.Now().UTC(), "pending"
		}
		if editErr != nil {
			x.GitHub.Base = p.Branch
			x.Problem = fmt.Sprintf("Branch updated. Retry retargeting PR #%d to %s: %v", t.PR, target, editErr)
		} else if merged {
			x.StackOn = ""
			x.BaseBranch = target
		}
		return nil
	})
	if err == nil && editErr != nil {
		err = store.TicketError(updated.Problem)
	}
	return updated, err
}
