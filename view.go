package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/CodeCoreLab/folio/internal/doc"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *app) view(c *ui.Context) {
	t := c.Theme()
	if a.toastMsg != "" {
		msg := a.toastMsg
		a.toastMsg = ""
		c.Toast(msg)
	}
	if len(a.tabs) == 0 {
		a.addWelcome()
	}
	if a.active < 0 {
		a.active = 0
	}
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	tab := a.current()
	if tab != nil {
		tab.ed.SoftWrap = a.prefs.SoftWrap
		if tab.id != a.titleTabID || tab.buf.Version() != a.titleVersion {
			a.titleTabID, a.titleVersion = tab.id, tab.buf.Version()
			a.syncTitle()
		}
	}
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		a.tabBar(c, t)
		a.toolbar(c, t, tab)
		if tab == nil {
			return
		}
		if a.prefs.ShowSidebar {
			ui.Split(c, &a.prefs.SidebarWidth, func() { a.sidebar(c, t) }, func() { a.mainPane(c, t, tab) }).
				SplitReset(240).Grow(1).FillWidth()
		} else {
			a.mainPane(c, t, tab)
		}
		a.statusBar(c, t, tab)
	})
	a.overlays(c, t)
}

func (a *app) tabBar(c *ui.Context, t *ui.Theme) {
	ui.Row(c).AlignItems(ui.Center).Gap(2).Padding(6, 8).Background(t.Surface).
		BorderWidth(0, 0, 1, 1).BorderColor(t.Border).Children(func() {
		for i, tab := range a.tabs {
			i, tab := i, tab
			ui.Row(c.Key(tab.id)).AlignItems(ui.Center).Gap(2).Children(func() {
				label := tab.title()
				b := ui.Button(c, label).KeepFocus().Padding(4, 8).Radius(6).Tooltip(tabTooltip(tab))
				if i == a.active {
					b.Background(t.Background).Border(1, t.Border)
				} else {
					b.Background(t.Surface)
				}
				if b.Clicked() {
					a.setActive(i)
				}
				if tab.buf.Modified() {
					ui.Text(c, "●").FontSize(9).TextColor(t.Accent).Tooltip("有未保存的修改")
				}
				if ui.Button(c, "×").Label("关闭 "+label).Tooltip("关闭标签页").KeepFocus().Padding(2, 6).Clicked() {
					a.requestCloseTab(i)
				}
			})
		}
		ui.Box(c).Grow(1)
		if ui.Button(c, "+").Label("新建标签页").Tooltip("新建标签页 (Ctrl+N)").Clicked() {
			a.newTab()
		}
	})
}

func tabTooltip(tab *tab) string {
	name := tab.path
	if name == "" {
		name = tab.title() + "（未保存）"
	}
	if tab.readOnly {
		name += " · 只读"
	}
	return name
}

func (a *app) toolbar(c *ui.Context, t *ui.Theme, tab *tab) {
	readOnly := tab == nil || tab.readOnly
	ui.Row(c).Gap(8).Padding(8, 12).AlignItems(ui.Center).BorderWidth(0, 0, 1, 1).BorderColor(t.Border).Children(func() {
		if ui.Button(c, "新建").Tooltip("新建标签页 (Ctrl+N)").Clicked() {
			a.newTab()
		}
		if ui.Button(c, "打开").Tooltip("打开文件 (Ctrl+O)").Clicked() {
			go a.openFlow()
		}
		if ui.Button(c, "保存").Tooltip("保存 (Ctrl+S)").Disabled(readOnly).Clicked() {
			a.saveCurrent()
		}
		ui.Box(c).Width(1).Height(20).Background(t.Border)
		if ui.Button(c, "格式化").Tooltip("格式化文档或代码块 (Shift+Alt+F)").Disabled(readOnly).Clicked() {
			a.formatCurrent()
		}
		if ui.Button(c, "AI 改写").Tooltip("用 AI 改写选区或全文 (Ctrl+K)").Disabled(readOnly).Clicked() {
			a.openAI()
		}
		ui.Box(c).Grow(1)
		if tab != nil && tab.isMarkdown() {
			ui.Segmented(c, &a.previewMode, "源码", "分栏", "预览").Label("视图模式")
		}
		ui.Text(c, "换行").FontSize(12).TextColor(t.TextMuted)
		ui.Switch(c, &a.prefs.SoftWrap).Label("自动换行")
		if ui.Button(c, "设置").Tooltip("设置 AI 服务与模型").Clicked() {
			a.settingsOpen = true
		}
		if ui.Button(c, "侧栏").Tooltip("显示或隐藏侧栏 (Ctrl+B)").Clicked() {
			a.prefs.ShowSidebar = !a.prefs.ShowSidebar
			a.persist()
		}
	})
}

func (a *app) sidebar(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Fill().MinWidth(0).Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(10, 12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "文档").Bold().Grow(1)
			ui.Badge(c, strconv.Itoa(len(a.tabs)))
		})
		sel := ""
		if tab := a.current(); tab != nil {
			sel = strconv.Itoa(tab.id)
		}
		sb := ui.Sidebar(c, &sel, func() {
			ui.SidebarSection(c, "已打开", nil, func() {
				for _, tab := range a.tabs {
					label := tab.title()
					if tab.buf.Modified() {
						label += " ●"
					}
					if tab.readOnly {
						label += "（只读）"
					}
					ui.SidebarItem(c.Key(tab.id), strconv.Itoa(tab.id), nil, label)
				}
			})
		}).Grow(1).Label("已打开文档")
		if sb.Changed() {
			if id, err := strconv.Atoi(sel); err == nil {
				a.setActiveByID(id)
			}
		}
		ui.Divider(c)
		if tab := a.current(); tab != nil {
			ui.Column(c).Padding(10, 12).Gap(4).Children(func() {
				a.docInfo(c, t, tab)
			})
		}
	})
}

func (a *app) docInfo(c *ui.Context, t *ui.Theme, tab *tab) {
	path := tab.path
	if path == "" {
		path = "尚未保存到文件"
	}
	ui.Text(c, path).FontSize(12).TextColor(t.TextMuted).SingleLine().Tooltip(path)
	enc := tab.enc
	if enc == "" {
		enc = doc.UTF8
	}
	ui.Textf(c, "编码 %s · 语言 %s", enc.Name(), languageName(tab)).FontSize(12).TextColor(t.TextMuted)
	ui.Textf(c, "%d 行 · %d 字节", tab.buf.LineCount(), tab.buf.Len()).FontSize(12).TextColor(t.TextMuted)
	if tab.readOnly {
		note := tab.note
		if note == "" {
			note = "以只读方式打开"
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Badge(c, "只读")
			ui.Text(c, note).FontSize(11).TextColor(t.TextMuted).Shrink(1)
		})
	}
}

func languageName(tab *tab) string {
	if l := tab.buf.Language(); l != nil && l.Name != "" {
		return l.Name
	}
	return "纯文本"
}

func (a *app) mainPane(c *ui.Context, t *ui.Theme, tab *tab) {
	ui.Column(c).Grow(1).FillWidth().MinWidth(0).Children(func() {
		switch {
		case tab.isMarkdown() && a.previewMode == 2:
			a.preview(c, tab)
		case tab.isMarkdown() && a.previewMode == 1:
			ui.Split(c, &a.prefs.SplitPercent, func() { a.editorPane(c, tab) }, func() { a.preview(c, tab) }).
				SplitReset(50).SplitGap(0).Grow(1).FillWidth()
		default:
			a.editorPane(c, tab)
		}
	})
}

func (a *app) editorPane(c *ui.Context, tab *tab) {
	editor.View(c, tab.ed).Grow(1).FillWidth().AutoFocus()
}

func (a *app) preview(c *ui.Context, tab *tab) {
	ui.Scroll(c).Grow(1).FillWidth().Padding(16, 26).Children(func() {
		markdown.View(c, tab.buf.String(), &a.md)
	})
}

func (a *app) statusBar(c *ui.Context, t *ui.Theme, tab *tab) {
	pos := tab.ed.CursorPos()
	ui.Row(c).Gap(14).Padding(4, 12).AlignItems(ui.Center).Background(t.Surface).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Textf(c, "行 %d，列 %d", pos.Line+1, pos.Col+1).FontSize(12).TextColor(t.TextMuted)
		enc := tab.enc
		if enc == "" {
			enc = doc.UTF8
		}
		ui.Text(c, enc.Name()).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, languageName(tab)).FontSize(12).TextColor(t.TextMuted)
		ui.Textf(c, "%d 行", tab.buf.LineCount()).FontSize(12).TextColor(t.TextMuted)
		if tab.readOnly {
			ui.Badge(c, "只读")
		}
		ui.Box(c).Grow(1)
		display := tab.path
		if display == "" {
			display = "未保存的草稿"
		}
		ui.Text(c, display).FontSize(12).TextColor(t.TextMuted).SingleLine().Tooltip(display)
	})
}

func (a *app) overlays(c *ui.Context, t *ui.Theme) {
	if a.confirm != nil {
		tab := a.confirm
		open := true
		ui.Modal(c, &open, func() {
			ui.Column(c).Width(440).Gap(10).Children(func() {
				ui.Text(c, "未保存的修改").FontSize(16).Bold()
				ui.Textf(c, "“%s”有尚未保存的修改。", tab.title()).TextColor(t.TextMuted)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						a.confirm = nil
					}
					if ui.Button(c, "不保存").Clicked() {
						a.closeTab(tab)
					}
					if ui.PrimaryButton(c, "保存并关闭").Clicked() {
						if tab.path == "" {
							go a.saveAsAndCloseFlow(tab)
							return
						}
						if err := a.saveTab(tab); err != nil {
							a.toast("保存失败：" + err.Error())
							return
						}
						a.closeTab(tab)
					}
				})
			})
		})
		if !open {
			a.confirm = nil
		}
	}

	if a.confirmQuit {
		open := true
		ui.Modal(c, &open, func() {
			ui.Column(c).Width(460).Gap(10).Children(func() {
				ui.Text(c, "有未保存的修改").FontSize(16).Bold()
				names := a.unsavedNames()
				desc := "以下文档尚未保存：" + strings.Join(names, "、")
				if len(names) > 4 {
					desc = fmt.Sprintf("有 %d 个文档尚未保存。", len(names))
				}
				ui.Text(c, desc+"\n「保存并退出」会写出已有路径的文件；未命名文档会作为草稿保留到下次启动。").TextColor(t.TextMuted)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						a.confirmQuit = false
					}
					if ui.Button(c, "暂不保存").Clicked() {
						a.confirmQuit = false
						a.quitNow()
					}
					if ui.PrimaryButton(c, "保存并退出").Clicked() {
						if a.saveAll() {
							a.confirmQuit = false
							a.quitNow()
						}
					}
				})
			})
		})
		if !open {
			a.confirmQuit = false
		}
	}

	if a.aiOpen {
		ui.Modal(c, &a.aiOpen, func() {
			ui.Column(c).Width(560).Gap(10).Children(func() {
				ui.Text(c, "AI 改写").FontSize(16).Bold()
				scope := "将改写整篇文档"
				if !a.aiWholeDoc {
					scope = fmt.Sprintf("将替换当前选区（%d 字节）", len(a.aiSelected))
				}
				ui.Text(c, scope).FontSize(12).TextColor(t.TextMuted)
				in := ui.TextInput(c, &a.aiInstruction).Placeholder("例如：润色这段文字，或翻译成英文").AutoFocus().Label("改写指令")
				if in.Submitted() {
					a.startAI()
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					switch {
					case a.aiBusy:
						if ui.Button(c, "停止生成").Clicked() {
							a.stopAI()
						}
					case strings.TrimSpace(a.aiResult) != "":
						if ui.PrimaryButton(c, a.applyLabel()).Clicked() {
							a.applyAI()
						}
						if ui.Button(c, "重新生成").Clicked() {
							a.startAI()
						}
					default:
						if ui.PrimaryButton(c, "生成").Clicked() {
							a.startAI()
						}
					}
					ui.Box(c).Grow(1)
					if ui.Button(c, "取消").Clicked() {
						a.stopAI()
						a.aiOpen = false
					}
				})
				if a.aiErr != "" {
					ui.Text(c, a.aiErr).FontSize(12).TextColor(t.Danger)
				}
				if a.aiBusy && a.aiResult == "" {
					ui.Text(c, "正在生成…").FontSize(12).TextColor(t.TextMuted)
				}
				if a.aiResult != "" {
					ui.Scroll(c).MinHeight(120).MaxHeight(260).Padding(12).Radius(8).
						Background(t.Surface).Border(1, t.Border).Children(func() {
						if a.aiBusy {
							markdown.Stream(c, a.aiResult, &a.md)
						} else {
							markdown.View(c, a.aiResult, &a.md)
						}
					})
				}
			})
		})
		if !a.aiOpen {
			a.stopAI()
		}
	}

	if a.settingsOpen {
		wasOpen := true
		ui.Modal(c, &a.settingsOpen, func() {
			ui.Column(c).Width(480).Gap(10).Children(func() {
				ui.Text(c, "设置").FontSize(16).Bold()
				ui.Text(c, "AI 服务（OpenAI 兼容接口或本地 Ollama）").FontSize(12).Bold().TextColor(t.TextMuted)
				ui.Text(c, "协议").FontSize(12).TextColor(t.TextMuted)
				ui.Select(c, &a.prefs.AI.Provider, []string{"openai", "ollama"}).Label("AI 协议")
				ui.Text(c, "接口地址").FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c, &a.prefs.AI.BaseURL).Placeholder("https://api.openai.com/v1（留空使用默认）").Label("接口地址")
				ui.Text(c, "API Key").FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c, &a.prefs.AI.APIKey).Password().Placeholder("sk-…（Ollama 可留空）").Label("API Key")
				ui.Text(c, "模型").FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c, &a.prefs.AI.Model).Placeholder("例如 gpt-4o-mini 或 qwen2.5:7b").Label("模型名称")
				ui.Text(c, "配置保存在用户配置目录的 Folio/settings.json，API Key 仅保存在本机。").FontSize(11).TextColor(t.TextMuted)
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ui.PrimaryButton(c, "完成").Clicked() {
						a.settingsOpen = false
						a.persist()
					}
				})
			})
		})
		if wasOpen && !a.settingsOpen {
			a.persist()
		}
	}

	if a.aboutOpen {
		ui.Modal(c, &a.aboutOpen, func() {
			ui.Column(c).Width(420).Gap(8).Children(func() {
				ui.Text(c, "Folio").FontSize(22).Bold()
				ui.Text(c, "v0.1.0 · 本地优先的 Markdown 与代码编辑器").TextColor(t.TextMuted)
				ui.Text(c, "基于 Go 与 MyGo 原生 UI 构建，Windows、macOS、Linux 共用一套代码。").TextColor(t.TextMuted)
				ui.Row(c).Justify(ui.End).Children(func() {
					if ui.PrimaryButton(c, "好的").Clicked() {
						a.aboutOpen = false
					}
				})
			})
		})
	}
}

func (a *app) applyLabel() string {
	if a.aiWholeDoc {
		return "替换全文"
	}
	return "替换选区"
}

func (a *app) quitNow() {
	a.forceQuit = true
	a.persist()
	if a.win != nil {
		a.win.Destroy()
	}
}
