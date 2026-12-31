// Package session keeps what the editor had open last time: file paths,
// unsaved drafts and where the caret was, in one small JSON file.
package session

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Tab is one restored tab. Draft holds text that never reached disk.
type Tab struct {
	Path   string `json:"path,omitempty"`
	Draft  string `json:"draft,omitempty"`
	Cursor int    `json:"cursor,omitempty"`
	Scroll int    `json:"scroll,omitempty"`
}

// State is the whole session.

type State struct {
	Tabs   []Tab `json:"tabs,omitempty"`
	Active int   `json:"active"`
}

// Store reads and writes a session file.
type Store struct {
	Path string
}

// Load returns the saved state, or an empty one when there is none or it
// cannot be read: a damaged session must never stop the editor from starting.
func (s Store) Load() State {
	b, err := os.ReadFile(s.Path)
	if err != nil {
		return State{}
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}
	}
	if st.Active < 0 || st.Active >= len(st.Tabs) {
		st.Active = 0
	}
	return st
}

// Save writes the state atomically.
func (s Store) Save(st State) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}
