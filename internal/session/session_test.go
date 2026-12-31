package session

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "sub", "session.json")}
	want := State{Tabs: []Tab{
		{Path: "C:/a.txt", Cursor: 12, Scroll: 3},
		{Draft: "unsaved", Cursor: 4},
	}, Active: 1}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	if got := store.Load(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadMissingIsEmpty(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "none.json")}
	if got := store.Load(); len(got.Tabs) != 0 || got.Active != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestLoadCorruptIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := (Store{Path: path}).Load(); len(got.Tabs) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestLoadClampsActive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(path, []byte(`{"tabs":[{"path":"a"}],"active":9}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := (Store{Path: path}).Load(); got.Active != 0 {
		t.Errorf("active = %d, want 0", got.Active)
	}
}
