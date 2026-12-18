package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"dv/internal/secret"
)

type PromptSource struct {
	Repo   string `json:"repo"`
	Ref    string `json:"ref"`
	Folder string `json:"folder"`
}

type PromptFile struct {
	Data       []byte `json:"data"`
	Executable bool   `json:"executable,omitempty"`
}

type PromptGroup struct {
	Source PromptSource          `json:"source"`
	Commit string                `json:"commit"`
	Files  map[string]PromptFile `json:"files"`
}

// The prompts and skills can be updated independently from different commits.
type PromptEdit struct {
	Text  string `json:"text"`
	Reset bool   `json:"reset"`
	At    int64  `json:"at"`
}

type PromptLibrary struct {
	Edits   map[string][]PromptEdit `json:"edits,omitempty"`
	Version string                  `json:"version"`
	Source  PromptSource            `json:"source"`
	Groups  map[string]PromptGroup  `json:"groups"`
}

func (b *Board) PromptLibrary() (PromptLibrary, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.readPromptLibrary()
}

func (b *Board) readPromptLibrary() (PromptLibrary, error) {
	var library PromptLibrary
	data, err := os.ReadFile(filepath.Join(b.Dir(), "prompt-library.json"))
	if errors.Is(err, os.ErrNotExist) {
		return library, nil
	}
	if err != nil {
		return library, err
	}
	err = json.Unmarshal(data, &library)
	return library, err
}

func (b *Board) SavePromptLibrary(library PromptLibrary) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	data, err := json.Marshal(library)
	if err != nil {
		return err
	}
	return secret.WritePrivate(filepath.Join(b.Dir(), "prompt-library.json"), data, true)
}
