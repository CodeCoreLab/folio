package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CodeCoreLab/folio/internal/ai"
	"github.com/CodeCoreLab/folio/internal/doc"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWelcomePreviewAndNewTab(t *testing.T) {
	a := newApp()
	a.prefs.ShowSidebar = false
	a.addWelcome()
	tt := ui.NewTester(a.view, 1200, 760)
	if !tt.HasText("开始") {
		t.Fatalf("tab title missing, texts: %q", tt.Texts())
	}
	if err := tt.Click("预览"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("欢迎使用 Folio") {
		t.Fatalf("preview did not render the welcome heading, texts: %q", tt.Texts())
	}
	if err := tt.Click("新建"); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 2 {
		t.Fatalf("tabs = %d, want 2", len(a.tabs))
	}
	if a.current().title() == welcomeName {
		t.Error("new tab did not become active")
	}
}

func TestOpenMarkdownPreviewAndSave(t *testing.T) {
	path := writeTemp(t, "note.md", "# 标题\n\n第一段。\n")
	a := newApp()
	a.prefs.ShowSidebar = false
	if err := a.openPath(path); err != nil {
		t.Fatal(err)
	}
	a.previewMode = 1
	tt := ui.NewTester(a.view, 1200, 760)
	if !tt.HasText("note.md") {
		t.Fatalf("tab title missing, texts: %q", tt.Texts())
	}
	if !tt.HasText("标题") {
		t.Fatalf("preview heading missing, texts: %q", tt.Texts())
	}
	tab := a.current()
	tab.buf.Edit(editor.Edit{Start: tab.buf.Len(), End: tab.buf.Len(), Text: "\n第二段。\n"})
	tt.Frame()
	if !tt.HasText("第二段") {
		t.Fatalf("preview did not follow the edit, texts: %q", tt.Texts())
	}
	if !tab.buf.Modified() {
		t.Fatal("buffer should be modified after an edit")
	}
	if err := a.saveTab(tab); err != nil {
		t.Fatal(err)
	}
	if tab.buf.Modified() {
		t.Error("saved buffer still reports modified")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "第二段") {
		t.Errorf("saved file missing the edit: %q", got)
	}
}

func TestFormatGoFileFromToolbarThenSave(t *testing.T) {
	path := writeTemp(t, "main.go", "package main\nfunc main(){println(\"x\")}\n")
	a := newApp()
	a.prefs.ShowSidebar = false
	if err := a.openPath(path); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 760)
	if err := tt.Click("格式化"); err != nil {
		t.Fatal(err)
	}
	tab := a.current()
	if !strings.Contains(tab.buf.String(), "func main() { println(\"x\") }") {
		t.Fatalf("go file not formatted: %q", tab.buf.String())
	}
	if !tab.buf.Modified() {
		t.Error("formatted buffer should be modified")
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "func main() { println(\"x\") }") {
		t.Errorf("saved go file not formatted: %q", got)
	}
}

func TestFormatMarkdownCodeBlocksInApp(t *testing.T) {
	src := "# T\n\n~~~go\npackage p\nfunc f(){}\n~~~\n"
	path := writeTemp(t, "doc.md", src)
	a := newApp()
	a.prefs.ShowSidebar = false
	if err := a.openPath(path); err != nil {
		t.Fatal(err)
	}
	a.formatCurrent()
	got := a.current().buf.String()
	if !strings.Contains(got, "func f() {}") {
		t.Errorf("fence not formatted: %q", got)
	}
	if !strings.HasPrefix(got, "# T\n\n") {
		t.Errorf("prose changed: %q", got)
	}
}

func TestCloseDirtyTabPromptsForChoice(t *testing.T) {
	path := writeTemp(t, "a.md", "# A\n")
	a := newApp()
	a.prefs.ShowSidebar = false
	if err := a.openPath(path); err != nil {
		t.Fatal(err)
	}
	tab := a.current()
	tab.buf.Edit(editor.Edit{Start: 0, End: 0, Text: "x"})
	tt := ui.NewTester(a.view, 1200, 760)
	if err := tt.Click("×"); err != nil {
		t.Fatal(err)
	}
	if a.confirm != tab {
		t.Fatal("close prompt not shown for a modified tab")
	}
	if !tt.HasText("未保存的修改") {
		t.Fatalf("prompt title missing, texts: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 1 || a.confirm != nil {
		t.Fatalf("cancel changed state: tabs=%d confirm=%v", len(a.tabs), a.confirm != nil)
	}
	if err := tt.Click("×"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("不保存"); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 1 || a.tabs[0].name != welcomeName {
		t.Fatalf("closing the last tab should open the welcome tab, got %d tabs", len(a.tabs))
	}
}

func TestAIStreamingReplacesSelection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"润色后\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"的文字\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	path := writeTemp(t, "ai.md", "原句")
	a := newApp()
	a.prefs.ShowSidebar = false
	if err := a.openPath(path); err != nil {
		t.Fatal(err)
	}
	tab := a.current()
	tab.ed.Select(0, tab.buf.Len())
	a.openAI()
	if a.aiWholeDoc || a.aiSelected != "原句" {
		t.Fatalf("selection not captured: whole=%v selected=%q", a.aiWholeDoc, a.aiSelected)
	}
	a.prefs.AI = ai.Config{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}
	a.aiInstruction = "润色"
	tt := ui.NewTester(a.view, 1200, 760)
	if !tt.HasText("AI 改写") {
		t.Fatalf("AI modal not shown, texts: %q", tt.Texts())
	}
	a.runAI(context.Background())
	tt.Frame()
	if a.aiErr != "" {
		t.Fatalf("AI error: %s", a.aiErr)
	}
	if a.aiResult != "润色后的文字" {
		t.Fatalf("result = %q", a.aiResult)
	}
	if err := tt.Click("替换选区"); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(tab.buf.String()) != "润色后的文字" {
		t.Fatalf("buffer = %q, want replaced selection", tab.buf.String())
	}
	if a.aiOpen {
		t.Error("AI modal stayed open after applying")
	}
}

func TestSaveKeepsLegacyEncodingAndLineEndings(t *testing.T) {
	raw, err := doc.Encode("第一行\r\n第二行\r\n", doc.GB18030)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "gbk.txt")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.prefs.ShowSidebar = false
	if err := a.openPath(path); err != nil {
		t.Fatal(err)
	}
	tab := a.current()
	if tab.enc != doc.GB18030 {
		t.Fatalf("encoding = %v, want GB18030", tab.enc)
	}
	tab.buf.Edit(editor.Edit{Start: 0, End: 0, Text: "新增\r\n"})
	if err := a.saveTab(tab); err != nil {
		t.Fatal(err)
	}
	d, err := doc.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Encoding != doc.GB18030 {
		t.Errorf("saved encoding = %v, want GB18030", d.Encoding)
	}
	if !strings.Contains(d.Content, "新增") || !strings.Contains(d.Content, "第二行") {
		t.Errorf("content = %q", d.Content)
	}
	if !strings.Contains(d.Content, "\r\n") {
		t.Errorf("line endings not preserved: %q", d.Content)
	}
}

func TestSettingsAndSessionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := writeTemp(t, "draft.md", "hello")
	a := newApp()
	a.loadPersisted()
	if err := a.openPath(path); err != nil {
		t.Fatal(err)
	}
	tab := a.current()
	tab.buf.Edit(editor.Edit{Start: 0, End: 0, Text: "draft "})
	tab.ed.Select(6, 6)
	a.prefs.AI.Model = "test-model"
	a.persist()

	b := newApp()
	b.loadPersisted()
	if b.prefs.AI.Model != "test-model" {
		t.Errorf("model = %q, want test-model", b.prefs.AI.Model)
	}
	if len(b.tabs) != 1 || b.tabs[0].path != path {
		t.Fatalf("restored tabs = %d, active path = %q", len(b.tabs), path)
	}
	if got := b.tabs[0].buf.String(); got != "draft hello" {
		t.Errorf("restored draft = %q", got)
	}
	if !b.tabs[0].buf.Modified() {
		t.Error("restored unsaved draft should be marked modified")
	}
	if got := b.tabs[0].ed.Cursor(); got != 6 {
		t.Errorf("restored cursor = %d, want 6", got)
	}
}
