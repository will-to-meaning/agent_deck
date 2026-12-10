# AgentDeck

一个用 Go 编写的终端 TUI 工具，集中浏览和管理本机编程助手的数据：项目、会话记录、用量和记忆文件。目前支持 **Claude Code** 和 **Codex**，在主菜单按 `F1` 切换。可以直接在指定目录中启动对应的助手，或续接已有会话。

> 本项目原名 Claude Manager。

```
┌──────────────────────────────────────────────┐
│            AgentDeck · Claude Code          │
│                    v1.0.0                    │
├──────────────────────────────────────────────┤
│                                              │
│             ⠙ Overview                       │
│               Projects                       │
│               Sessions                       │
│               Memory                         │
│               Guide                          │
│               Settings                       │
│                                              │
├──────────────────────────────────────────────┤
│      View session, memory and project status │
├──────────────────────────────────────────────┤
│ ↑↓/jk: Navigate  Enter: Select  F1: Claude/… │
└──────────────────────────────────────────────┘
```

## 功能

- **两种数据来源** — Claude Code（`~/.claude`）与 Codex（`~/.codex`），按 `F1` 切换，选择会保存
- **总览** — 项目数、会话数、总占用空间、活跃会话与最近会话
- **项目** — 按最后活动时间列出项目，显示每个项目的 token 用量；打开时可以新建会话或续接已有会话
- **内置对话（预览）** — Codex 和 Claude Code 都可在项目页按 `Enter` 打开内置对话，也可以按 `F2` 打开原版 CLI。对话输入框用 `Enter` 换行，`Ctrl+Enter` 发送整条消息。按 `Shift+Tab` 切换当前窗格的下一轮工作模式，标题会显示模式。按 `Tab` 跳到待填写的表单，用 ↑ / ↓ 选择、`Enter` 确认，多选题用空格勾选。按 `F3` 折叠或展开 token 图，按 `Ctrl+C` 或 `F9` 中断当前窗格的任务
- **大段粘贴** — 可用终端粘贴快捷键整块粘贴文本。长草稿收起为首尾和字符数预览，按左方向键可展开编辑，发送时保留完整内容
- **对话与工具** — 用户消息靠右，Agent 消息靠左。右键消息气泡或拖选文字后，可以「复制」或「追问」。追问在草稿旁附上消息 ID 引用，可点 `×` 取消；选中文字后也可以按 `Ctrl+C` 复制。从 `F1 → 聊天界面` 调整气泡样式、显示时间、发送键和动效，也可以在此开启当前窗格的「显示细节」。按 `F2` 展开或收起工具输出
- **工作区（预览）** — 在两种 Agent 的「会话」页按 `F4` 打开当前会话，也可先按空格多选再批量打开。`F5` 选目录新建会话。工作区默认分屏，窗口新增与关闭有双线开合动画。工作区 `F1` →「打开会话」可跳回当前窗格对应的会话列表；主题可上下预览、回车保存，返回时恢复原主题。`Ctrl+方向键` 或 `F4` / `F5` 切换焦点，`F6` 切换布局，`F7` 关闭空闲窗口，`F9` 中断或继续当前任务
- **主窗格布局** — `F8` 在聚焦分屏、总览和主窗格之间循环。主窗格位于右侧，其余会话等分左侧。按住 `Ctrl`，上和左切换上一个，下和右切换下一个
- **退出工作区** — 所有任务空闲时，工作区 `F1` →「关闭 Deck」会依次关闭窗口后退出 Deck。从主菜单退出且仍有任务运行时，弹窗会引导回工作区停止任务
- **恢复工作区** — 退出时将打开的项目、会话和窗口布局保存到 `~/.agentdeck/workspace.json`。「关闭 Deck」会保存关窗前的布局。下次启动可在主菜单选择「打开上次工作区」
- **操作审批** — 在选中的窗格按 `F1` →「自动同意操作」，选择「开」并按 `Enter` 确认后，可自动同意该窗格的单次命令和文件操作审批。开关默认关闭，当前等待的同类审批也会处理。问卷、网络授权和扩大权限范围的请求仍按各自的审批流程处理
- **工作区动效** — 深色分层、焦点扫光和空工作区星点由 [Terminal Visuals](https://github.com/will-to-meaning/terminal_visuals) 提供。在工作区按 `Alt+M` 切换动效
- **开启新项目** — 内置 Miller Columns 风格目录选择器，选好目录后在新终端窗口启动助手
- **会话** — 浏览所有会话，支持关键字搜索、按时间过滤、查看对话详情、删除或归档
- **记忆** — Claude Code 汇总全局和各项目的 `CLAUDE.md` 与 `MEMORY.md`；Codex 汇总 `~/.codex` 和各项目根目录的 `AGENTS.md`
- **指南** — Claude Code 模式介绍记忆系统，Codex 模式介绍 `AGENTS.md` 指令与本地会话文件
- **设置** — AgentDeck 自身的显示选项；Claude Code 的 `settings.json` 常用项可直接修改（多选项用轮盘选择）；Codex 提供打开 `config.toml` 的入口
- **动画** — 菜单 spinner、进出页面的横线转场、删除时的射线清除
- **中英双语** — 按 `T` 随时切换，语言会保存到配置文件

## 环境要求

- Go 1.25.5 或更高（`go.mod` 中声明）
- 至少运行过一次 Claude Code 或 Codex（存在 `~/.claude` 或 `~/.codex`，二者有其一即可）
- 支持 UTF-8 与 Unicode 的终端；Windows 推荐 Windows Terminal
- 目录选择器要求终端宽度至少 60 列，其余视图建议 100x24 以上

## 构建与运行

```bash
# 使用 Makefile（推荐）
make build          # 产物：build/deck(.exe)
make run            # 构建并运行
make test           # 运行全部测试
make clean          # 清理构建产物

# 或者直接使用 go
go build -o build/deck.exe ./cmd/deck
./build/deck.exe
```

Windows 下也可以直接双击 `run.bat`。

## 版本号

根目录 [VERSION](VERSION) 保存发布版本，格式为 `x.y.z`。构建时会将它嵌入二进制，主菜单和工作区显示为 `v1.0.0`。本仓库的服务端和客户端共用同一版本来源。

每个版本应对应一项能在更新日志中说明的交付成果。同一功能从首次实现、预览测试到发布前验收，始终沿用同一个目标版本。根据反馈调整布局、修正交互或重新打包时，在 [CHANGELOG.md](CHANGELOG.md) 的同一版本下整理最终效果。版本发布后保留原有记录，后续独立交付的修复按下表升级。

| 变更类型 | 判断依据 | 升级规则 | 示例 |
|---|---|---|---|
| 大提案 | `openspec/specs/` 新增能力目录，或整体更换存储引擎、协议、数据格式等基础组件 | `x + 1`，`y`、`z` 归零 | `1.4.2 → 2.0.0` |
| 小提案 | 只修改已有能力的需求 | `y + 1`，`z` 归零 | `2.0.0 → 2.1.0` |
| 修复或优化 | 规格保持原样 | `z + 1` | `2.1.0 → 2.1.1` |

提案的 `## Version` 写明升级级别和目标版本。任务清单分别列出更新 `VERSION` 和补写 `CHANGELOG.md` 两项，两份文件随实现一起提交。

## 快捷键

### 主菜单

| 按键 | 作用 |
|---|---|
| `↑` / `↓` / `k` / `j` | 移动选择（同时切换 spinner 动画） |
| `Enter` | 进入选中的视图 |
| `F1` | 切换 Claude Code / Codex |
| `T` | 切换中英文 |
| `Q` / `ESC` / `Ctrl+C` | 退出程序 |

### 各视图

| 视图 | 按键 |
|---|---|
| 总览 | `R` 刷新，`ESC` 返回，`Q` 退出 |
| 项目 | `↑↓/jk` 移动，`Enter` 打开，`d` 删除（确认），`D` 直接删除，`R` 刷新，`ESC` 返回，`Q` 退出 |
| 会话列表 | `↑↓/jk` 移动，`Enter` 查看详情，`d` 删除（确认），`D` 直接删除，`A` 归档，`/` 搜索，`F` 切换过滤（全部/今天/本周/本月），`ESC` 返回 |
| 会话详情 | `↑↓/jk` 滚动，`PgUp`/`PgDn` 翻页，`ESC` 返回列表 |
| 记忆 | `↑↓/jk` 移动，`R` 刷新，`ESC` 返回 |
| 指南 | `↑↓/jk` 滚动，`ESC` 返回 |
| 设置 | `↑↓/jk` 选择，`Enter` 修改或打开，`x` 清除，`R` 重新加载，`T` 切换语言，`ESC` 返回 |

Codex 模式下的删除和归档通过 `codex delete` / `codex archive` 完成，Codex 自己的索引会同步更新。

### 目录选择器

| 按键 | 作用 |
|---|---|
| `←` / `h` | 返回上一级 |
| `→` / `l` | 进入选中的目录 |
| `↑` / `↓` / `k` / `j` | 在当前列中移动 |
| `Enter` | 确认当前目录 |
| `ESC` / `Q` | 取消并返回项目列表 |

确认对话框只有两个选项（`是，打开` / `否，重新选择`），用 `↑↓/jk` 选择后按 `Enter` 确认；`ESC` 直接放弃整个流程返回项目列表。这里刻意不提供 `Y`/`N` 快捷键，避免误按。详见 [docs/confirmation-design.md](docs/confirmation-design.md)。

## 配置

配置文件位于 `~/.agentdeck/config.json`（Windows 为 `C:\Users\<用户名>\.agentdeck\config.json`）。首次运行时，如果存在旧版的 `~/.claude-manager/config.json`，会自动复制过来；旧文件保留不动。

```json
{
  "version": "1.0",
  "language": "en",
  "claudeDir": "C:\\Users\\<用户名>\\.claude",
  "codexDir": "C:\\Users\\<用户名>\\.codex",
  "source": "claude",
  "display": {
    "dateFormat": "relative",
    "sizeUnit": "auto",
    "itemsPerPage": 20
  }
}
```

| 字段 | 说明 |
|---|---|
| `language` | `en` 或 `zh`，可在设置页或按 `T` 修改 |
| `claudeDir` | Claude Code 数据目录 |
| `codexDir` | Codex 数据目录，默认取 `CODEX_HOME`，没有则为 `~/.codex` |
| `source` | 当前数据来源，`claude` 或 `codex`，按 `F1` 修改 |
| `display.*` | 日期格式、大小单位、每页条数，可在设置页修改 |

## 数据来源

会话记录、用量和记忆视图从本地文件读取数据。工作区通过 Codex app-server 与 Claude Code CLI 创建和续接会话。

### Claude Code（`~/.claude`）

```
~/.claude/
├── projects/
│   ├── D--jarvis/                 # 项目目录名 = 路径编码
│   │   ├── <session-id>.jsonl     # 会话对话记录
│   │   ├── <session-id>/          # 会话附加文件（subagents/ 等）
│   │   ├── sessions-index.json    # 会话索引（优先使用）
│   │   ├── archived/              # 归档后的会话文件
│   │   └── memory/MEMORY.md       # 项目记忆
│   └── ...
├── sessions/<pid>.json            # 活跃会话元数据
├── settings.json
└── CLAUDE.md
```

- **项目与会话**：优先解析 `sessions-index.json`；缺失时扫描目录下的 `.jsonl` 文件
- **路径解码**：目录名是路径编码的结果（`D:\jarvis` → `D--jarvis`），拿不到原始路径时按文件系统逐级还原
- **删除项目**：删除整个 `projects/<编码名>/` 目录，包括该项目的所有会话与记忆，不可恢复
- **删除会话**：删除 `.jsonl` 文件和同名附加目录；**归档**：把 `.jsonl` 移到 `archived/`

### Codex（`~/.codex`）

```
~/.codex/
├── sessions/YYYY/MM/DD/rollout-<时间>-<id>.jsonl   # 按日期存放的会话
├── session_index.jsonl                             # 会话标题
├── config.toml
└── *.sqlite                                        # Codex 内部索引（不读取）
```

- **项目**：Codex 没有项目目录，按每个会话 `session_meta` 里的工作目录 `cwd` 分组
- **会话标题**：优先用 `session_index.jsonl` 中的标题，否则取第一条用户输入（跳过 Codex 自动注入的环境信息）
- **用量**：取会话中最后一次 `token_count` 的累计值；Codex 不记录代码增删行数，显示为 `-`
- **删除与归档**：不直接改文件，调用 `codex delete` / `codex archive`。Codex 在 sqlite 中记录了会话文件的绝对路径，直接删文件会让索引失效。归档后的文件在 `archived_sessions/`
- **删除项目**：逐个删除该工作目录下的全部 Codex 会话
- **记忆**：列出 `~/.codex` 与各项目根目录下存在的 `AGENTS.md` / `AGENTS.override.md`；Codex 内部的 `memories_1.sqlite` 不读取

## 项目结构

```
agentdeck/
├── cmd/deck/main.go               # 入口：主菜单(Bubble Tea) → 视图(tcell) 循环
├── pkg/
│   ├── core/                      # 配置、数据来源（source.go）、Claude 与 Codex 解析、数据模型
│   ├── i18n/                      # 中英文文案与语言管理
│   ├── ui/
│   │   ├── selector/              # 主菜单选择器
│   │   ├── transition/            # 主菜单 ⇄ 视图的转场动画
│   │   ├── rowfx/                 # 列表行删除动画
│   │   ├── animation/             # spinner 动画
│   │   └── textwidth/             # 按显示宽度绘制和截断文本
│   └── views/
│       ├── registry.go            # 视图注册表
│       ├── view.go                # View 接口
│       ├── overview/  projects/  sessions/  memory/  guide/  settings/
│       └── dirpicker/             # 目录选择器（模态，由 Projects 调起）
├── docs/                          # 设计文档与测试指南
├── Makefile
└── run.bat
```

### 架构要点

主菜单用 [Bubble Tea](https://github.com/charmbracelet/bubbletea) 渲染（需要动画与定时刷新），用户选定视图后退出 Bubble Tea，切换到 [tcell](https://github.com/gdamore/tcell) 全屏运行该视图；视图返回 `back` 时回到主菜单，返回 `quit` 时退出程序。视图通过 `init()` 注册到全局注册表，`main.go` 用空导入触发注册。

视图不直接读目录，而是通过 `core.Source` 接口取数据（`core.CurrentSource()` 按配置返回 Claude 或 Codex 的实现）。接入新的助手时，实现这个接口即可。

### 新增一个视图

1. 在 `pkg/views/` 下新建包，实现 `views.View` 接口（`Metadata` / `Init` / `Render` / `HandleEvent` / `Cleanup`）
2. 在同一包内写 `register.go`，在 `init()` 中调用 `views.Register(factory)`
3. 在 `cmd/deck/main.go` 里用空导入引入该包

`HandleEvent` 返回 `fmt.Errorf("back")` 表示返回主菜单，`fmt.Errorf("quit")` 表示退出程序。

## 文档

| 文档 | 内容 |
|---|---|
| [docs/quickstart.md](docs/quickstart.md) | 快速上手：界面、快捷键、常见问题 |
| [docs/claude-code-session-memory.md](docs/claude-code-session-memory.md) | Claude Code 的会话与三层记忆机制（针对开发者） |
| [docs/dirpicker-test-guide.md](docs/dirpicker-test-guide.md) | 目录选择器与新项目流程的手工测试清单 |
| [docs/confirmation-design.md](docs/confirmation-design.md) | 确认对话框的最终设计（为什么去掉 Y/N 快捷键） |
| [docs/confirmation-improvement.md](docs/confirmation-improvement.md) | 确认对话框从"按键提示"到"选项列表"的演进过程 |
| [docs/animation-design.md](docs/animation-design.md) | 菜单 spinner 动画的设计与切换机制 |
| [docs/animation-options.md](docs/animation-options.md) | 候选动画清单与取舍（含已否决的 emoji 方案） |

## 已知限制

- "打开项目"通过 PowerShell `Start-Process` 启动新窗口，目前仅适用于 Windows
- Codex 模式暂不支持设置项编辑（只提供打开 `config.toml`），指南页只讲 Claude Code，Codex 模式下隐藏
- Codex 没有设置终端标题的参数，打开后的标签名由 Codex 决定
- 在 VS Code 内置终端中，`F1` 可能被 VS Code 拦截为命令面板
- 目录选择器最多同时显示 5 列，更深的路径靠横向滚动

## License

MIT

## 致谢

- 参考了 [symbol_move](https://github.com/symbolmove/symbol_move) 的 TUI 架构设计
- 终端处理：[tcell](https://github.com/gdamore/tcell)
- 主菜单与动画：[Bubble Tea](https://github.com/charmbracelet/bubbletea)

---

## English summary

AgentDeck (formerly Claude Manager) is a TUI for browsing the local data of coding agents — projects, sessions, token usage and memory files. It supports **Claude Code** and **Codex**; press `F1` on the main menu to switch. A built-in directory picker launches the agent in any folder, and existing sessions can be resumed. Built with Bubble Tea (main menu) and tcell (views). Requires Go 1.25.5+, an existing `~/.claude` or `~/.codex`, and a Unicode-capable terminal.

```bash
make build && ./build/deck.exe
```

Keys: `↑↓/jk` navigate, `Enter` select, `F1` Claude/Codex, `T` toggle language, `ESC` back, `Q` quit.
