# Folio 功能架构与实现建议

> 版本：v0.1.0 ｜ 目标：Windows / macOS / Linux 三端同一套 Go 代码 ｜ 参考：Huncrow、MyGo、Nomo 等开源项目

## 1. 三端支持重新评估

### 1.1 路线对比

| 路线 | 优点 | 主要问题 | 结论 |
| --- | --- | --- | --- |
| Electron / Tauri + Web 前端 | 渲染生态成熟，Markdown 组件多 | 内存与安装体积大；WebView 在 Win（WebView2）、macOS（WKWebView）、Linux（WebKitGTK）行为不一致，Linux 还常要额外运行时 | 不采用 |
| 纯 Go + MyGo 原生 UI | 单一语言、单一仓库；无 WebView、无 Node/Bun；同一套视图代码由 Metal / Direct3D 11 / OpenGL 渲染；启动快、体积小；编码、编辑器、Markdown、对话框、菜单跨平台能力一致 | 框架较新；打包与签名需分平台配置；Linux 字体回退与输入法需真机验证 | **采用** |
| Qt / GTK / 自研多套壳 | 可控 | 需要 C++/Rust 双栈或多套 UI，维护成本高 | 不采用 |

**评估结论**：Huncrow 已经用「Go + MyGo 原生 UI」把代码编辑器跑通到 Win / macOS / Linux 三端（含编码探测、大文件只读、会话草稿恢复、原生 Markdown 预览），证明这条路线在工程上可行。Folio 沿用同一底层（MyGo v0.11.1），把重心从「IDE」收窄到「Markdown / 文档优先」，用功能取舍换取更轻的复杂度。

### 1.2 平台差异与已落地的处理

| 关注点 | Windows | macOS | Linux | Folio 当前处理 |
| --- | --- | --- | --- | --- |
| 渲染 | Direct3D 11 | Metal | OpenGL | 由 MyGo 处理，无自写平台分支 |
| 快捷键 | Ctrl | Cmd | Ctrl | 菜单统一使用 `CmdOrCtrl+*` 加速器 |
| 菜单规范 | 文件/编辑/视图/窗口 | 需要应用菜单与系统编辑菜单 | 同 Windows | `RoleAppMenu`、`RoleEditMenu`、`RoleWindowMenu` 由框架按平台裁剪 |
| 路径 | 大小写不敏感 | 默认不敏感（APFS） | 区分大小写 | 同一判断 `samePath` 仅 Windows 用 `EqualFold`，Linux 严格比较 |
| 换行符 | CRLF 常见 | LF | LF | 编辑器 Buffer 记住每行原换行，`WriteTo` 原样写回；测试覆盖 CRLF |
| 文件选择/保存 | 原生对话框 | 原生对话框 | 原生对话框 | `mygo.Dialog.Open/Save`，并阻塞在独立 goroutine |
| 文件关联 | 注册表/安装器 | Info.plist | .desktop/MIME | `mygo.json` 的 `fileAssociations` + `App.OnOpenFile` |
| 打包 | 安装器/zip | .dmg，签名与公证 | .deb/.rpm/.tar.gz | `go tool mygo build -platform ...`；Linux 已填 `linux.maintainer` |
| 外部格式化工具 | PATH 查找 | PATH 查找（GUI 启动 PATH 较短，需提示安装路径） | PATH 查找 | 缺失时返回可读错误并跳过，不阻塞主流程 |

### 1.3 风险与缓解

1. **框架年轻**：MyGo API 仍会演进。缓解：核心逻辑（编码、格式化、AI、会话）全部放在 `internal/*`，零 UI 依赖、可独立测试；UI 层只做状态到视图的映射，未来替换壳层成本低。
2. **三端真机差异**：Windows 当前已验证编译；macOS/Linux 还需 CI 矩阵构建与冒烟。缓解：配置 `mygo.json` 三端打包参数，发布前在 GitHub Actions 分别跑 `go test ./...` + `go tool mygo build`（矩阵：windows/amd64、darwin/universal、linux/amd64）。
3. **签名/公证**：macOS 需 Developer ID，Windows 需代码证书。当前 `macos.signingIdentity` 为 `-`（临时签名），只适合本地开发；正式发布前替换并在 CI 注入密钥。
4. **中文字体与输入法**：Linux 无系统中文字体时需内置/声明回退字体；三端分别做中文输入法（微软拼音、macOS 输入法、fcitx5）冒烟测试。
5. **大文件与长文档**：编辑器按行虚拟化只画可见行；Markdown 预览整篇解析，超大文件（>2 MiB）后续应降级为纯文本编辑或分段预览。

## 2. 功能架构

### 2.1 分层

```
┌──────────────────────────── UI 壳层（仅 main 包）────────────────────────────┐
│ main.go   应用生命周期、原生菜单、窗口、关闭拦截、文件关联                  │
│ view.go   视图树：标签栏 / 工具栏 / 侧栏 / 编辑·分栏·预览 / 状态栏 / 弹窗   │
│ app.go    状态机：标签页、打开保存、格式化、AI 改写、会话与设置持久化       │
└──────────────────────────────────┬──────────────────────────────────────────┘
                                   │ 只依赖纯 Go 接口
┌──────────────────────────────────▼──────────────────────────────────────────┐
│ internal/doc      编码探测与回写、文件大小策略、原子写入                    │
│ internal/format   Go/JSON 内置格式化 + 外部工具；Markdown 代码块格式化     │
│ internal/ai       OpenAI 兼容 / Anthropic / Gemini / Ollama 流式客户端、提示词 │
│ internal/session  多标签会话、光标/滚动、未保存草稿 JSON 持久化            │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 2.2 一次编辑的数据流

```
打开文件
  └─ doc.Load(path)              ← 读字节，BOM / UTF-8 / 严格回环探测旧编码，按大小定只读
       └─ editor.NewBuffer(text) ← 记住每行原换行符；SetLanguage(LanguageFor(path))
            └─ editor.View(c, st)← 按行虚拟化绘制：语言高亮 + 行号 + 选区/多光标/折叠/查找
                 │ 用户输入
                 ▼
          Buffer（持久化文本树，可撤销）
                 ├─ 分栏/预览：markdown.View(c, buf.String(), &md) 实时渲染
                 ├─ 状态栏：CursorPos / LineCount / 语言 / 编码
                 └─ 保存：buf.WriteTo → doc.Save → Encode(原编码) → WriteAtomic
```

### 2.3 功能清单与对应实现

| 能力 | 实现位置 | 说明 |
| --- | --- | --- |
| 代码语法高亮 | `ui/editor`（MyGo 内置 Tokenizer） | 按扩展名自动选语言，流式逐行高亮，支持几百种语言；随窗口明暗主题切换 |
| 行号 | `editor.State.LineNumbers`（默认开启） | 可调相对/关闭、最小位数；折叠标记同栏 |
| 代码块语言标识 | `ui/markdown` 默认代码块 | 渲染时显示语言名与 Copy 按钮；代码块流式写入时按钮等待闭合 |
| 代码块复制 | Markdown 代码块内置 Copy；应用 `RoleEditMenu` 提供编辑/复制/粘贴 | 编辑器内右键菜单与编辑菜单均可复制 |
| 代码块格式化 | `internal/format.FormatFences` + 工具栏「格式化」 | 识别 ``` 与 ~~~ 围栏、跳过未知语言与无工具环境、无效语法保留原文并提示行号；正文与围栏行不动 |
| 代码文件格式化 | `format.Format`：`go/format`、`json.Indent` 内置；prettier / ruff / rustfmt / clang-format 按 PATH 调用 | 不会捆绑额外运行时；未安装工具给出可读提示 |
| 长行阅读 | `editor.State.SoftWrap` + Markdown `Options.WrapCode` | 工具栏「自动换行」开关，状态持久化 |
| 默认 Markdown | 新建/保存默认 `.md`；首个标签为中文欢迎文档 | 源码 / 分栏 / 预览三模式，用 `Segmented` 切换；分栏比例可拖拽并持久化 |
| 文本与代码文件 | 同一编辑器打开 txt 与常见源码文件，语言自动识别 | 文件筛选器提供 Markdown / 文本与代码 / 所有文件 |
| 多编码 | `internal/doc/encoding.go` | UTF-8、UTF-8 BOM、UTF-16 LE/BE、GB18030、Big5、Shift-JIS；无 BOM 时 UTF-8 优先，旧编码要求往返字节一致，避免乱码误判；保存按原编码写回 |
| 文件安全 | `internal/doc/file.go` | ≤2 MiB 全功能；2–20 MiB 关闭软装饰（当前策略接口）；>20 MiB 只读并提示；>256 MiB 拒绝；只读权限位检测；临时文件 + fsync + rename 原子替换 |
| 会话恢复 | `internal/session` + `app.persist/restoreSession` | 记录标签路径、光标、滚动位置与未保存草稿；损坏 JSON 自动回退为空；启动无标签时打开欢迎文档 |
| AI 改写 | `internal/ai` + `app.openAI/runAI/applyAI` | 优先改写选区，无选区则全文；四种流式协议：OpenAI 兼容 `/chat/completions`、Anthropic `/v1/messages`、Google Gemini `:streamGenerateContent?alt=sse` 均为 SSE；Ollama `/api/chat` 为 NDJSON；流式显示，可停止、重新生成、替换；自动剥掉仅包一层的外层代码围栏 |
| 界面与排版 | `view.go` | 标签栏 / 响应式 `Toolbar`（放不下的命令自动收进末尾溢出菜单）/ `Segmented` 视图切换 / 侧栏文档信息徽标 / 模态弹窗统一标题层级；主题在框架锌灰调色板上微调表面色与圆角，预览限制为 820 DIP 阅读栏宽 |
| 原生体验 | `main.go` 菜单、`view.go` 弹窗 | 未保存关闭确认（单标签与退出）、设置弹窗、关于弹窗、Toast 提示、侧栏文档信息、只读徽标 |

### 2.4 三端一致性清单

- 全部业务逻辑为纯 Go，不 import 平台相关包；唯一平台分支是 `samePath`（`runtime.GOOS == "windows"`）。
- 快捷键不在视图里硬编码 `Ctrl`，由原生菜单加速器 `CmdOrCtrl` 分发；工具栏按钮同步提供，触屏/键盘均可达。
- 配置文件写入用户配置目录 `Folio/settings.json`、`session.json`（由 `os.UserConfigDir` 解析到 `%AppData%`、`~/Library/Application Support`、`~/.config`），权限 0600。
- 文件关联读取 `mygo.json`，由 `mygo build` 注入各平台包；`App.OnOpenFile` 同时覆盖「启动参数带文件」与「已运行时系统再打开」。

## 3. 工程实现建议

### 3.1 线程与状态

- 视图只在主线程读 `app` 状态；所有后台结果通过 `Window.Update` 回主线程，再重绘。
- 所有可能阻塞的调用下沉到 goroutine：原生打开/保存对话框、AI 网络流、最近文档登记。
- 禁止把 `ui.Element` 存入 `app`；只保留 `editor.State`、`editor.Buffer`、`markdown.Options` 等跨帧状态。本仓库已按此约束实现，并通过 `go vet`。
- 领域包不依赖 UI：`doc` / `format` / `ai` / `session` 单独 `go test`，可用在 CLI、测试或未来 Web 同步端。

### 3.2 文件与编码

- 探测顺序：BOM（UTF-8/UTF-16LE/BE）→ 合法 UTF-8 且控制字符占比低 → 旧编码（含 GB2312 特征时优先 GB18030，否则 Big5/Shift-JIS 优先）→ 逐字节回环验证 → 兜底替换为 U+FFFD。集成了 Huncrow 同类做法，但保持实现可审计。
- 正文换行由编辑器 Buffer 维护，而不是保存时统一转换；原子写入沿用原文件权限位 `perm`；新文件 0644（配置文件 0600）。
- 建议下一版加入：外部修改冲突检测（读磁盘 mtime/hash，保存前对比）、自动保存（去抖 1–2 秒，写会话草稿或临时旁路文件）、回收站删除。

### 3.3 格式化策略

- 标准库优先（Go/JSON 零依赖、跨三端一致）；其他语言调用用户本机的格式化器，只在 PATH 中存在时可用，缺失不视为失败。
- 代码块级格式化只更新围栏内部正文，保留信息串（语言别名）与缩进；格式化的失败粒度是单个代码块，不会让整篇文档回滚。
- 建议：为 prettier 等工具解析项目局部 `node_modules/.bin`，并在设置里允许用户指定可执行文件路径。

### 3.4 AI 能力

- 协议层只依赖 `net/http`，三端无额外依赖；同一套 `RewriteMessages` 适配四种协议：OpenAI 兼容（Bearer + `/chat/completions`）、Anthropic（`x-api-key` + `anthropic-version` + 系统提示词独立字段）、Google Gemini（`x-goog-api-key` + `systemInstruction`，`alt=sse`）、Ollama（本地 `/api/chat` NDJSON）。流式回调通过 `update` 逐块合并。
- 设置弹窗按 `ai.Providers` 生成协议下拉，接口地址/Key/模型占位提示随协议切换；`ProviderByID` 是唯一数据源，新增协议只需扩展 `ai.go` 的分发与实现。
- 提示词把选区包在 `<TEXT>` 标签里，系统提示要求「只返回替换文本」；应用前再用 `ExtractReplacement` 清掉模型误加的单层围栏。
- 隐私：API Key 写在本地 `settings.json`（0600），不上传；后续建议改用 `mygo.Secrets` 存系统钥匙串。若面向团队，可增加「发送前脱敏/仅发送选区」开关。
- 后续可加：对话式侧栏、对选中代码解释/生成测试、按标题流式生成整篇文档（复用 `markdown.Stream`）。

### 3.5 测试策略

- 核心层单元测试：编码 BOM/旧编码/兜底/往返、文件阈值/原子写/只读、Go & JSON 格式化与围栏格式化、OpenAI/Anthropic/Gemini/Ollama 四协议流式（httptest）、协议清单与分发覆盖、错误模型、提示词与围栏清洗、会话读写与损坏回退。
- 视图层用 `ui.NewTester` 无窗口跑真实视图：欢迎文档预览、打开 Markdown 分栏编辑与保存、工具栏格式化 Go 文件并落盘、Markdown 代码块格式化、未保存关闭三选一、AI 弹窗流式结果替换选区、GB18030 + CRLF 保存往返、设置与会话恢复。
- 运行：`go test ./...`（当前 5 个包全部通过）。建议发布前增加三端冒烟脚本：启动 → 打开文件 → 格式化 → 保存 → 退出。

### 3.6 构建与分发

```sh
go test ./...
go tool mygo dev                                   # 本机开发，热重载
go tool mygo build -platform windows/amd64          # 其余：darwin/universal、linux/amd64
go tool mygo build -platform windows/amd64,darwin/universal,linux/amd64
```

- `mygo.json` 已声明应用名、标识、版本、三端输出到 `build/`、md/markdown/txt 文件关联、macOS 本地临时签名与 Linux maintainer。
- 发布前清单：替换 macOS 正式签名/公证与 Windows 证书；生成 1024×1024 图标（已有占位）；准备三端 README/更新日志；开启 `updates.github` 后再接自动更新。

## 4. 多格式内容路线（需求 2）

v0.1 已覆盖：Markdown（CommonMark + GFM 表格/任务/删除线/自动链接/脚注/数学，代码块高亮）、纯文本、常见源码文件，以及多编码自动识别与往返保存。常见办公格式导入/导出建议分两期实现，坚持纯 Go、不捆绑运行时的原则：

| 能力 | 方案 | 说明 |
| --- | --- | --- |
| HTML → Markdown | `golang.org/x/net/html` 解析 DOM，映射 h1–h6、列表、表格、代码块、图片、链接 | 纯 Go，适合网页剪藏；也作为富文本粘贴入口 |
| DOCX → Markdown | `archive/zip` + `encoding/xml` 读取 `word/document.xml`、样式与编号；图片解包到同名 `assets/` | 不依赖 Word/LibreOffice；标题、列表、粗斜体、表格、代码块可覆盖 90% 场景 |
| PDF 导入 | 优先纯 Go 文本抽取；扫描件定位为「附件预览」而非解析 | 只保证文本可复制，不承诺版式还原 |
| Markdown 导出 | 内置 HTML 渲染（复用 Markdown 解析器）→ 浏览器/系统打印为 PDF | 三端一致；代码高亮样式内联 |
| DOCX / PNG 长图导出 | 纯 Go 写 OOXML 或渲染位图 | 对齐 Nomo 的导出体验，放入 v0.3 路线 |

**设计原则**：导入得到一份新的 Markdown 文档而不是隐藏的私有格式；原始文件保留只读引用，方便溯源；导入失败逐项报错并可部分成功。

建议参考 Nomo 的「同一份文档、同一份撤销历史」思路：未来 WYSIWYG 模式也接入现有 `editor.Buffer`，与源码/预览共享撤销栈；文档大纲、全文搜索（含未保存草稿）、排版主题（字体、断行、悬挂标点）作为第二优先级。

## 5. 目录结构

```
folio/
├── main.go                 应用入口、菜单、窗口与生命周期
├── view.go                 视图树与全部弹窗（纯视图代码）
├── app.go                  应用状态、标签页、文件 IO、格式化、AI、持久化
├── welcome.go              首次启动的 Markdown 欢迎文档
├── app_test.go             ui.NewTester 视图测试 + 持久化/编码/AI 集成测试
├── internal/
│   ├── doc/                编码探测与转换、大小策略、原子写入（+ 测试）
│   ├── format/             Go/JSON/外部工具、Markdown 代码块格式化（+ 测试）
│   ├── ai/                 OpenAI 兼容 / Anthropic / Gemini / Ollama 流式客户端与提示词（+ 测试）
│   └── session/            会话与草稿存储（+ 测试）
├── mygo.json               三端打包、文件关联、标识与版本
├── resources/icon.png      应用图标
└── docs/architecture.md    本文件
```

## 6. 与参考项目的关系

| 项目 | 吸收的经验 | 在 Folio 中的落点 |
| --- | --- | --- |
| Huncrow（Go + MyGo） | 纯 Go 原生三端架构；多编码探测与回写；大文件分级保护（2 / 20 / 256 MiB）；会话恢复含未保存草稿；原生分栏 Markdown 预览与高亮代码块；胶囊式标签与侧栏布局 | `internal/doc`、`internal/session`、`app.go` 会话策略、`view.go` 分栏与标签栏 |
| MyGo 框架 | 原生 UI 视图模型、`ui/editor`（Zed 风格虚拟化编辑器：行号/高亮/多光标/查找/诊断）、`ui/markdown`（流式 Markdown + 高亮代码块 + Copy）、原生对话框/菜单 | 几乎全部 UI 与编辑器/预览能力 |
| Nomo（Rust + GPUI） | 源码 / 分栏 / 所见即所得共享同一文档与撤销；文档大纲与全文搜索；排版主题与导出（PDF/HTML/Word/PNG）；WebDAV 同步 | 已落地共享 Buffer 与三模式；大纲、搜索、导出与同步列为后续路线 |
| markmira / wengzhouvela / textus / files.md 等文档与文件类项目 | 「本地文件即文档、无私有数据库」的产品取向；简洁阅读排版与以文件为中心的组织方式 | 没有引入隐藏工程格式；文档即 `.md`/文本文件，设置只用两个 JSON 文件 |

## 7. 当前状态与下一步

**已交付**：可编译运行的 Windows/macOS/Linux 三端应用；`go vet ./...`、`go test ./...` 全部通过；`go tool mygo build` 生成 Windows 产物（16 MB）；`.github/workflows/build.yml` 三端 CI 矩阵（windows-amd64 / darwin-universal / linux-amd64，各跑 vet → test → build 并上传产物）已首推成功；AI 改写支持 OpenAI 兼容、Anthropic、Google Gemini 与本地 Ollama 四种流式协议；界面已完成设计系统重做（响应式工具栏、分段视图切换、统一弹窗层级、阅读栏限宽）。

**下一迭代优先项**：

1. 真机冒烟（中文输入法、字体回退、窗口缩放）；补齐 macOS 签名/公证与 Windows 安装器安装流程。
2. 外部修改冲突提示与去抖自动保存；清理遗留 `build/` 产物（`.gitignore`）。
3. 文档大纲、全文搜索（Open 文件范围内）与最近文件列表。
4. HTML/DOCX 导入与 HTML/PDF 导出（第 4 节方案）。
5. 主题/字体设置面板与代码块复制/格式化提示的细节打磨；AI Key 迁移到系统钥匙串。

> 注：本地环境为 Windows，已验证 Windows 编译与全部自动化测试；macOS 与 Linux 由 GitHub Actions 矩阵完成 vet/test/构建，真机交互（输入法、字体、DPI）仍建议发布前人工冒烟。
