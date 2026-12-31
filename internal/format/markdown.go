package format

import (
	"fmt"
	"strings"
)

// fenceExt maps the language of a fenced code block to the extension whose
// formatter handles it.
var fenceExt = map[string]string{
	"go":         ".go",
	"golang":     ".go",
	"json":       ".json",
	"js":         ".js",
	"javascript": ".js",
	"jsx":        ".jsx",
	"ts":         ".ts",
	"typescript": ".ts",
	"tsx":        ".tsx",
	"css":        ".css",
	"scss":       ".scss",
	"html":       ".html",
	"yaml":       ".yaml",
	"yml":        ".yaml",
	"py":         ".py",
	"python":     ".py",
	"rs":         ".rs",
	"rust":       ".rs",
	"c":          ".c",
	"h":          ".h",
	"cpp":        ".cpp",
	"c++":        ".cpp",
	"hpp":        ".hpp",
}

type fence struct {
	start int    // index of the opening fence line
	end   int    // index of the closing fence line
	char  byte   // '`' or '~'
	count int    // length of the opening run
	info  string // trimmed info string after the run
	lang  string // first word of info, lower case
}

// FormatFences formats the fenced code blocks of a Markdown document with the
// formatter of each block's language. Blocks whose language has no formatter,
// whose tool is missing or whose syntax is invalid stay as they were and are
// described in notes. Prose, fences and info strings are left untouched.
func FormatFences(src string) (out string, notes []string) {
	lines := strings.Split(src, "\n")
	var b strings.Builder
	last := 0
	changed := false
	for i := 0; i < len(lines); {
		f, ok := openFence(lines, i)
		if !ok {
			i++
			continue
		}
		close := findClose(lines, f)
		if close < 0 {
			i++
			continue
		}
		f.end = close
		body := strings.Join(lines[f.start+1:f.end], "\n")
		formatted, note, ok := formatFenceBody(f, body)
		if !ok {
			if note != "" {
				notes = append(notes, note)
			}
			i = close + 1
			continue
		}
		b.WriteString(strings.Join(lines[last:f.start+1], "\n"))
		b.WriteByte('\n')
		b.WriteString(formatted)
		b.WriteByte('\n')
		last = f.end
		changed = true
		i = close + 1
	}
	if !changed {
		return src, notes
	}
	b.WriteString(strings.Join(lines[last:], "\n"))
	return b.String(), notes
}

func openFence(lines []string, i int) (fence, bool) {
	line := lines[i]
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return fence{}, false
	}
	if len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return fence{}, false
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return fence{}, false
	}
	info := strings.TrimSpace(trimmed[n:])
	if ch == '`' && strings.ContainsRune(info, '`') {
		return fence{}, false
	}
	lang := info
	if sp := strings.IndexAny(lang, " \t{"); sp >= 0 {
		lang = lang[:sp]
	}
	return fence{start: i, char: ch, count: n, info: info, lang: strings.ToLower(lang)}, true
}

func findClose(lines []string, f fence) int {
	for j := f.start + 1; j < len(lines); j++ {
		line := strings.TrimSpace(lines[j])
		if len(line) < f.count {
			continue
		}
		all := true
		for k := 0; k < len(line); k++ {
			if line[k] != f.char {
				all = false
				break
			}
		}
		if all {
			return j
		}
	}
	return -1
}

// formatFenceBody formats one block, returning the note that explains why it
// was kept as it was when it could not be formatted.
func formatFenceBody(f fence, body string) (string, string, bool) {
	ext, known := fenceExt[f.lang]
	if !known || strings.TrimSpace(body) == "" {
		return "", "", false
	}
	out, err := Format("block"+ext, body+"\n")
	if err != nil {
		return "", fmt.Sprintf("line %d (%s): %v", f.start+1, f.lang, err), false
	}
	return strings.TrimRight(out, "\n"), "", true
}
