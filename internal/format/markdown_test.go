package format

import (
	"strings"
	"testing"
)

func TestFormatFencesFormatsGoAndKeepsProse(t *testing.T) {
	src := "# Title\n\n```go\npackage main\nfunc main(){println(\"x\")}\n```\n\nText after.\n"
	got, notes := FormatFences(src)
	if len(notes) != 0 {
		t.Fatalf("notes = %v", notes)
	}
	if !strings.Contains(got, "```go\npackage main\n\nfunc main() { println(\"x\") }\n```") {
		t.Errorf("go fence not formatted:\n%s", got)
	}
	if !strings.HasPrefix(got, "# Title\n\n") || !strings.HasSuffix(got, "\n\nText after.\n") {
		t.Errorf("prose changed:\n%q", got)
	}
}

func TestFormatFencesLeavesInvalidBlockAndNotesIt(t *testing.T) {
	src := "```go\nfunc {\n```\n"
	got, notes := FormatFences(src)
	if got != src {
		t.Errorf("invalid block was changed:\n%s", got)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "line 1") {
		t.Errorf("notes = %v", notes)
	}
}

func TestFormatFencesIgnoresUnknownLanguageAndTildeFences(t *testing.T) {
	src := "~~~brainfuck\n+++\n~~~\n\n```\nplain\n```\n"
	got, notes := FormatFences(src)
	if got != src || len(notes) != 0 {
		t.Errorf("got %q notes %v", got, notes)
	}
}

func TestFormatFencesFormatsSeveralBlocks(t *testing.T) {
	src := "```json\n{\"a\":1}\n```\n\n```go\npackage p\n```\n"
	got, notes := FormatFences(src)
	if len(notes) != 0 {
		t.Fatalf("notes = %v", notes)
	}
	if !strings.Contains(got, "{\n  \"a\": 1\n}") {
		t.Errorf("json not formatted:\n%s", got)
	}
	if !strings.Contains(got, "```go\npackage p\n```") {
		t.Errorf("second block damaged:\n%s", got)
	}
}
