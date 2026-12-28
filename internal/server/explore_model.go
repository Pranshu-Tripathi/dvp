package server

import (
	"errors"
	"os/exec"
	"slices"
	"strings"

	"dv/internal/agent"
	"dv/internal/gateway"
)

// Each Explore turn starts a fresh CLI process. Record the choice on that
// answer so changing the next question never relabels earlier ones.
type exploreChoice struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

func (pick exploreChoice) resolve(models []agent.Model) (exploreChoice, error) {
	if len(models) == 0 && pick == (exploreChoice{}) {
		return pick, nil
	}
	for _, m := range models {
		if m.ID != pick.Model {
			continue
		}
		if pick.Effort != "" && !slices.Contains(m.Efforts, pick.Effort) {
			return pick, errors.New("choose an effort supported by this model")
		}
		// Restricted sessions ignore normal settings. Pass the resolved default
		// explicitly when available, just as for a named model.
		if pick.Model == "" {
			pick.Model = m.Model
		}
		if agent.IsAgyModel(pick.Model) || strings.HasPrefix(pick.Model, "-") {
			break
		}
		return pick, nil
	}
	return pick, errors.New("choose an available Claude Code or gateway model")
}

func (pick exploreChoice) configure(cmd *exec.Cmd) {
	if pick.Model != "" {
		cmd.Args = append(cmd.Args, "--model", pick.Model)
	}
	if pick.Effort != "" {
		cmd.Args = append(cmd.Args, "--effort", pick.Effort)
	}
	cmd.Env = append(cmd.Env, gateway.Env(pick.Model)...)
}
