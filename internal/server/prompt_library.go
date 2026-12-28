package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"dv/internal/store"
)

var promptGroups = []string{"prompts", "skills"}

type promptChange struct {
	Mode   string `json:"mode,omitempty"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

func promptExcerpt(file store.PromptFile) string {
	data := file.Data
	if len(data) == 0 {
		return ""
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "Binary file"
	}
	const limit = 4096
	if len(data) <= limit {
		return string(data)
	}
	return strings.ToValidUTF8(string(data[:limit]), "") + "\n…"
}

type groupPreview struct {
	Changes []promptChange `json:"changes"`
	Count   int            `json:"count"`
	Current bool           `json:"current"`
}

type promptPreview struct {
	ID     string                  `json:"id"`
	Source store.PromptSource      `json:"source"`
	Commit string                  `json:"commit"`
	Groups map[string]groupPreview `json:"groups"`
	base   string
	files  map[string]store.PromptFile
}

func previewPrompts(old store.PromptLibrary, source store.PromptSource, commit string, files map[string]store.PromptFile) *promptPreview {
	p := &promptPreview{ID: rand.Text(), Source: source, Commit: commit, Groups: map[string]groupPreview{}, base: old.Version, files: files}
	for _, name := range promptGroups {
		prior := old.Groups[name]
		result := groupPreview{Current: prior.Source == source && prior.Commit == commit}
		for path, data := range files {
			if promptGroup(path) != name {
				continue
			}
			result.Count++
			before, exists := prior.Files[path]
			if exists && bytes.Equal(data.Data, before.Data) && data.Executable == before.Executable {
				continue
			}
			change := promptChange{Path: path, Status: "Added", After: promptExcerpt(data)}
			if exists {
				change.Status = "Modified"
				change.Before = promptExcerpt(before)
				if before.Executable != data.Executable {
					if data.Executable {
						change.Mode = "Executable permission added"
					} else {
						change.Mode = "Executable permission removed"
					}
				}
			}
			result.Changes = append(result.Changes, change)
		}
		for path, before := range prior.Files {
			if _, exists := files[path]; !exists {
				result.Changes = append(result.Changes, promptChange{Path: path, Status: "Removed", Before: promptExcerpt(before)})
			}
		}
		slices.SortFunc(result.Changes, func(a, b promptChange) int { return strings.Compare(a.Path, b.Path) })
		p.Groups[name] = result
	}
	return p
}

type projectPrompts struct {
	sync.Mutex
	pending *promptPreview
}

func librarySummary(library store.PromptLibrary) any {
	type summary struct {
		Source store.PromptSource `json:"source"`
		Commit string             `json:"commit"`
		Files  []string           `json:"files"`
	}
	groups := map[string]summary{}
	for name, g := range library.Groups {
		files := make([]string, 0, len(g.Files))
		for path := range g.Files {
			files = append(files, path)
		}
		slices.Sort(files)
		groups[name] = summary{Source: g.Source, Commit: g.Commit, Files: files}
	}
	base := map[string]string{}
	for path, file := range library.Groups["prompts"].Files {
		if promptGroup(path) == "prompts" {
			base[path] = string(file.Data)
		}
	}
	return map[string]any{"source": library.Source, "groups": groups, "version": library.Version, "base": base, "edits": library.Edits}
}

func (s *Server) handlePromptLibrary(w http.ResponseWriter, r *http.Request) {
	library, err := s.board.PromptLibrary()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, librarySummary(library))
}

func (s *Server) handlePreviewPrompts(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, 409, errNotDriver)
		return
	}
	var source store.PromptSource
	if err := json.NewDecoder(r.Body).Decode(&source); err != nil {
		writeErr(w, 400, err)
		return
	}
	source, err := cleanPromptSource(source)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	commit, files, err := fetchPromptFiles(ctx, source)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.prompts.Lock()
	library, err := s.board.PromptLibrary()
	if err != nil {
		s.prompts.Unlock()
		writeErr(w, 500, err)
		return
	}
	p := previewPrompts(library, source, commit, files)
	s.prompts.pending = p
	s.prompts.Unlock()
	writeJSON(w, 200, p)
}

func (s *Server) handleApplyPrompts(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, 409, errNotDriver)
		return
	}
	var req struct {
		ID     string
		Groups []string
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	if len(req.Groups) == 0 {
		writeErr(w, 400, errors.New("select prompts or skills to apply"))
		return
	}
	s.prompts.Lock()
	defer s.prompts.Unlock()
	library, err := s.board.PromptLibrary()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	p := s.prompts.pending
	if p == nil || req.ID != p.ID || library.Version != p.base {
		writeErr(w, 409, errors.New("the preview is out of date. Preview the source again"))
		return
	}
	if library.Groups == nil {
		library.Groups = map[string]store.PromptGroup{}
	}
	for _, name := range req.Groups {
		if !slices.Contains(promptGroups, name) {
			writeErr(w, 400, errors.New("unknown prompt library selection"))
			return
		}
		files := map[string]store.PromptFile{}
		for path, data := range p.files {
			if promptGroup(path) == name {
				files[path] = data
			}
		}
		library.Groups[name] = store.PromptGroup{Source: p.Source, Commit: p.Commit, Files: files}
	}
	library.Version, library.Source = p.ID, p.Source
	if err := s.board.SavePromptLibrary(library); err != nil {
		writeErr(w, 500, err)
		return
	}
	s.prompts.pending = nil
	writeJSON(w, 200, librarySummary(library))
}

// Local overrides stay separate from imports, including when the source changes.
func (s *Server) handleEditPrompt(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, 409, errNotDriver)
		return
	}
	var in struct {
		Version, Name, Text string
		Reset               bool
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&in); err != nil || promptGroup(in.Name) != "prompts" || len(in.Text) > 128<<10 || strings.ContainsRune(in.Text, 0) {
		writeErr(w, 400, errors.New("choose a project prompt and enter up to 128 KiB of text"))
		return
	}
	s.prompts.Lock()
	defer s.prompts.Unlock()
	lib, err := s.board.PromptLibrary()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if in.Version != lib.Version {
		writeErr(w, 409, errors.New("project prompts changed. Copy your draft and reopen the editor"))
		return
	}
	if lib.Edits == nil {
		lib.Edits = make(map[string][]store.PromptEdit)
	}
	if in.Reset {
		in.Text = ""
	}
	lib.Edits[in.Name] = append(lib.Edits[in.Name], store.PromptEdit{Text: in.Text, Reset: in.Reset, At: time.Now().UnixMilli()})
	lib.Version = rand.Text()
	if err = s.board.SavePromptLibrary(lib); err != nil {
		writeErr(w, 500, err)
		return
	}
	s.prompts.pending = nil
	writeJSON(w, 200, librarySummary(lib))
}
