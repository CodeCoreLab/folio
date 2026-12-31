# Folio 产品方案：体验优先的文档 / 笔记工作台

> 版本：v0.2 ｜ 平台：Windows / macOS / Linux ｜ 许可：MIT ｜ 路线：Fork Textus（MIT）二次开发

## 0. 结论

- **不再自研编辑器与界面壳。** 主线改为在 [Textus](https://github.com/CatVinci-Studio/Textus)（MIT，Tauri 2 + Rust + React + Milkdown/CodeMirror 6）上做二次开发，Folio 的增量集中在代码块工具链、格式互通、编码与中文写作细节。
- **体验优先，轻量不再是卖点。** 安装包体积、内存占用、部署成本不作为方案约束；评估与验收围绕界面响应、操作路径、视觉一致性、反馈及时性、易用性与整体质感。
- **只用宽松许可。** 底座与新增依赖限定 MIT / Apache-2.0 / BSD；排除 GPL / AGPL 项目作为代码来源（Huncrow、Nomo 等只借鉴设计）。
- **现有 Go + MyGo 原型降级为规格参考。** `internal/*` 的行为与测试用例保留为迁移规格，不再在其上追加 UI 功能。

## 1. 体验目标

| 维度 | 要求 | 验收方式 |
| --- | --- | --- |
| 界面响应 | 输入无可感延迟（P99 ≤ 16ms）；滚动跟手 60fps；模式切换 ≤ 100ms；1MB 文档首屏 ≤ 200ms；命令面板 ≤ 100ms 出结果 | 真机录屏 + Playwright 帧耗时基准 |
| 操作路径 | 高频动作 ≤ 2 步：打开文件夹、切模式、复制代码块、格式化、导出；命令面板、`/` 插入、快捷键三条通道指向同一命令表 | 任务走查（新用户 5 分钟内完成写作→插入代码→格式化→导出） |
| 视觉一致性 | 颜色、间距、圆角、字重、动效全部来自同一套设计 token；代码块、表格、公式、弹窗、设置使用同一视觉语言；明暗切换与系统同步且无闪烁 | 设计走查 + 截图对比（明 / 暗） |
| 反馈及时性 | 保存状态 ≤ 100ms 反馈；复制 / 格式化 / 导出即时给出成功、进度或可定位的错误；AI 输出为建议态，逐句接受；破坏性操作均可撤销 | 交互清单逐项手测 |
| 易用性 | 首次启动 3 步内可开始写；无需账号；设置可搜索；错误提示必须包含下一步动作 | 首次使用测试 + 文案审查 |
| 整体质感 | CJK 排版（字体回退、标点挤压与悬挂、行宽、断行）到位；代码块等宽字体与对比度达标；动效克制、不打断输入 | 排版样本页评审 |

## 2. 底座评估（仅 MIT / 宽松许可）

| 候选 | 许可 | 技术栈 | 体验成熟度 | 二次开发成本 | 结论 |
| --- | --- | --- | --- | --- | --- |
| **Fork Textus** | MIT（名称与羽毛 logo 另有商标说明） | Tauri 2 + Rust + React 19 / TypeScript + Milkdown(ProseMirror) / CodeMirror 6 | 高：v1.5.3（2026-12-30）活跃；所见即所得 / 源码 / 分栏；代码块语言选择、复制、全选、行号；AI 建议态与逐句接受；插件 API；10 种界面语言含中文；三端桌面 | 中：品牌化改名换标；学习 TS/Rust 代码库；补格式化、编码与导出 | **采用** |
| Fork MarkText | MIT | Electron + Vue | 中：成熟稳定但界面较旧，AI / 插件生态弱 | 中低：JS 栈易上手，但体验起点低 | 备选（仅当 Textus 上游出现阻塞问题时） |
| Wails + CodeMirror 自建 | MIT | Go + Web 前端 | 需自研界面与编辑器整合，违背「不自研」 | 高 | 不采用（兜底） |
| 继续 MyGo 原生 | MIT | Go + MyGo | 控件、文案、交互需长期补齐，体验风险高 | 高 | 停止作为主线 |
| Huncrow / Nomo / Zettlr / Joplin / Logseq 等 | AGPL / GPL | — | — | — | 排除，仅借鉴设计，不拷贝代码 |

Markmira 公开仓库仅有发行物、未声明源码与许可证，只作为产品形态参考。

## 3. 功能架构

### 3.1 直接继承 Textus 的能力（不重写）

- 编辑：所见即所得（Milkdown / ProseMirror）与源码 / 双栏模式共享同一文档与撤销栈；禅模式、打字机模式；表格、任务列表、脚注、LaTeX、Mermaid。
- 代码块：语言标识选择器、复制、全选、行号开关（`src/editor/code/`）。
- 工作区：打开本地文件夹、多标签、文件搜索、文档大纲、命令面板、起始页、最近打开。
- AI：多 provider（OpenAI 兼容、Anthropic、Gemini、DeepSeek、Kimi、Qwen、Ollama 等）；续写按 Tab 接受；批注与修订建议逐句采纳；MCP / Claude Code / Codex 接入。
- 插件与主题：公开插件 API；Typora 主题、Obsidian 库、Notion 导入；界面语言 10 种（含简体中文）。
- 文件与导出：UTF-8 / UTF-16LE / UTF-16BE / GB18030 / GBK 严格往返；原生 PDF / HTML 导出；Word / ODT 等经本机 Pandoc（检测、不打包）。

### 3.2 Folio 增量功能

| 模块 | 需求 | 实现落点 | 体验要点 |
| --- | --- | --- | --- |
| 代码块格式化 | 对围栏内正文按语言格式化 | 新增 `src-tauri/crates/format` + 命令绑定 + 代码块工具条按钮 / `Shift+Alt+F` | 只替换围栏正文，保留 info string 与缩进；失败只提示行号、不改文档；整次操作一次撤销；保持光标与滚动位置 |
| 代码块细节打磨 | 行号、复制、语言标识更易发现 | `code-block-language-view.ts`、`code-line-numbers-plugin.ts`、`code-language-picker.tsx` | 悬停 / 聚焦显示工具条；复制成功 300ms 内变为勾选并 toast；语言列表可搜索；行号开关全局记忆 |
| 多编码与行尾 | 补 Big5 / Shift-JIS / EUC-KR；状态栏切换 CRLF / LF / CR | `src-tauri/crates/files/src/text_encoding.rs`、`EncodingBadge.tsx` | 编码 / 行尾徽标可点切换并提示影响；保存前严格往返校验，不静默替换字符 |
| 格式导入导出 | DOCX / HTML / ODT / PDF 文本导入；DOCX / HTML / PDF / PNG 导出 | 复用 `crates/files` 的 DOCX 抽取；新增纯 Rust OOXML 写出（docx-rs，MIT） | 导入结果始终是普通 `.md`，不产生私有格式；导出前预览；不强制依赖 GPL 的 Pandoc |
| 文件安全与恢复 | 原子写、外部修改冲突、崩溃草稿恢复 | 复用 / 扩展 `crates/files`、会话存储 | 冲突用文档顶部行内提示条（重载 / 保留 / 对比），不弹模态打断；崩溃后自动恢复草稿 |
| 中文写作体验 | 输入法、CJK 断行、标点、字数与章节大纲 | 编辑器与主题层 | 三端输入法候选框与组合串验证；全角标点、标点悬挂；大纲与字数实时更新 |
| 主题与外观 | 统一 token、Typora 主题、VS Code 代码块主题、字体与行宽设置 | `src/ui/theme`、`appearance-tables.json` | 设置改动实时预览；明暗切换无闪烁；代码块独立语法主题 |
| 官方插件 | Git、格式化、同步、模板 | 插件 API | 按需启用，不增加默认界面复杂度 |

### 3.3 分层

```
┌──────────────────── React 外壳层（src/shell）────────────────────┐
│ 窗口与标签 · 命令面板 · 起始页 · 禅模式 · 设置 · 通知与 toast     │
├──────────────────── 编辑层（src/editor）─────────────────────────┤
│ Milkdown / ProseMirror 所见即所得 · CodeMirror 源码 / 双栏        │
│ 代码块视图（语言 / 行号 / 复制 / 格式化）· 查找 · 表格 · 公式 · 图 │
├──────────────────── 面板层（src/panels）─────────────────────────┤
│ 文件与搜索 · 导出 · AI · 插件 · 设置                              │
└──────────────────────────────┬────────────────────────────────────┘
                               │ Tauri commands / bindings
┌──────────────────── Rust 后端（src-tauri）────────────────────────┐
│ files：编码探测与回写、原子写、冲突检测、DOCX 抽取                │
│ format（新增）：gofmt / prettier / ruff / rustfmt / clang-format   │
│ export：原生 PDF / HTML、纯 Rust DOCX、可选 Pandoc 增强            │
│ ai / aicompat · plugins · settings · 菜单与文件关联               │
└───────────────────────────────────────────────────────────────────┘
```

### 3.4 关键交互规范

- **代码块**：悬停或键盘聚焦时显示工具条——语言标识、行号、复制、全选、格式化。点击语言弹出可搜索列表；格式化时按钮显示进度，完成后 toast 提示并保持选区；失败时定位到具体行并说明原因。
- **模式切换**：分段控件或命令面板切换源码 / 分栏 / 预览，切换后保留光标与滚动位置。
- **命令与菜单**：菜单栏、工具栏、命令面板、快捷键共用一份命令表（Textus `src/platform/commands/commands.json` 模式），禁止出现两套文案或两套行为。
- **AI**：默认以建议态叠加显示，逐句接受或拒绝；续写灰字按 Tab 接受；整次采纳可一次撤销；流式输出可随时停止。
- **保存与错误**：标题栏显示未保存圆点与最近保存时间；错误提示给出可执行按钮（重试、打开设置、定位行）；破坏性操作确认且优先提供撤销。
- **视觉 token**：4px 间距基线；圆角 6px（控件）/ 10px（面板）；zinc 中性色 + 单一强调色；动效 120–180ms ease-out，并尊重系统「减少动态效果」。
- **排版**：正文阅读栏宽 760–820px、行高 1.7、CJK 字体栈优先；代码块等宽字体（如 JetBrains Mono）、行高 1.6、明暗各一套语法主题。

## 4. 工程实现建议

### 4.1 Fork 与品牌化

- Fork 后保留 `upstream` 远程，Folio 改动优先放在新目录、插件或配置中，核心文件改动集中且可单独 cherry-pick，便于跟进上游版本。
- 按 Textus `TRADEMARKS.md`：MIT 只覆盖代码，不覆盖「Textus」名称与羽毛 logo。Folio 必须改 `productName`、应用标识、图标与关于页，并保留 MIT 许可与「based on Textus」来源说明。
- 依赖约束：新增 Rust crate 与 npm 包须为 MIT / Apache-2.0 / BSD；Pandoc 仅作为本机可选检测项，不打包分发。

### 4.2 关键扩展点

- **代码格式化**：Rust 侧 `crates/format` 接收「语言 + 代码 + 缩进」，返回格式化文本或带行号错误；前端只替换围栏内部正文。Go 用 `gofmt`、JS/TS/CSS/JSON/HTML 用 `prettier`、Python 用 `ruff format`、Rust 用 `rustfmt`、C/C++ 用 `clang-format`；工具缺失时给出安装引导而不是失败弹窗。
- **编码与行尾**：扩展 `TextEncoding` 枚举与探测顺序（BOM → UTF-8 → GB18030 / GBK → Big5 → Shift-JIS → EUC-KR），每个候选都必须严格往返一致才采用；行尾独立于编码保存，状态栏可切换。
- **导出**：保留原生 PDF / HTML；DOCX 用纯 Rust 写出 OOXML（标题、列表、表格、代码块含高亮与行号、图片）；Pandoc 作为可选增强，界面不因未安装 Pandoc 而阻塞主路径。
- **迁移规格**：现有 Go 原型的编码探测顺序、格式化边界、四种 AI 协议与会话 JSON 结构、以及 `internal/*` 测试用例，作为 Rust / TS 实现的对照规格。

### 4.3 测试与发布

- 单元测试：Rust（编码往返、围栏格式化、DOCX 写出）、Vitest（编辑器、命令表、设置）。
- 端到端：沿用 Textus 的 Playwright 体系，覆盖「打开文件夹 → 中文输入 → 插入代码块 → 语言 / 行号 / 复制 / 格式化 → 保存 → 重开恢复 → 导出」。
- 三端冒烟：Windows（微软拼音、WebView2）、macOS（系统输入法、WKWebView）、Linux（fcitx5、WebKitGTK）；发布前补 Windows 签名与 macOS 公证。
- CI：GitHub Actions 矩阵（windows / macOS / Linux）执行类型检查、Rust 测试、前端测试与 Tauri 构建，并上传安装产物。

## 5. 路线图（体验优先）

1. **P0 底座接管**：fork Textus、完成品牌化（名称 / 图标 / 标识 / 关于页）、三端 CI 构建通过、中文菜单与文案全量核查、三端启动与保存冒烟。
2. **P1 代码与格式**：代码块格式化、行号 / 复制 / 语言选择打磨、Big5 / Shift-JIS / EUC-KR 与行尾切换、纯 Rust DOCX 导出。
3. **P2 体验打磨**：统一设计 token、命令表与快捷键一致性、保存 / 错误 / 空状态反馈、主题与字体设置、首次启动引导。
4. **P3 生态扩展**：官方插件（Git、格式化、同步、模板）、中文写作增强、AI 技能包。

## 6. 参考项目与许可

| 项目 | 许可 | 在方案中的角色 |
| --- | --- | --- |
| Textus | MIT（名称与 logo 受商标约束） | 底座，直接 fork |
| MarkText | MIT | 备选底座；成熟 Markdown 交互参考 |
| files.md | MIT | 聊天式速记入口的交互参考 |
| WengzhouVela | MIT | 章节 / 工作区组织与导出流程参考 |
| MyGo | MIT | 现有 Go 原型的框架 |
| Markmira | 未公开源码与许可 | 仅产品形态参考 |
| Huncrow | AGPL-3.0 | 仅设计参考（编码探测、大文件阈值、会话恢复） |
| Nomo | AGPL-3.0-or-later | 仅设计参考（排版、导出体验） |

## 7. 当前仓库状态与切换说明

- 现有 Go + MyGo 原型 v0.1.0 已跑通：多编码探测与回写、Go / JSON / 围栏格式化、四种 AI 流式协议、会话恢复、三端 CI；`main.go` 已接入 `zh-Hans` 语言包修复原生菜单英文，`go vet` / `go test` 通过，`Folio.exe` 已构建。
- 按本方案，产品主线迁移到 Textus fork；现有仓库保留为原型与行为规格参考（建议打 `legacy-go` 标签），不再继续扩展 MyGo 界面。
