package doc

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassifyThresholds(t *testing.T) {
	if p := Classify(100); !p.Highlight || p.ReadOnly {
		t.Errorf("small file policy = %+v", p)
	}
	if p := Classify(HighlightLimit + 1); p.Highlight || p.ReadOnly {
		t.Errorf("medium file policy = %+v", p)
	}
	if p := Classify(ReadOnlyLimit + 1); !p.ReadOnly || p.Reason == "" {
		t.Errorf("large file policy = %+v", p)
	}
}

func TestLoadMissingFileReportsNotExist(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nope.txt"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v, want not exist", err)
	}
}

func TestSaveThenLoadPreservesEncodingAndText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.txt")
	text := "第一行\r\n第二行\n"
	if err := Save(path, text, GB18030, 0o644); err != nil {
		t.Fatalf("Save: %v", err)
	}
	d, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.Encoding != GB18030 {
		t.Errorf("encoding = %v, want GB18030", d.Encoding)
	}
	if d.Content != text {
		t.Errorf("content = %q, want %q", d.Content, text)
	}
	if d.ReadOnly {
		t.Error("freshly saved file is read-only")
	}
}

func TestWriteAtomicReplacesContentAndLeavesNoTemps(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := WriteAtomic(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Errorf("content = %q", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("leftover files: %d entries, want 1", len(entries))
	}
}

func TestLoadMarksUnwritableFileReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ro.txt")
	if err := os.WriteFile(path, []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	d, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !d.ReadOnly {
		t.Error("read-only file loaded as writable")
	}
}

func TestLoadNormalisesLineEndingsOnlyThroughBuffer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crlf.txt")
	if err := os.WriteFile(path, []byte("a\r\nb\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.Content, "\r\n") {
		t.Errorf("content = %q, want raw CRLF kept for the editor buffer", d.Content)
	}
}
