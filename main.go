// Folio is a local-first Markdown and code editor for Windows, macOS and
// Linux. It draws its native interface with MyGo, keeps the document model in
// internal packages and never needs a browser runtime.
package main

import (
	"log"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

func (a *app) buildMenu() *mygo.Menu {
	click := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.run(fn) }
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "新建", Accelerator: "CmdOrCtrl+N", Click: click(func() { a.newTab() })},
			{Label: "打开…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { go a.openFlow() }},
			mygo.Separator(),
			{Label: "保存", Accelerator: "CmdOrCtrl+S", Click: click(func() { a.saveCurrent() })},
			{Label: "另存为…", Accelerator: "CmdOrCtrl+Shift+S", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.run(func() {
					if t := a.current(); t != nil {
						go a.saveAsFlow(t)
					}
				})
			}},
			mygo.Separator(),
			{Label: "关闭标签页", Accelerator: "CmdOrCtrl+W", Click: click(func() { a.requestCloseTab(a.active) })},
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "切换侧栏", Accelerator: "CmdOrCtrl+B", Click: click(func() {
				a.prefs.ShowSidebar = !a.prefs.ShowSidebar
				a.persist()
			})},
			{Label: "自动换行", Accelerator: "Alt+Z", Click: click(func() {
				a.prefs.SoftWrap = !a.prefs.SoftWrap
				a.persist()
			})},
			mygo.Separator(),
			{Label: "源码模式", Accelerator: "CmdOrCtrl+1", Click: click(func() { a.previewMode = 0 })},
			{Label: "分栏模式", Accelerator: "CmdOrCtrl+2", Click: click(func() { a.previewMode = 1 })},
			{Label: "预览模式", Accelerator: "CmdOrCtrl+3", Click: click(func() { a.previewMode = 2 })},
			mygo.Separator(),
			{Label: "格式化文档", Accelerator: "Alt+Shift+F", Click: click(func() { a.formatCurrent() })},
			{Label: "AI 改写…", Accelerator: "CmdOrCtrl+K", Click: click(func() { a.openAI() })},
			mygo.Separator(),
			{Label: "设置…", Click: click(func() { a.settingsOpen = true })},
			{Label: "关于 Folio", Click: click(func() { a.aboutOpen = true })},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

func main() {
	a := newApp()
	a.loadPersisted()
	mygo.App.SetName("Folio")
	// The interface is written in Simplified Chinese; this also makes the
	// framework's role menus and control texts (编辑、窗口、撤销、复制…) match.
	mygo.App.SetLanguages("zh-Hans")
	mygo.App.OnOpenFile(func(path string) {
		a.run(func() {
			if a.win == nil {
				a.pendingOpen = append(a.pendingOpen, path)
				return
			}
			if err := a.openPath(path); err != nil {
				a.toast("打开失败：" + err.Error())
			}
		})
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if a.hasUnsaved() && !a.forceQuit && !e.SessionEnding {
			e.PreventDefault()
			a.run(func() { a.confirmQuit = true })
			return
		}
		a.persist()
	})
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(a.buildMenu())
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Folio",
			Width:     1180,
			Height:    760,
			MinWidth:  760,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.hasUnsaved() && !a.forceQuit {
				e.PreventDefault()
				a.confirmQuit = true
				a.win.Update(func() {})
				return
			}
			a.persist()
		})
		if len(a.pendingOpen) > 0 {
			paths := a.pendingOpen
			a.pendingOpen = nil
			a.win.Update(func() {
				for _, p := range paths {
					if err := a.openPath(p); err != nil {
						a.toast("打开失败：" + err.Error())
					}
				}
			})
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
