package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/CodeCoreLab/folio/internal/ai"
	"github.com/CodeCoreLab/folio/internal/doc"
	"github.com/CodeCoreLab/folio/internal/format"
	"github.com/CodeCoreLab/folio/internal/session"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

const welcomeName = "开始"

// prefs is everything the app remembers between runs.
type prefs struct {
	AI           ai.Config `json:"ai"`
	SidebarWidth float32   `json:"sidebarWidth"`
	SplitPercent float32   `json:"splitPercent"`
	SoftWrap     bool      `json:"softWrap"`
	ShowSidebar  bool      `json:"showSidebar"`
}

// tab is one open document: its editor buffer, where it lives and how it is
// encoded. The editor keeps selections, folds and scroll in ed.
type tab struct {
	id       int
	path     string
	name     string // title of an untitled tab
	buf      *editor.Buffer
	ed       *editor.State
	enc      doc.Encoding
	perm     os.FileMode
	readOnly bool
	note     string
}

func (t *tab) title() string {
	if t.path != "" {
		return filepath.Base(t.path)
	}
	if t.name != "" {
		return t.name
	}
	return fmt.Sprintf("未命名-%d", t.id)
}

func (t *tab) isMarkdown() bool {
	ext := strings.ToLower(filepath.Ext(t.path))
	if ext == ".md" || ext == ".markdown" {
		return true
	}
	l := t.buf.Language()
	return l != nil && l.Name == "Markdown"
}

// app is the state of the window, read by the view on every frame.
type app struct {
	win    *mygo.Window
	tabs   []*tab
	active int
	nextID int

	prefs prefs

	// view mode: 0 source, 1 split, 2 preview
	previewMode int
	md          markdown.Options

	// dialogs and overlays
	settingsOpen bool
	aboutOpen    bool
	confirm      *tab
	confirmQuit  bool
	forceQuit    bool

	// AI rewrite modal
	aiOpen        bool
	aiInstruction string
	aiSelected    string
	aiWholeDoc    bool
	aiResult      string
	aiErr         string
	aiBusy        bool
	aiTarget      [2]int
	aiCancel      context.CancelFunc

	// persistence
	settingsPath string
	sessionPath  string

	// small transient state
	toastMsg     string
	pendingOpen  []string
	titleTabID   int
	titleVersion uint64
}

func newApp() *app {
	a := &app{
		prefs: prefs{
			AI:           ai.Config{Provider: "openai"},
			SidebarWidth: 240,
			SplitPercent: 50,
			SoftWrap:     true,
			ShowSidebar:  true,
		},
		nextID: 1,
	}
	a.md = markdown.Options{
		WrapCode: true,
		Theme:    &markdown.Theme{FontSize: 15, CodeSize: 0.875, BlockSpacing: 0.9},
	}
	a.md.EnableFrontmatter()
	return a
}

func (a *app) current() *tab {
	if a.active < 0 || a.active >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.active]
}

// update runs fn on the main thread and asks for a new frame.
func (a *app) update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// run runs fn on the main thread without forcing a frame on its own (menu
// actions that open dialogs use it).
func (a *app) run(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *app) toast(msg string) {
	a.toastMsg = msg
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) syncTitle() {
	if a.win == nil {
		return
	}
	t := a.current()
	if t == nil {
		a.win.SetTitle("Folio")
		return
	}
	title := t.title()
	if t.buf.Modified() {
		title = "● " + title
	}
	a.win.SetTitle(title + " — Folio")
}

func (a *app) afterTabsChanged() {
	if a.active < 0 {
		a.active = 0
	}
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	a.syncTitle()
}

func (a *app) addDoc(d *doc.Document, name string) *tab {
	buf := editor.NewBuffer(d.Content)
	if l := editor.LanguageFor(d.Path); l != nil {
		buf.SetLanguage(l)
	}
	ed := &editor.State{
		Buffer:      buf,
		ReadOnly:    d.ReadOnly,
		SoftWrap:    a.prefs.SoftWrap,
		WrapGuides:  []int{100},
		Placeholder: "开始输入…",
		Label:       "文档内容",
	}
	if d.Encoding == "" {
		d.Encoding = doc.UTF8
	}
	if d.Perm == 0 {
		d.Perm = 0o644
	}
	t := &tab{
		id:       a.nextID,
		path:     d.Path,
		name:     name,
		buf:      buf,
		ed:       ed,
		enc:      d.Encoding,
		perm:     d.Perm,
		readOnly: d.ReadOnly,
		note:     d.Note,
	}
	a.nextID++
	a.tabs = append(a.tabs, t)
	a.active = len(a.tabs) - 1
	a.afterTabsChanged()
	return t
}

func (a *app) newTab() *tab {
	t := a.addDoc(&doc.Document{Encoding: doc.UTF8, Perm: 0o644}, "")
	a.persist()
	return t
}

func (a *app) addWelcome() {
	t := a.addDoc(&doc.Document{Content: welcomeText, Encoding: doc.UTF8, Perm: 0o644}, welcomeName)
	t.buf.SetLanguage(editor.LanguageFor("welcome.md"))
	// The editor starts naming the language; the tab stays untitled.
	a.afterTabsChanged()
}

func samePath(x, y string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(x), filepath.Clean(y))
	}
	return filepath.Clean(x) == filepath.Clean(y)
}

// openPath opens a file in a new tab, or activates the tab that already shows
// it. A path that does not exist yet becomes a new empty buffer at that path.
func (a *app) openPath(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	for i, t := range a.tabs {
		if t.path != "" && samePath(t.path, abs) {
			a.active = i
			a.afterTabsChanged()
			return nil
		}
	}
	d, err := doc.Load(abs)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		d = &doc.Document{Path: abs, Encoding: doc.UTF8, Perm: 0o644}
	}
	t := a.addDoc(d, "")
	if d.ReadOnly && d.Note != "" {
		a.toast(d.Note)
	}
	_ = t
	a.persist()
	if a.win != nil {
		go func() { _ = mygo.App.AddRecentDocument(abs) }()
	}
	return nil
}

func (a *app) setActive(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.active = i
	a.afterTabsChanged()
	a.persist()
}

func (a *app) setActiveByID(id int) {
	for i, t := range a.tabs {
		if t.id == id {
			a.setActive(i)
			return
		}
	}
}

func bufferText(buf *editor.Buffer) (string, error) {
	var b bytes.Buffer
	if _, err := buf.WriteTo(&b); err != nil {
		return "", err
	}
	return b.String(), nil
}

var errNoPath = errors.New("no path")

// saveTabAs writes t to path atomically in the tab's encoding, keeping its
// line endings, and marks the buffer saved.
func (a *app) saveTabAs(t *tab, path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	text, err := bufferText(t.buf)
	if err != nil {
		return err
	}
	enc := t.enc
	if enc == "" {
		enc = doc.UTF8
	}
	perm := t.perm
	if perm == 0 {
		perm = 0o644
	}
	if err := doc.Save(abs, text, enc, perm); err != nil {
		return err
	}
	wasUntitled := t.path == ""
	t.path = abs
	t.name = ""
	if wasUntitled {
		if l := editor.LanguageFor(abs); l != nil {
			t.buf.SetLanguage(l)
		}
	}
	t.buf.MarkSaved()
	t.readOnly = false
	t.note = ""
	a.afterTabsChanged()
	a.persist()
	return nil
}

func (a *app) saveTab(t *tab) error {
	if t.path == "" {
		return errNoPath
	}
	if t.readOnly {
		return errors.New("当前文档为只读，无法保存")
	}
	if err := a.saveTabAs(t, t.path); err != nil {
		return err
	}
	a.toast("已保存 " + filepath.Base(t.path))
	return nil
}

// saveCurrent saves the active tab, or opens the Save dialog for an untitled
// one. It is called from the view, on the main thread.
func (a *app) saveCurrent() {
	t := a.current()
	if t == nil {
		return
	}
	if t.path == "" {
		go a.saveAsFlow(t)
		return
	}
	if err := a.saveTab(t); err != nil {
		a.toast("保存失败：" + err.Error())
	}
}

// saveAll writes every modified tab that has a path. Untitled tabs stay in the
// session as drafts.
func (a *app) saveAll() bool {
	for _, t := range a.tabs {
		if !t.buf.Modified() || t.path == "" || t.readOnly {
			continue
		}
		if err := a.saveTabAs(t, t.path); err != nil {
			a.toast("保存失败：" + err.Error())
			return false
		}
	}
	return true
}

func (a *app) openFlow() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win,
		Title:  "打开文件",
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md", "markdown"}},
			{Name: "文本与代码", Extensions: []string{"txt", "go", "json", "js", "ts", "tsx", "jsx", "css", "html", "py", "rs", "c", "cpp", "h", "hpp", "yaml", "yml", "toml", "xml", "cs", "java", "sql", "sh"}},
			{Name: "所有文件", Extensions: []string{"*"}},
		},
		Multiple: true,
	})
	if err != nil {
		a.run(func() { a.toast("打开失败：" + err.Error()) })
		return
	}
	if len(paths) == 0 {
		return
	}
	a.run(func() {
		for _, p := range paths {
			if err := a.openPath(p); err != nil {
				a.toast("打开失败：" + err.Error())
			}
		}
	})
}

// chooseSavePath asks the user where to save t with the native save dialog.
func (a *app) chooseSavePath(t *tab) (string, error) {
	defaultPath := t.path
	if defaultPath == "" {
		dir, err := os.UserHomeDir()
		if err != nil || dir == "" {
			dir = "."
		}
		defaultPath = filepath.Join(dir, t.title()+".md")
	}
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.win,
		Title:       "另存为",
		DefaultPath: defaultPath,
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md", "markdown"}},
			{Name: "纯文本", Extensions: []string{"txt"}},
			{Name: "所有文件", Extensions: []string{"*"}},
		},
	})
}

// saveAsFlow asks for a path for t and saves it there. It blocks on the
// native dialog, so callers run it in its own goroutine with t captured.
func (a *app) saveAsFlow(t *tab) {
	if t == nil {
		return
	}
	path, err := a.chooseSavePath(t)
	if err != nil {
		a.run(func() { a.toast("保存失败：" + err.Error()) })
		return
	}
	if path == "" {
		return
	}
	a.run(func() {
		if err := a.saveTabAs(t, path); err != nil {
			a.toast("保存失败：" + err.Error())
			return
		}
		a.toast("已保存 " + filepath.Base(path))
	})
}

// saveAsAndCloseFlow asks for a path for an untitled tab and closes it once
// saved. It runs in its own goroutine because the dialog blocks.
func (a *app) saveAsAndCloseFlow(t *tab) {
	path, err := a.chooseSavePath(t)
	if err != nil {
		a.run(func() { a.toast("保存失败：" + err.Error()) })
		return
	}
	if path == "" {
		return
	}
	a.run(func() {
		if err := a.saveTabAs(t, path); err != nil {
			a.toast("保存失败：" + err.Error())
			return
		}
		a.closeTab(t)
	})
}

func (a *app) formatCurrent() {
	t := a.current()
	if t == nil {
		return
	}
	if t.readOnly {
		a.toast("只读文档不可格式化")
		return
	}
	src := t.buf.String()
	var out string
	var notes []string
	if t.isMarkdown() {
		out, notes = format.FormatFences(src)
	} else {
		name := t.path
		if name == "" {
			name = syntheticName(t.buf)
		}
		var err error
		out, err = format.Format(name, src)
		if err != nil {
			a.toast(formatError(err))
			return
		}
	}
	var msg []string
	if out != src {
		t.buf.Set(out)
		msg = append(msg, "已格式化")
	}
	if len(notes) > 0 {
		shown := notes
		if len(shown) > 2 {
			shown = shown[:2]
		}
		msg = append(msg, "部分代码块未格式化："+strings.Join(shown, "；"))
	}
	if len(msg) == 0 {
		msg = append(msg, "无需格式化")
	}
	a.toast(strings.Join(msg, " · "))
	if a.win != nil {
		a.win.Invalidate()
	}
}

func formatError(err error) string {
	var missing *format.MissingToolError
	if errors.As(err, &missing) {
		return fmt.Sprintf("未找到外部格式化工具 %s，请先安装后重试", missing.Tool)
	}
	if errors.Is(err, format.ErrUnsupported) {
		return "该文件类型暂不支持格式化"
	}
	return err.Error()
}

// syntheticName guesses a file name from the buffer's language so formatters
// know what kind of code an untitled buffer holds.
func syntheticName(buf *editor.Buffer) string {
	l := buf.Language()
	if l == nil {
		return "untitled.txt"
	}
	switch l.Name {
	case "Go":
		return "untitled.go"
	case "JSON":
		return "untitled.json"
	case "JavaScript":
		return "untitled.js"
	case "TypeScript":
		return "untitled.ts"
	case "Python":
		return "untitled.py"
	case "Rust":
		return "untitled.rs"
	case "C":
		return "untitled.c"
	case "C++":
		return "untitled.cpp"
	case "HTML":
		return "untitled.html"
	case "CSS":
		return "untitled.css"
	case "YAML":
		return "untitled.yaml"
	case "Markdown":
		return "untitled.md"
	}
	return "untitled.txt"
}

func (a *app) requestCloseTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	t := a.tabs[i]
	if t.buf.Modified() {
		a.confirm = t
		return
	}
	a.closeTab(t)
}

func (a *app) closeTab(t *tab) {
	idx := -1
	for i, x := range a.tabs {
		if x == t {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	wasActive := a.current() == t
	a.tabs = append(a.tabs[:idx], a.tabs[idx+1:]...)
	switch {
	case wasActive:
		a.active = idx
		if a.active >= len(a.tabs) {
			a.active = len(a.tabs) - 1
		}
	case idx < a.active:
		a.active--
	}
	a.confirm = nil
	if len(a.tabs) == 0 {
		a.active = 0
		a.addWelcome()
	} else {
		a.afterTabsChanged()
	}
	a.persist()
}

func (a *app) hasUnsaved() bool {
	for _, t := range a.tabs {
		if t.buf.Modified() && !(t.path == "" && t.name == welcomeName) {
			return true
		}
	}
	return false
}

func (a *app) unsavedNames() []string {
	var names []string
	for _, t := range a.tabs {
		if t.buf.Modified() && !(t.path == "" && t.name == welcomeName) {
			names = append(names, t.title())
		}
	}
	return names
}

func (a *app) openAI() {
	t := a.current()
	if t == nil {
		return
	}
	if t.readOnly {
		a.toast("只读文档不可改写")
		return
	}
	sel := t.ed.Selection()
	start, end := sel.Start(), sel.End()
	if end > start {
		a.aiSelected = t.buf.Slice(start, end)
		a.aiWholeDoc = false
	} else {
		start, end = 0, t.buf.Len()
		a.aiSelected = t.buf.String()
		a.aiWholeDoc = true
	}
	a.aiTarget = [2]int{start, end}
	a.aiInstruction = "润色这段文字，使其更清晰、自然"
	a.aiResult = ""
	a.aiErr = ""
	a.aiBusy = false
	a.aiOpen = true
}

func (a *app) startAI() {
	if a.aiBusy || strings.TrimSpace(a.aiInstruction) == "" {
		return
	}
	if strings.TrimSpace(a.setAIModel()) == "" {
		a.aiErr = "请先在设置中填写模型名称"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if a.aiCancel != nil {
		a.aiCancel()
	}
	a.aiCancel = cancel
	a.aiBusy = true
	a.aiErr = ""
	a.aiResult = ""
	a.update(func() {})
	cfg := a.prefs.AI
	instruction := a.aiInstruction
	selected := a.aiSelected
	go a.streamAI(ctx, cfg, instruction, selected)
}

func (a *app) setAIModel() string {
	return a.prefs.AI.Model
}

// runAI streams a reply for the current modal state synchronously. Tests call
// it directly; the app starts streamAI through startAI with its own snapshots.
func (a *app) runAI(ctx context.Context) {
	a.streamAI(ctx, a.prefs.AI, a.aiInstruction, a.aiSelected)
}

func (a *app) streamAI(ctx context.Context, cfg ai.Config, instruction, selected string) {
	msgs := ai.RewriteMessages(instruction, selected)
	reply, err := ai.Stream(ctx, cfg, msgs, func(delta string) {
		a.update(func() { a.aiResult += delta })
	})
	a.update(func() {
		a.aiBusy = false
		if err != nil && ctx.Err() == nil {
			a.aiErr = err.Error()
		} else if err == nil && a.aiResult == "" {
			a.aiResult = reply
		}
	})
}

func (a *app) stopAI() {
	if a.aiCancel != nil {
		a.aiCancel()
		a.aiCancel = nil
	}
	a.aiBusy = false
	if a.aiResult == "" {
		a.aiErr = "已停止生成"
	}
}

func (a *app) applyAI() {
	t := a.current()
	if t == nil || strings.TrimSpace(a.aiResult) == "" {
		return
	}
	repl := ai.ExtractReplacement(a.aiResult)
	start, end := a.aiTarget[0], a.aiTarget[1]
	if end > t.buf.Len() {
		end = t.buf.Len()
	}
	if start > end {
		start = end
	}
	if start < 0 {
		start = 0
	}
	t.buf.Edit(editor.Edit{Start: start, End: end, Text: repl})
	t.ed.Select(start, start+len(repl))
	a.aiOpen = false
	a.aiBusy = false
	if a.aiCancel != nil {
		a.aiCancel()
		a.aiCancel = nil
	}
	a.toast("已应用 AI 改写")
}

func (a *app) setupPaths() {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return
	}
	root := filepath.Join(dir, "Folio")
	a.settingsPath = filepath.Join(root, "settings.json")
	a.sessionPath = filepath.Join(root, "session.json")
}

// loadPersisted reads settings and restores the last session. Missing or
// damaged files leave the defaults in place.
func (a *app) loadPersisted() {
	a.setupPaths()
	if a.settingsPath != "" {
		if b, err := os.ReadFile(a.settingsPath); err == nil {
			p := a.prefs
			if json.Unmarshal(b, &p) == nil {
				if p.SidebarWidth < 120 || p.SidebarWidth > 600 {
					p.SidebarWidth = 240
				}
				if p.SplitPercent < 15 || p.SplitPercent > 85 {
					p.SplitPercent = 50
				}
				a.prefs = p
			}
		}
	}
	a.restoreSession()
}

func (a *app) restoreSession() {
	if a.sessionPath == "" {
		return
	}
	st := (session.Store{Path: a.sessionPath}).Load()
	for _, saved := range st.Tabs {
		switch {
		case saved.Path != "":
			d, err := doc.Load(saved.Path)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					continue
				}
				d = &doc.Document{Path: saved.Path, Encoding: doc.UTF8, Perm: 0o644}
			}
			t := a.addDoc(d, "")
			if saved.Draft != "" && saved.Draft != d.Content {
				t.buf.Set(saved.Draft)
			}
			a.restoreCaret(t, saved)
		case saved.Draft != "":
			t := a.addDoc(&doc.Document{Encoding: doc.UTF8, Perm: 0o644}, "")
			t.buf.Set(saved.Draft)
			a.restoreCaret(t, saved)
		}
	}
	if len(a.tabs) == 0 {
		a.addWelcome()
		a.active = 0
	} else {
		a.active = st.Active
		a.afterTabsChanged()
	}
}

func (a *app) restoreCaret(t *tab, saved session.Tab) {
	if saved.Cursor > 0 && saved.Cursor <= t.buf.Len() {
		t.ed.Select(saved.Cursor, saved.Cursor)
	}
	if saved.Scroll > 0 {
		t.ed.ScrollTo(saved.Scroll)
	}
}

// persist writes settings and the session, including unsaved drafts.
func (a *app) persist() {
	if a.settingsPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(a.settingsPath), 0o755); err != nil {
		return
	}
	if b, err := json.MarshalIndent(a.prefs, "", "  "); err == nil {
		_ = os.WriteFile(a.settingsPath, b, 0o600)
	}
	if a.sessionPath == "" {
		return
	}
	st := session.State{}
	cur := a.current()
	activeIdx := 0
	for _, t := range a.tabs {
		if t.path == "" && !t.buf.Modified() && (t.name == welcomeName || t.buf.Len() == 0) {
			continue
		}
		if t == cur {
			activeIdx = len(st.Tabs)
		}
		tab := session.Tab{Path: t.path, Cursor: t.ed.Cursor(), Scroll: int(t.ed.ScrollY())}
		if t.path == "" || t.buf.Modified() {
			tab.Draft = t.buf.String()
		}
		st.Tabs = append(st.Tabs, tab)
	}
	st.Active = activeIdx
	_ = (session.Store{Path: a.sessionPath}).Save(st)
}
