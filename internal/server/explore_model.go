package server

import (
	"errors"
	"slices"
	"strings"

	"dv/internal/agent"
)

// Record the resolved choice on each answer so changing the next question never relabels earlier ones.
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
