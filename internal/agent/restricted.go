package agent

import (
	"context"
	"errors"
	"strings"
	"sync"

	"dv/internal/permit"
)

// RestrictedSession uses Agent's process, transport and lifetime management.
// It never enters the ordinary session registry: no resume, hooks, permission
// escalation, background prompts or access via the normal Agent controls.
// The owner supplies durable history on the first turn and serializes turns.
type RestrictedSession struct {
	p         *proc
	system    string
	editable  bool
	questions *permit.Broker
	events    chan *message
	closed    chan struct{}
	once      sync.Once
}

func NewRestrictedSession(dir, system, model, effort string, editable bool) *RestrictedSession {
	s := &RestrictedSession{questions: permit.New(dir), system: system, editable: editable, events: make(chan *message, 32), closed: make(chan struct{})}
	noop := func() {}
	s.p = &proc{restricted: s, cwd: dir, model: model, effort: effort, changed: noop, sent: noop}
	return s
}

func (s *RestrictedSession) arguments(args []string) []string {
	// dontAsk rejects AskUserQuestion inside the CLI. With manual mode
	// only questions are forwarded, every other permission request is denied.
	tools, mode := "Read,Grep,Glob", "manual"
	if s.editable {
		tools, mode = "Read,Grep,Glob,Write,Edit", "acceptEdits"
	}
	args = append(args, "--restricted", "--safe-mode", "--strict-mcp-config", "--no-session-persistence", "--permission-prompt-tool", "stdio", "--tools", tools+",AskUserQuestion", "--permission-mode", mode, "--system-prompt", s.system)
	if s.p.model != "" {
		args = append(args, "--model", s.p.model)
	}
	if s.p.effort != "" {
		args = append(args, "--effort", s.p.effort)
	}
	return args
}

func (s *RestrictedSession) receive(m *message) {
	switch m.Type {
	case "control_request", "control_cancel_request":
	case "assistant", "user", "stream_event", "result":
		if m.Parent != "" {
			return
		}
	default:
		return
	}
	select {
	case s.events <- m:
	case <-s.closed:
	}
}

// Alive reports whether a follow-up can use the process's existing context.
func (s *RestrictedSession) Alive() bool { return s.p.pid.Load() != 0 }

func (s *RestrictedSession) Close() {
	s.once.Do(func() { close(s.closed); s.p.stop() })
}

func (s *RestrictedSession) Turn(ctx context.Context, prompt string, emit func(RestrictedEvent)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p := s.p
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	changed, unwatch := s.questions.Watch()
	defer unwatch()
	pending := map[string]context.CancelFunc{}
	// The history can exceed a pipe buffer. Cancellation must be able to
	// close stdin even while send is waiting for the CLI to read it.
	stop := context.AfterFunc(ctx, s.Close)
	defer stop()
	if _, err := p.send(newUUID(), prompt, nil); err != nil {
		return "", err
	}
	p.mu.Lock()
	exited := p.exited
	p.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-changed:
			if emit != nil {
				waiting := s.questions.Waiting()
				emit(RestrictedEvent{Questions: &waiting})
			}
		case m := <-s.events:
			switch m.Type {
			case "control_request":
				if emit == nil || m.Parent != "" || !s.ask(ctx, m, pending) {
					go p.respond(m.RequestID, map[string]string{"behavior": "deny", "message": "Restricted session"})
				}
				continue
			case "control_cancel_request":
				if stop := pending[m.RequestID]; stop != nil {
					stop()
					delete(pending, m.RequestID)
				}
				continue
			case "result":
			default:
				if emit != nil {
					s.activity(m, emit)
				}
				continue
			}
			p.mu.Lock()
			p.busy = false
			p.mu.Unlock()
			answer := strings.TrimSpace(m.Result)
			if m.IsError || strings.HasPrefix(m.Subtype, "error") {
				detail := strings.TrimSpace(strings.Join(append(m.Errors, answer), "\n"))
				if detail == "" {
					detail = "Claude Code failed to complete the turn"
				}
				return "", errors.New(detail)
			}
			if answer == "" {
				return "", errors.New("Claude returned no answer")
			}
			return answer, nil
		case <-exited:
			// wait drains stdout before closing exited. A short-lived CLI can
			// deliver the last result just as it exits.
			if len(s.events) > 0 {
				continue
			}
			p.mu.Lock()
			msg := p.err
			p.mu.Unlock()
			if msg == "" {
				msg = "Claude Code stopped before answering"
			}
			return "", errors.New(msg)
		}
	}
}
