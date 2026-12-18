package server

import (
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dv/internal/secret"
)

type researchDocument struct {
	ID      string             `json:"id"`
	Title   string             `json:"title"`
	Text    string             `json:"text"`
	History []researchRevision `json:"history"`
}
type researchRevision struct {
	Artifact string `json:"artifact,omitempty"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Commit   string `json:"commit"`
	At       int64  `json:"at"`
}

func (s *Server) documentPath(folder, rev string) string {
	return filepath.Join(s.exploreDir(), folder, rev+".md")
}

func (s *Server) saveDocument(f *investigation, in exploreRequest, commit string) error {
	title := strings.TrimSpace(in.Title)
	if title == "" || len(title) > 240 || strings.TrimSpace(in.Text) == "" || len(in.Text) > 128<<10 {
		return errors.New("enter a short title and up to 128 KiB of Markdown")
	}
	var doc *researchDocument
	for _, d := range f.Documents {
		if d.ID == in.Document {
			doc = d
		} else if strings.EqualFold(d.Title, title) {
			return errors.New("document title already in use")
		}
	}
	if doc == nil {
		if in.Document != "" {
			return errors.New("unknown document")
		}
		doc = &researchDocument{ID: rand.Text()}
		f.Documents = append([]*researchDocument{doc}, f.Documents...)
	}
	rev := researchRevision{ID: rand.Text(), Title: title, Commit: commit, At: time.Now().UnixMilli()}
	if err := secret.WritePrivate(s.documentPath(f.ID, rev.ID), []byte(in.Text), false); err != nil {
		return err
	}
	doc.History = append(doc.History, rev)
	doc.Text, doc.Title = in.Text, title
	return nil
}

func (s *Server) handleResearchRevision(w http.ResponseWriter, r *http.Request) {
	if !s.repo.IsGit() {
		http.NotFound(w, r)
		return
	}
	space, err := s.workspace()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	for _, f := range space.Folders {
		for _, d := range f.Documents {
			for _, v := range d.History {
				if v.ID != r.URL.Query().Get("id") {
					continue
				}
				body, err := os.ReadFile(s.documentPath(f.ID, v.ID))
				if err != nil {
					writeErr(w, 500, err)
					return
				}
				writeJSON(w, 200, map[string]string{"text": string(body)})
				return
			}
		}
	}
	http.NotFound(w, r)
}
