package doc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Size thresholds, borrowed from Huncrow's editor practice.
const (
	// HighlightLimit is where soft previews and decorations stop being built.
	HighlightLimit int64 = 2 << 20
	// ReadOnlyLimit is where a file opens locked, to keep memory and latency flat.
	ReadOnlyLimit int64 = 20 << 20
	// HardLimit is where the editor refuses to open the file at all.
	HardLimit int64 = 256 << 20
)

// ErrTooLarge is returned by Load for files past HardLimit.
var ErrTooLarge = errors.New("doc: file is larger than 256 MiB")

// Policy says what the editor may do with a file of a given size.
type Policy struct {
	Highlight bool
	ReadOnly  bool
	Reason    string
}

// Classify returns the policy for a file size in bytes.
func Classify(size int64) Policy {
	switch {
	case size <= HighlightLimit:
		return Policy{Highlight: true}
	case size <= ReadOnlyLimit:
		return Policy{}
	default:
		return Policy{ReadOnly: true, Reason: "large file (>20 MiB) opened read-only"}
	}
}

// Document is a text file as loaded from disk.
type Document struct {
	Path     string
	Content  string
	Encoding Encoding
	Perm     fs.FileMode
	Size     int64
	ReadOnly bool
	Note     string
}

// Load reads a text file into a Document. Missing files are reported as an
// os.ErrNotExist error so callers can create a new buffer for them.
func Load(path string) (*Document, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("doc: %s is a directory", path)
	}
	if info.Size() > HardLimit {
		return nil, ErrTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text, enc := Decode(data)
	perm := info.Mode().Perm()
	doc := &Document{Path: path, Content: text, Encoding: enc, Perm: perm, Size: int64(len(data))}
	policy := Classify(doc.Size)
	if policy.ReadOnly {
		doc.ReadOnly = true
		doc.Note = policy.Reason
	}
	if perm&0o200 == 0 {
		doc.ReadOnly = true
		doc.Note = "file is not writable"
	}
	return doc, nil
}

// Save encodes text and writes it to path atomically, keeping perm.
// Text keeps the line endings it carries.
func Save(path, text string, enc Encoding, perm fs.FileMode) error {
	data, err := Encode(text, enc)
	if err != nil {
		return err
	}
	if perm == 0 {
		perm = 0o644
	}
	return WriteAtomic(path, data, perm)
}

// WriteAtomic writes data to a temporary file beside path and renames it over
// path, so a crash never leaves a half-written file and other programs never
// read a partially updated one.
func WriteAtomic(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
