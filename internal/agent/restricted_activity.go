package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"dv/internal/permit"
)

// RestrictedEvent is the live subset of Agent's transcript safe for Explore.
// Never forward reasoning, file bodies, edit payloads or raw tool output.
type RestrictedEvent struct {
	Delta     string             `json:"delta,omitempty"`
	Block     *Block             `json:"block,omitempty"`
	Call      *Item              `json:"call,omitempty"`
	Questions *[]*permit.Request `json:"questions,omitempty"`
}

func (s *RestrictedSession) activity(m *message, emit func(RestrictedEvent)) {
	switch m.Type {
	case "stream_event":
		ev := m.Event
		if ev.Delta.Text != "" {
			emit(RestrictedEvent{Delta: ev.Delta.Text})
			return
		}
		if ev.Type != "content_block_start" {
			return
		}
		switch ev.Block.Type {
		case "thinking", "text":
			emit(RestrictedEvent{Block: &Block{Kind: ev.Block.Type}})
		case "tool_use":
			if s.toolAllowed(ev.Block.Name) {
				emit(RestrictedEvent{Block: &Block{Kind: "tool", Tool: ev.Block.Name}})
			}
		}
	case "assistant", "user":
		var blocks []block
		if json.Unmarshal(m.Message.Content, &blocks) != nil {
			return
		}
		for _, b := range blocks {
			switch {
			case m.Type == "assistant" && b.Type == "tool_use" && b.ID != "" && s.toolAllowed(b.Name):
				emit(RestrictedEvent{Call: &Item{Kind: "tool", Key: b.ID, ToolID: b.ID, Tool: b.Name, Input: s.summary(b)}})
			case m.Type == "user" && b.Type == "tool_result" && b.ToolUseID != "":
				emit(RestrictedEvent{Call: &Item{Kind: "tool", Key: b.ToolUseID, ToolID: b.ToolUseID, Result: &Result{IsError: b.IsError}}})
			}
		}
	}
}

func (s *RestrictedSession) toolAllowed(name string) bool {
	switch name {
	case "Read", "Grep", "Glob", "AskUserQuestion":
		return true
	case "Edit", "Write":
		return s.editable
	}
	return false
}

func (s *RestrictedSession) summary(b block) json.RawMessage {
	var input struct {
		File    string `json:"file_path,omitempty"`
		Path    string `json:"path,omitempty"`
		Pattern string `json:"pattern,omitempty"`
		Glob    string `json:"glob,omitempty"`
		Offset  int    `json:"offset,omitempty"`
	}
	if json.Unmarshal(b.Input, &input) != nil {
		return nil
	}
	relative := func(path string) string {
		if path == "" {
			return ""
		}
		if filepath.IsAbs(path) {
			rel, err := filepath.Rel(s.p.cwd, path)
			if err != nil {
				return filepath.Base(path)
			}
			path = rel
		}
		if !filepath.IsLocal(path) {
			return filepath.Base(path)
		}
		return filepath.ToSlash(path)
	}
	input.File = relative(input.File)
	input.Path = relative(input.Path)
	out, _ := json.Marshal(input)
	return out
}

// Only a clarification can wait for user input. This broker is private to
// the restricted process, and never accepts changes to permissions or mode.
func (s *RestrictedSession) ask(ctx context.Context, m *message, pending map[string]context.CancelFunc) bool {
	var req struct {
		Subtype string `json:"subtype"`
		Tool    string `json:"tool_name"`
		Input   struct {
			Questions []struct {
				Header   string `json:"header"`
				Question string `json:"question"`
				Multi    bool   `json:"multiSelect"`
				Options  []struct {
					Label       string `json:"label"`
					Description string `json:"description"`
					Preview     string `json:"preview,omitempty"`
				} `json:"options"`
			} `json:"questions"`
		} `json:"input"`
	}
	if m.RequestID == "" || pending[m.RequestID] != nil || json.Unmarshal(m.Request, &req) != nil || req.Subtype != "can_use_tool" || req.Tool != "AskUserQuestion" || len(req.Input.Questions) == 0 {
		return false
	}
	for _, q := range req.Input.Questions {
		if strings.TrimSpace(q.Question) == "" || len(q.Options) == 0 {
			return false
		}
	}
	input, _ := json.Marshal(req.Input)
	r := &permit.Request{Tool: req.Tool, Input: input}
	ctx, cancel := context.WithCancel(ctx)
	pending[m.RequestID] = cancel
	go func() {
		defer cancel()
		if a := s.questions.Put(ctx, r); a != nil && ctx.Err() == nil {
			s.p.respond(m.RequestID, s.questions.Decision(r, a))
		}
	}()
	return true
}

func (s *RestrictedSession) Answer(id string, a permit.Answer) bool {
	if a.Allow && len(a.Answers) == 0 {
		return false
	}
	return s.questions.Answer(id, permit.Answer{Allow: a.Allow, Answers: a.Answers, Annotations: a.Annotations})
}
