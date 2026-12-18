package gitx

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type PRCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	URL    string `json:"url"`
	Failed bool   `json:"failed"`
}
type PRFeedback struct {
	Path   string `json:"path"`
	Body   string `json:"body"`
	URL    string `json:"url"`
	Author string `json:"author"`
}
type PRDetails struct {
	Checks        []PRCheck    `json:"checks"`
	Feedback      []PRFeedback `json:"feedback"`
	FeedbackError string       `json:"feedbackError,omitempty"`
	Head          string       `json:"head"`
}

// Read full check results and unresolved threads only on demand. A review
// summary can request changes even without any inline threads.
func (r *Repo) PRDetails(n int) (PRDetails, error) {
	var details PRDetails
	number := strconv.Itoa(n)
	out, err := runGH(r.Root, 30*time.Second, "pr", "view", number, "--json", "headRefOid,statusCheckRollup,latestReviews")
	if err != nil {
		return details, err
	}
	var raw struct {
		HeadRefOid        string
		StatusCheckRollup []struct{ Name, Context, Conclusion, State, Status, DetailsURL, TargetURL string }
		LatestReviews     []struct {
			State, Body, URL string
			Author           struct{ Login string }
		}
	}
	if err = json.Unmarshal(out, &raw); err != nil {
		return details, err
	}
	details.Head = raw.HeadRefOid
	for _, c := range raw.StatusCheckRollup {
		status := cmp.Or(c.Conclusion, c.State, c.Status)
		details.Checks = append(details.Checks, PRCheck{cmp.Or(c.Name, c.Context), status, cmp.Or(c.DetailsURL, c.TargetURL), failedCheck[status]})
	}
	for _, v := range raw.LatestReviews {
		if v.State == "CHANGES_REQUESTED" && strings.TrimSpace(v.Body) != "" {
			details.Feedback = append(details.Feedback, PRFeedback{"", v.Body, v.URL, v.Author.Login})
		}
	}
	const query = `query($owner:String!,$name:String!,$number:Int!,$endCursor:String){
  repository(owner:$owner,name:$name){pullRequest(number:$number){
   reviewThreads(first:100,after:$endCursor){
    pageInfo{hasNextPage endCursor}
    nodes{isResolved path comments(first:1){nodes{url body author{login}}}}
   }
  }}
 }`
	out, err = runGH(r.Root, 45*time.Second, "api", "graphql", "--paginate", "-F", "owner={owner}", "-F", "name={repo}", "-F", "number="+number, "-f", "query="+query)
	if err == nil {
		err = details.readThreads(out)
	}
	if err != nil {
		details.FeedbackError = err.Error()
	}
	return details, nil
}

func (d *PRDetails) readThreads(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var page struct {
			Data struct {
				Repository struct {
					PullRequest struct {
						ReviewThreads struct {
							Nodes []struct {
								IsResolved bool
								Path       string
								Comments   struct {
									Nodes []struct {
										URL, Body string
										Author    struct{ Login string }
									}
								}
							}
						}
					}
				}
			}
		}
		if err := dec.Decode(&page); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		for _, th := range page.Data.Repository.PullRequest.ReviewThreads.Nodes {
			if th.IsResolved || len(th.Comments.Nodes) == 0 {
				continue
			}
			c := th.Comments.Nodes[0]
			d.Feedback = append(d.Feedback, PRFeedback{th.Path, c.Body, c.URL, c.Author.Login})
		}
	}
}

func (r *Repo) cleanTicketBranch(branch, head string) error {
	if why := r.CreateBlocker(); why != "" {
		return errors.New(why)
	}
	if r.Head().Branch != branch || branch == "" {
		return errors.New("the ticket worktree is on another branch")
	}
	oid, err := r.run("rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(oid) != head {
		return errors.New("local and published commits differ. Check the branch before updating")
	}
	status, err := r.run("status", "--porcelain")
	if err != nil {
		return err
	}
	if status != "" {
		return errors.New("commit or stash the ticket worktree changes before updating")
	}
	return nil
}

// UpdatePRBranch builds the candidate in an isolated, detached worktree.
// Conflicts or a rejected push leave the ticket checkout as it was.
func (r *Repo) UpdatePRBranch(pr *PR, rebase bool, oldBase string) (string, error) {
	if err := r.cleanTicketBranch(pr.Head, pr.HeadSHA); err != nil {
		return "", err
	}

	if pr.Base == pr.Head || pr.BaseSHA == "" {
		return "", errors.New("missing or invalid PR base")
	}
	tip, err := r.FetchBranchTip(pr.Base)
	if err != nil {
		return "", err
	}
	if tip != pr.BaseSHA {
		return "", errors.New("base moved during fetch. Refresh and retry")
	}
	tmp, err := os.MkdirTemp("", "dv-pr-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	path := filepath.Join(tmp, "candidate")
	if _, err = gitIn(r.Root, time.Minute, "worktree", "add", "--detach", path, pr.HeadSHA); err != nil {
		return "", err
	}
	defer gitIn(r.Root, time.Minute, "worktree", "remove", "--force", "--", path)
	args := []string{"merge", "--no-edit", pr.BaseSHA}
	if rebase {
		args = []string{"-c", "rebase.updateRefs=false", "rebase", "--rebase-merges", "--no-autostash"}
		if oldBase != "" {
			if _, err = r.run("merge-base", "--is-ancestor", oldBase, pr.HeadSHA); err != nil {
				return "", errors.New("old stack base is no longer an ancestor")
			}
			args = append(args, "--onto", pr.BaseSHA, oldBase)
		} else {
			args = append(args, pr.BaseSHA)
		}
	}
	if _, err = gitIn(path, 2*time.Minute, args...); err != nil {
		return "", fmt.Errorf("branch update stopped before push. Ticket unchanged: %w", err)
	}
	oid, err := gitIn(path, time.Minute, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	oid = strings.TrimSpace(oid)
	if oid == pr.HeadSHA {
		return oid, nil
	}
	if err = r.cleanTicketBranch(pr.Head, pr.HeadSHA); err != nil {
		return "", err
	}
	if pr.Number != 0 {
		ref := "refs/heads/" + pr.Head
		if _, err = gitRemoteIn(r.Root, 2*time.Minute, "push", "--force-with-lease="+ref+":"+pr.HeadSHA, "origin", oid+":"+ref); err != nil {
			return "", err
		}
	}
	if err = r.cleanTicketBranch(pr.Head, pr.HeadSHA); err == nil {
		_, err = gitIn(r.Root, time.Minute, "reset", "--keep", oid)
	}
	if err != nil {
		if pr.Number == 0 {
			return "", err
		}
		return oid, fmt.Errorf("pushed %s, but the local worktree needs syncing: %w", oid, err)
	}
	return oid, nil
}

// FetchBranchTip fetches the exact target, including branches outside the
// remote's default fetch refspec.
func (r *Repo) FetchBranchTip(branch string) (string, error) {
	if err := r.ValidBranch(branch); err != nil {
		return "", err
	}
	ref := "refs/remotes/origin/" + branch
	if _, err := gitRemoteIn(r.Root, time.Minute, "fetch", "--no-tags", "origin", "+refs/heads/"+branch+":"+ref); err != nil {
		return "", err
	}
	oid, err := r.run("rev-parse", ref)
	return strings.TrimSpace(oid), err
}

func (r *Repo) RetargetPR(n int, base string) error {
	_, err := runGH(r.Root, 30*time.Second, "pr", "edit", strconv.Itoa(n), "--base", base)
	return err
}
