// Package format formats source text with the standard library first and with
// external formatters the user already has, never bundling one of its own.
package format

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	gofmt "go/format"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrUnsupported is returned for files no formatter handles.
var ErrUnsupported = errors.New("no formatter for this file type")

// MissingToolError says which external formatter would have handled a file.
type MissingToolError struct {
	Tool string
	Ext  string
}

func (e *MissingToolError) Error() string {
	return fmt.Sprintf("%s is not installed; install %s to format %s files", e.Tool, e.Tool, e.Ext)
}

type external struct {
	tool  string
	args  func(path string) []string
	stdin bool
}

var externals = map[string]external{
	".js":       {"prettier", prettierArgs, true},
	".jsx":      {"prettier", prettierArgs, true},
	".ts":       {"prettier", prettierArgs, true},
	".tsx":      {"prettier", prettierArgs, true},
	".css":      {"prettier", prettierArgs, true},
	".scss":     {"prettier", prettierArgs, true},
	".html":     {"prettier", prettierArgs, true},
	".md":       {"prettier", prettierArgs, true},
	".markdown": {"prettier", prettierArgs, true},
	".yaml":     {"prettier", prettierArgs, true},
	".yml":      {"prettier", prettierArgs, true},
	".py":       {"ruff", func(string) []string { return []string{"format", "-"} }, true},
	".rs":       {"rustfmt", func(string) []string { return []string{"--emit", "stdout", "--edition", "2021"} }, true},
	".c":        {"clang-format", clangArgs, true},
	".h":        {"clang-format", clangArgs, true},
	".cc":       {"clang-format", clangArgs, true},
	".cpp":      {"clang-format", clangArgs, true},
	".hpp":      {"clang-format", clangArgs, true},
}

func prettierArgs(path string) []string { return []string{"--stdin-filepath", path} }
func clangArgs(path string) []string    { return []string{"--assume-filename=" + path} }

// Format returns src formatted according to the file type of path.
func Format(path, src string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		out, err := gofmt.Source([]byte(src))
		if err != nil {
			return "", fmt.Errorf("go format: %w", err)
		}
		return string(out), nil
	case ".json":
		return formatJSON(src)
	}
	f, ok := externals[ext]
	if !ok {
		return "", ErrUnsupported
	}
	bin, err := exec.LookPath(f.tool)
	if err != nil {
		return "", &MissingToolError{Tool: f.tool, Ext: ext}
	}
	cmd := exec.Command(bin, f.args(path)...)
	cmd.Stdin = strings.NewReader(src)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s: %s", f.tool, msg)
	}
	return out.String(), nil
}

func formatJSON(src string) (string, error) {
	if !json.Valid([]byte(src)) {
		return "", errors.New("json format: invalid JSON")
	}
	trimmed := strings.TrimRight(src, " \t\r\n")
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(trimmed), "", "  "); err != nil {
		return "", fmt.Errorf("json format: %w", err)
	}
	buf.WriteByte('\n')
	return buf.String(), nil
}
