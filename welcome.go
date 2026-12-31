package main

// welcomeText is the document a fresh install opens. It is written in
// Markdown so the preview shows the editor's strengths on the first launch.
const welcomeText = `# 欢迎使用 Folio

Folio 是一个以 **Markdown 为中心**的本地文档与代码编辑器：启动即用、不依赖浏览器运行时，支持 Windows、macOS 与 Linux。

## 先试这几件事

- 点击工具栏的「分栏」或「预览」，右侧会实时渲染这份 Markdown。
- 点击「格式化」：Go、JSON 使用内置格式化器；其他语言调用本机已有的 prettier / ruff / rustfmt / clang-format。
- 选中一段文字，点击「AI 改写」，在设置里填入 OpenAI 兼容接口或 Ollama 的模型即可使用。
- 按 Ctrl+S 保存；关闭未保存的标签页时会先询问。

## 代码块

代码块带语言标识、行号、语法高亮和一键复制按钮，长行可自动换行。

~~~go
package main

import "fmt"

func main() {
	for i := 0; i < 3; i++ {
		fmt.Println("hello, folio", i)
	}
}
~~~

~~~json
{"name":"folio","formats":["markdown","txt","code"],"crossPlatform":true}
~~~

## 多编码与安全写入

打开文件时自动识别 UTF-8、UTF-8 BOM、UTF-16、GB18030、Big5 与 Shift-JIS，保存时按原编码写回；所有保存都是「临时文件 → 刷盘 → 原子替换」，崩溃不会留下半份文件。

> 超过 20 MiB 的文件以只读方式打开，避免卡顿，也避免误存。

## 快捷操作

| 操作 | 快捷键 |
| --- | --- |
| 新建标签页 | Ctrl/Cmd + N |
| 打开文件 | Ctrl/Cmd + O |
| 保存 | Ctrl/Cmd + S |
| 另存为 | Ctrl/Cmd + Shift + S |
| 格式化 | Shift + Alt + F |
| AI 改写 | Ctrl/Cmd + K |
| 切换侧栏 | Ctrl/Cmd + B |

- [ ] 打开一个本地 Markdown 文件试试
- [x] 阅读这份入门文档
`
