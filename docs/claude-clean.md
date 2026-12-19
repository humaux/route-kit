# 清理本机 Claude 环境（补充说明）

返回 [README.md](../README.md) · 决策与历史记录见 [ADR-0005](adr/0005-claude-clean.md)

`route-kit claude-clean` 删除 Claude Code 和 Claude Desktop 写下的本机数据，同时保留你自己编写或安装的配置。它只处理本地文件，**删除不可恢复**，也不是用于更换账号或规避限制的工具。

下载、SHA-256 校验、运行命令及用完后卸载程序，请直接看 [README.md](../README.md#下载并运行-claude-清理工具)。

> **版本说明**：以下清理范围（含 Linux / Windows 的 Desktop 目录、3P 目录、`jobs/` 与 `daemon/` 保护，以及保护目录中的官方残留）已包含在 **`v2026.12.19`** 及之后的版本中。实际执行前，请始终以所下载二进制的 `plan` 打印路径为准。

## 1. 清理分层

默认同时清理全部三层（`--level all`）：

| 层级 | 清理内容 |
|---|---|
| `low` | 缓存、日志、用量记录及可再生的临时文件 |
| `medium` | 会话记录、输入历史、自动记忆、`~/.claude/projects`，以及下方保护目录中的官方残留 |
| `high` | 登录与身份字段、钥匙串或凭据文件、旧版备份批次、Claude Desktop 数据 |

### 保护目录中唯一会删的官方残留（`medium`）

- `~/.claude/skills/.trash/`
- `~/.claude/plugins/.trash/`
- `~/.claude/plugins/data/.set-aside/`
- `~/.claude/plugins/installed_plugins.set-aside.<日期>.<哈希>.json`
- `~/.claude/plugins/installed_plugins.unreadable.<日期>.<哈希>.kept`

删除回收目录后，无法再从这里恢复已被同步关闭的 skill 或 plugin；已安装的 skill、plugin 与 `installed_plugins.json` 保持不变。

## 2. 始终保留的内容

- `settings.json`、`settings.local.json`、`CLAUDE.md`、`keybindings.json`
- 已安装的 `skills/`、`plugins/`（含 `plugins/mcpb/`）、`agents/`、`hooks/`、`commands/`、`rules/`、`output-styles/`、`workflows/`、`themes/`
- 官方保留的状态目录：`jobs/`、`daemon/`
- 所有用户项目目录与 Git 仓库
- Claude Desktop 应用本身，以及用户可直接查看的 `~/Claude/` 和 `~/Documents/Claude/`
- 浏览器文件（仅检测并给出手动清理步骤，不读写任何浏览器文件）

## 3. Claude Desktop 数据目录

仅当目录实际存在时才会被列入计划。`CLAUDE_CONFIG_DIR` 和 `--config-dir` 只影响 Claude Code 配置根目录，不改变 Desktop 目录位置；`child-logs` 仍留在 `~/.claude`。

| 系统 | 标准版 | 3P |
|---|---|---|
| macOS | `~/Library/Application Support/Claude/`、日志 `~/Library/Logs/Claude/` | `~/Library/Application Support/Claude-3p/`、日志 `~/Library/Logs/Claude-3p/` |
| Linux | `~/.config/Claude/` | `~/.config/Claude-3p/` |
| Windows | `%APPDATA%\Claude\` | `%LOCALAPPDATA%\Claude-3p\` |

Windows 额外检查以下官方路径：

- MSIX：`%LOCALAPPDATA%\Packages\Claude_pzs8sxrjxfjjc\LocalCache\Roaming\Claude\`
- 迁移出安装包后：`%LOCALAPPDATA%\Claude-Data\claude_pzs8sxrjxfjjc\`
- 3P 旧位置：`%APPDATA%\Claude-3p\`，以及安装包内 `LocalCache\Local\Claude-3p\`、`LocalCache\Roaming\Claude-3p\`

## 4. 堆快照（`/heapdump`）

运行过 `/heapdump` 后，Claude Code 会在 `~/Desktop`（Linux 无 Desktop 目录时为主目录）写出 `<session-id>.heapsnapshot` 与 `<session-id>-diagnostics.json`，其中可能包含完整对话和凭据。

由于其他工具也会使用 `.heapsnapshot` 扩展名，`claude-clean` **只在计划里提示，不会自动搜索删除**，需要时请自行确认并删除。

## 5. 浏览器手动清理

程序不修改任何浏览器数据，仅检测以下配置并提示手动步骤：

- **macOS**：Chrome、Edge、Brave、Chromium、Firefox、Safari
- **Linux**：Chrome（稳定/Beta/Dev/Canary）、Chromium、Brave、Firefox（未收录 Edge：2026-12-19 未见官方文档写明路径）
- **Windows**：Chrome（稳定/Beta/Dev/Canary）、Edge、Brave、Chromium、Firefox

检测使用默认的 `~/.config` 和 `%LOCALAPPDATA%`，不跟随 `XDG_CONFIG_HOME` 或 `CHROME_CONFIG_HOME`；Microsoft Store 版 Firefox 请以 `about:support` 显示的目录为准。

**手动步骤**：先在 `claude.ai` 退出登录 → 在浏览器站点数据中删除 Claude 相关域名 → 移除 Claude in Chrome 扩展。**不要清理** `google.com` 或 `apple.com`。

## 6. 参考资料

- [Claude Code 目录说明](https://code.claude.com/docs/en/claude-directory)（2026-12-19）
- [`/heapdump` 故障排查](https://code.claude.com/docs/en/troubleshooting)（2026-12-19）
- [标准版 Desktop 数据目录](https://claude.com/docs/third-party/claude-desktop/move-to-claude-enterprise)（2026-12-19）
- [3P Desktop 数据目录](https://claude.com/docs/third-party/claude-desktop/data-storage)（2026-12-19）
