# ADR-0005：Claude 本机环境清理（`claude-clean`）

- 状态：**已接受（Accepted，Owner 2026-12-11 批准）**
- 日期：2026-12-11
- 决策人：Owner（luogangan7-lgtm）
- 关联：ADR-0001（范围与架构边界）、ADR-0002（客户端分发）、`posture`（时区与定位）

## 1. 背景

route-kit 的用户在调整网络出口后，通常还会清理 Claude 的本机环境。现有工具（2026-12-11 调研）都覆盖不全：

| 工具 | 可再生数据 | 会话记录 | 身份与登录 | 不采用的原因 |
|---|---|---|---|---|
| suyuan2022/suyuan-skill `claude-cleanup`（MIT） | ✅ | ❌ 明确保护 | ✅ | 不清会话记录；清理只支持 macOS；会提示改成台北时区，和 posture 冲突 |
| geminiwen/cccleaner（无许可证） | ✅ | ✅ | ✅ | 没有许可证，不能复用代码；只支持 macOS 和 Linux；会写死 `TZ=America/Los_Angeles`；依赖 `jq` |
| chyroc/claude-code-reset（MIT） | 部分 | ❌ | ✅ | 不清会话记录 |
| GarrickZ2/claude-code-cleaner（MIT） | ✅ | ✅ | ❌ | 只管磁盘空间 |

Claude Code 自带的清理每 24 小时最多运行一次，只能通过 `cleanupPeriodDays` 调整，不处理身份字段、遥测缓冲区和登录凭据。

Owner 决定（2026-12-11）：
- route-kit 自己实现；
- 不带参数时默认清理**全部三层**；
- **包括 Claude Desktop** 的登录状态和数据（不删除应用本身），**Cowork 会话和虚拟机镜像也一起清**（O-16）；
- 最初的备份自动删除方案（O-17）已作废，现行清理直接删除（见 §7.6）；
- O-18 已由全层确认规则取代，终端执行任一层都要输入 `CONFIRM`（见 §7.6）；
- **浏览器里 Claude 的缓存和登录状态也要清**，采用**引导清理**（O-19）：程序给出每个浏览器的清理步骤，由用户在浏览器里手动清，程序不改浏览器文件。

## 2. 决策

### 2.1 范围变更

ADR-0001 的范围增加一项：**Claude 本机环境清理**。它是一个独立的子命令，和 `posture` 平行，互不调用。

**定位**：隐私清理，以及把 Claude 恢复成“刚安装”的状态。判据是**谁写的**：Claude 自己写的数据清理，用户自己写的或安装的配置保留，效果接近重装一次。
**不做**：规避封禁、关联多个账号、伪造设备标识、绕过平台风控。README 和命令帮助都不能按这个方向描述。程序只**删除或移走**本地数据，由官方客户端自己重新生成标识，不写入任何伪造的值。

### 2.2 命令

```
route-kit claude-clean plan    [--level low|medium|high|all] [--config-dir <dir>] [--json]
route-kit claude-clean apply   [--level ...] [--old-backups <dir>] --apply
```

- `--level` 不写时为 `all`。
- `apply` 不带 `--apply` 时只打印计划。带 `--json` 时，标准输出和同参数 `plan --json` 一致。`plan` 拒绝 `--apply`、`--yes` 和 `--skip-process-check`。
- 执行前将扫描警告写入标准错误。终端确认前列出每一项的路径、大小、所属层和待手动处理的浏览器步骤。删除不可恢复，所以每一项都标“不可恢复”，汇总第一行写“本次删除不可恢复”。
- **配置目录（2026-12-11 补充）**：设置了 `CLAUDE_CONFIG_DIR` 时，`~/.claude` 下的所有条目和保护路径都改为以它作为根目录；`--config-dir <dir>` 可以覆盖环境变量，参数优先。`plan` 第一行写明实际要清理的目录和它的来源（默认 / 环境变量 / 参数）。数据文件里仍然写 `~/.claude/...` 这种模板路径，由适配器按根目录展开，条目里同时保留展开后的绝对路径供执行使用。`~/.claude.json` 同样跟着换根：官方文档写明设了 `CLAUDE_CONFIG_DIR` 后 `.claude.json` 也在这个目录里，所以换根后清理的是该目录下的 `.claude.json`，默认根时仍然是用户主目录下的那个文件；数据文件里这一条写成 `~/.claude.json`，展开规则同上。macOS 上换了非默认目录时，钥匙串条目的服务名文档没有写清楚（可能带目录后缀），程序不删这一条，只在计划里列为手动步骤并说明原因。
- `plan` 只读报告 `CLAUDE_CODE_SKIP_PROMPT_HISTORY` 是否已设置，以及 `settings.json` 中的 `cleanupPeriodDays` 和 `desktopSessionCleanupPeriodDays`。文件缺失时说明默认行为。文件不可读或解析失败时保留其余计划，两项期限均为未知。单项取值无效时仍保留另一项有效值。`plan.warnings` 给出固定提示，不含路径和文件原文。

### 2.3 三层内容

具体路径**不写死在代码里**，放在数据文件 `data/claude-paths.json` 中，格式和 `data/sets/*.json` 一致。每条写明 `platform`、`layer`、`path`、`kind`（dir、file、file-glob、json-field、credential、credential-file、browser-profile）、`reason`、`source`、`verified`（核对日期）。路径统一写成 `~/.claude/...` 或 `~/.claude.json`，实际根目录按 `CLAUDE_CONFIG_DIR` / `--config-dir` 展开（见 2.2）。
没有收录在这个文件里的路径一律不处理，并在 plan 里列为“未识别，未处理”。JSON 里的键另有一套规则（见 2.3b）：清单之外的键按“Claude 写的”处理，删除并在 plan 里列出键名。

| 层 | 内容（实施前逐条按官方文档和实际安装核实） |
|---|---|
| low：可以重新生成 | `~/.claude` 下的 `telemetry`、`cache`、`debug`、`paste-cache`、`shell-snapshots`、`session-env`、`statsig`、`stats-cache.json`、`usage.jsonl`、`usage.with-fix.jsonl`、`logs`、`child-logs`、`seed-admin`；系统缓存和日志目录（例如 macOS 的 `~/Library/Caches/claude-cli-nodejs`、`~/Library/Logs/Claude`） |
| medium：记录类 | 整个 `~/.claude/projects` 目录（会话记录 `*.jsonl`、`<session>/subagents/`、`<session>/tool-results/`、`*.jsonl.superseded-*`、`*.orphaned-*.jsonl`）、`history.jsonl`、`file-history`、`todos`、`plans`、`tasks`、`sessions`、`transcripts`，**自动记忆** `agent-memory/`；`image-cache`、`uploads`、`dev-mods`、`feedback`、`feedback-bundles`、`usage-data`；系统临时目录里的 scratchpad（`{scratch}`，见 R8-9）；`~/.claude.json` 里的偏好、使用记录、提示曝光记录和项目状态（`projects` 按子键处理，见 2.3b） |
| high：身份与登录 | `~/.claude.json` 中的身份和账号字段（`userID`、`machineID`、`oauthAccount`、`anonymousId`、`firstStartTime`、`firstStartVersion`、`extraUsage`、`metrics` 等 19 个，见 2.3b）；登录凭据（macOS 钥匙串条目，`kind` 为 `credential`；Linux 和 Windows 的 `~/.claude/.credentials.json`，以及 macOS 钥匙串写不进时的回退文件，`kind` 为 `credential-file`）；`~/.claude/backups/` 下含旧身份信息的备份；`remote-settings.json`、`remote-settings-consent.json`、`policy-limits.json`、`policy-limits.json.stamp.json` 和 `.device-keys.json`；旧版 route-kit 留下的备份批次（见 2.4）；Claude Desktop 的数据目录（macOS `~/Library/Application Support/Claude`，Linux `~/.config/Claude`，Windows `%APPDATA%\Claude` 以及官方写明的 MSIX 位置；3P 目录另列），**包括其中的 Cowork 会话、`scratch-workspaces` 和虚拟机镜像**（O-16，可能有数 GB；plan 必须单独列出这部分的大小） |

### 2.3b `~/.claude.json` 的键（R8-5f，2026-12-11 Owner 确认）

判据是 §2.1 的“谁写的”。逐键的表在 `data/claude-paths.json`，PR 里附完整表格。

- **保留 9 个**：用户的全局 `mcpServers`，以及迁移和更新标记（`migrationVersion`、`opusProMigrationComplete`、`sonnet1m45MigrationComplete`、`fable5ToFableAliasMigrationTimestamp`、`installMethod`、`autoUpdatesProtectedForNative`、`officialMarketplaceAutoInstalled`、`officialMarketplaceAutoInstallAttempted`）。这些在数据文件里是 `kind` 为 `json-keep` 的声明，只用于“已知键”判定，不产生步骤。
- **按整键删除**：high 19 个（身份、账号、资格，以及 `customApiKeyResponses`、`penguinModeOrgEnabled`），medium 44 个（偏好、使用记录、提示曝光，包括原来的 `theme`、`autoUpdates`、`appleTerminal*`、`unpin*`），low 8 个（缓存）。
- **medium 另有 1 项 `projects` 子键规则**（`kind` 为 `json-subfield`）：每个项目只留 6 个 MCP 子键（`mcpServers`、`enabledMcpServers`、`disabledMcpServers`、`enabledMcpjsonServers`、`disabledMcpjsonServers`、`mcpContextUris`），`allowedTools`、信任记录、全部 `last*`、`exampleFiles*` 都删。一个项目删完以后 6 个子键都不存在或都是空值（空对象、空数组），就把这个项目条目整条删掉。判空只在运行时读值、只做空/非空的布尔判断，**不打印、不写日志、不写进 manifest**；plan 只显示“保留几个、整条删几个”。
- **不在清单里的键**：顶层键和 `projects` 子键都按“Claude 写的”处理，删除，plan 里单独列出键名。
- `~/.claude/.claude.json` 是同一套规则的第二个目标：数据文件不重复写一份，扫描器把它和 `~/.claude.json` 一起展开；被 `CLAUDE_CONFIG_DIR` 指到同一个文件时按路径去重，只清理一次。
- 账号 UUID、组织 UUID 由服务端分配，本地清掉的只是本机副本和登录状态；这一条写进 README。

### 2.3a 浏览器（引导清理，O-19）

浏览器数据**不由程序删除**。原因：Chromium 和 Firefox 的 Cookie 存在 SQLite 里，Go 标准库读写不了，项目又要求 `go.mod` 零依赖；Chromium 的 Local Storage 是所有网站共用一个库，没法只删 Claude 的；Safari 用的是私有格式，还需要“完全磁盘访问”权限；浏览器开着时这些文件也不能动。用浏览器自带的“清除站点数据”最可靠，也不会误伤别的网站。

- **检测（只读）**：`plan` 列出本机装了哪些浏览器，以及每个浏览器有几个配置文件（profile）：Chrome、Edge、Brave、Arc、Chromium、Firefox，macOS 上还有 Safari。检测只看目录是否存在、统计 profile 数量，**不读取 Cookie、历史记录等任何内容**。检测路径和 Claude 路径一样写在 `data/claude-paths.json` 里，`kind` 为 `browser-profile`，每条注明来源。
- **只清 Claude 自己的域名**：`claude.ai`、`claude.com`、`anthropic.com`、`claudeusercontent.com`、`claudemcpcontent.com`（以 `ai.json` 为准，由数据文件统一列出）。
- **不碰第三方登录用的域名**：`google.com`、`accounts.google.com`、`apple.com`、`appleid.apple.com` 等。如果用户是用 Google 或 Apple 账号登录 Claude 的，清掉这些会让该账号的所有服务都退出登录。plan 里要写明这一点。
- **给出的步骤**（每个浏览器、每个 profile 各一份）：
  1. 先在 claude.ai 页面上手动退出登录，这样服务端的会话也会失效。
  2. 打开浏览器的站点数据设置（Chromium 类给直达地址，如 `chrome://settings/content/all`、`edge://settings/content/all`、`brave://settings/content/all`；Firefox 给 `about:preferences#privacy`，Safari 只有菜单路径，实际值以 `data/claude-paths.json` 为准），逐个搜索上面的 Claude 域名并删除。
  3. 如果装了 Claude in Chrome 扩展，到扩展管理页移除它（扩展会随之删除自己的数据）。
  4. 每个浏览器的直达地址和菜单路径，实施时都要按该浏览器官方帮助文档核实，并在数据文件里注明来源和核对日期。
- **什么时候显示**：`high` 和 `all` 的计划、终端确认和执行结果都列出待手动处理的步骤。只剩手动步骤时，确认执行成功后 `deleted` 为空数组，`plan.guided` 保留引导。程序**不会**在这一部分显示“已清理”。
- **不做**：不读写浏览器的任何文件；不结束浏览器进程；不调用 `sqlite3`；不清浏览器的整体缓存或历史记录。

**永远不动**：`settings.json`（含 hooks、env、权限规则）、`settings.local.json`、`CLAUDE.md`、`keybindings.json`、已安装的 `skills/` 与 `plugins/`、`agents/`、`hooks/`、`commands/`、`rules/`、`output-styles/`、`workflows/`、`themes/`、`jobs/`、`daemon/`、`plugins/mcpb/`、任何项目目录和 Git 仓库、Claude Desktop 应用本身。数据文件里的路径和这些保护路径重叠时，程序直接拒绝运行。唯一例外是官方写明的残留：`skills/.trash/`、`plugins/.trash/`、`plugins/data/.set-aside/`，以及 `plugins/` 下带日期的 `installed_plugins.set-aside.*` 和 `installed_plugins.unreadable.*`。

`~/.claude.json` 按 §2.3b 结构化读写，未知键按 medium 规则处理。键的归类见 2.3b：**保留 9** 个，high **19** 个、medium **44** 个、low **8** 个，`projects` 作为 `json-subfield` 按 6 个 MCP 子键保留、其余子键删除。逐键的理由和依据见 R8-5f 的确认稿。

自动记忆（`agent-memory/`）归 medium，Owner 2026-12-11 决定清理：它们是 Claude 自己写的笔记。整个 `~/.claude/projects` 目录归 medium（R8-8），覆盖了 `projects/*/memory/` 以及 `subagents/`、`tool-results/` 这些按文件模式漏掉的内容。项目目录里的 `.claude/agent-memory/` 属于项目目录，照旧不动。

### 2.4 安全规则

1. **Claude 正在运行时拒绝执行**：检测到 Claude Code 或 Claude Desktop 的进程就退出，并告诉用户先关掉哪些进程。程序不会自己结束进程。进程名在各平台适配器里核实后写定。
   - **检测方法（2026-12-11 补充，Owner 决定）**：先用 `ps` 按进程名查找；`ps` 不能用时（例如被系统拒绝），自动改用 `lsof` 检查 `~/.claude` 和 Claude Desktop 数据目录下是否有被打开的文件；设了 `CLAUDE_CONFIG_DIR` 时，`~/.claude` 换成了那个目录，`lsof` 检查的是它。两种方法都能用时，只要有一种发现 Claude 在运行就拒绝。
   - **两种都不能用时**：报错并写明原因，比如“ps 和 lsof 都不能用”，同时告诉用户：先手动退出 Claude Code 和 Claude Desktop，再加 `--skip-process-check` 重新运行。
   - **`--skip-process-check`** 只能显式传入。终端提示检查已跳过，执行结果的 `process_check` 为 `skipped`。所有层都必须在终端输入 `CONFIRM`，与 `--yes` 同时传入就报错退出。
2. **直接删除，不备份**：`apply` 把目录和文件直接删掉，不进备份目录、不放废纸篓。`~/.claude.json` 在同一目录写临时文件（0600）再原子替换，不留旧版本。没有 `restore`，也没有 `purge-backup`。删除只是从文件系统移除，不是安全擦除，README 建议开启 FileVault（macOS）或 BitLocker（Windows）。
3. **登录凭据直接删除**：钥匙串和凭据文件里是登录密钥，删掉后需要重新登录，plan 里会写明“不可恢复，需要重新登录”。
4. **核验旧备份**。扫描 `~/route-kit-backups/`、`os.UserConfigDir()/route-kit/claude-clean/` 和 `--old-backups <dir>` 追加的位置。旧版批次目录以 UTC 秒命名，同秒冲突时追加 `.1` 到 `.99`。只有目录名、原版 `manifest.json` 的创建时间及记录、实际目录内容都吻合时，才列入 high 层。符号链接、同名但缺少清单、清单损坏或内容不符的候选保留并提示。清单内的路径只用于核对，不作为删除目标。
4b. **所有层都要确认（取代 O-18）**。标准输入为终端时，即使带了 `--yes`，也要先显示不可恢复警告和每步的目标、层级、大小，再读取区分大小写的 `CONFIRM`。取消或输入中断时不执行任何步骤。标准输入为管道或文件时必须显式传入 `--yes`。提示写入标准错误，避免污染 JSON 输出。
5. **删除前复核**。确认后，删除旧批次前重新校验清单和目录内容，删除 scratch 前重新校验目录类型和当前用户归属。核验失败就停。原有的跨卷备份空间检查随备份功能一并取消，见 §7.6。
6. **出错就停**。执行步骤失败时退出码为 1。文本和 JSON 分别列出已完成步骤（`deleted`）、失败步骤（`failure.step`）和未执行步骤（`failure.unexecuted`）。失败步骤可能已做部分改动，不能计入已完成。预检拒绝和取消不产生部分执行报告。
7. **不改时区，也不改遥测环境变量**。时区交给 `posture`。plan 里只**提示**遥测相关变量（`DISABLE_TELEMETRY`、`DISABLE_ERROR_REPORTING`、`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`、`CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY`、`DISABLE_FEEDBACK_COMMAND`）当前是否已设置；另外提示 `CLAUDE_CODE_SKIP_PROMPT_HISTORY` 是否已设置和 `cleanupPeriodDays` 的当前值（见 2.2），并统计 `settings.json.bak*` 的个数、列出文件名（不读内容；这些文件可能含 API key）。这些都不改。

### 2.5 架构

- `internal/domain/claudeclean`：纯数据。输入是盘点结果（发现了哪些条目、在哪一层、多大），输出是有序的步骤列表。层级过滤、保护路径检查、步骤顺序都在这里完成。保持 depguard 规则：不导入 `os`、`net`。
- `internal/port`：新增 `ClaudeInventory`、`ClaudeRemover`、`ClaudeJSONEditor`、`CredentialStore`、`ClaudeCredentialFileStore`、`ProcessChecker` 这几个接口。
- `internal/adapter/system/{darwin,linux,windows}`：各平台的路径展开、进程检测、凭据删除（macOS 用 `security delete-generic-password`，具体服务名以核实结果为准）。
- `internal/app/claudeclean.go`：把以上部分串起来，形成 plan、apply 两个流程。

### 2.6 测试

- domain：各层过滤、保护路径重叠时拒绝、步骤顺序，全部用表驱动测试。
- adapter：用假的 Runner 和假的文件系统；凭据删除只验证调用的命令和参数，不真正操作钥匙串。
- **CI 端到端**：在三个 OS 的 runner 上，把 `HOME`（Windows 上是 `USERPROFILE`）指向临时目录，造一套假的 `~/.claude` 和 `~/.claude.json`，跑 `plan → apply`，校验目标全部删除、保护路径逐字节未变、`.claude.json` 只少该删的键、假的旧备份批次被删、`projects/<p>/<s>/subagents/` 和 `tool-results/` 被删、low 层不输入 CONFIRM 时拒绝执行。
- 增加一个“Claude 正在运行”的模拟用例，验证会被拒绝。

## 3. 不做的事

- 不删除 Claude Desktop 应用本身。
- 不结束任何进程。
- 不备份、不导出登录凭据。
- 不修改时区、语言、代理或遥测设置。
- 不修改任何项目目录。
- 不清空系统废纸篓。
- 不读写任何浏览器文件（浏览器部分只给引导步骤）。

## 4. Owner 决定（2026-12-11）

| # | 事项 | 决定 |
|---|---|---|
| O-16 | Cowork 会话和虚拟机镜像 | **随 high 层一起清**，plan 中单独列出大小 |
| O-17 | 备份是否自动删除 | **已作废（2026-12-11 Owner 改为不备份，见 §7.6）** |
| O-18 | high 层是否二次确认 | **改为所有层都确认**，终端输入 `CONFIRM`；非终端需 `--yes`（见 §7.6） |
| O-19 | 浏览器中 Claude 的缓存和登录状态 | **要清，采用引导清理**：程序列出步骤，用户手动清，程序不改浏览器文件 |

## 5. 被否决的方案

| 方案 | 否决原因 |
|---|---|
| 只在 README 推荐 suyuan2022 的 skill | 不清会话记录，满足不了“三层都清”的需求 |
| 复用 geminiwen/cccleaner 的代码 | 没有许可证 |
| 程序自动删浏览器的 Cookie 和站点数据（调用 `sqlite3`，或只删按站点分开的目录） | 需要外部工具或依赖；Chromium 的 Local Storage 删不了单个网站；Safari 格式私有；随浏览器版本变化，容易失效；Owner 选择了引导清理 |
| 生成新的伪造 ID 写回去 | 超出“恢复成刚安装的状态”这个定位，属于伪造标识 |

> “直接 `rm` 删除、不备份”原本列在这里（否决理由是“不可恢复，和 posture 的 plan/apply/restore 原则不一致”）。2026-12-11 Owner 决定改为不备份（见 §7.6），这一行已从被否决方案里移出。

## 6. 来源

- suyuan2022/suyuan-skill `claude-cleanup/SKILL.md`（MIT，2026-12-04 更新）
- geminiwen/cccleaner README、chyroc/claude-code-reset README、GarrickZ2/claude-code-cleaner README（2026-12-11 抓取）
- YoraiLevi，《Claude Code 2.1.234 — every automatic file cleanup》gist
- Claude Code 官方文档：Data usage（本地会话记录保存在 `~/.claude/projects/`，`cleanupPeriodDays` 默认 30 天）；Explore the `.claude` directory（`https://code.claude.com/docs/en/claude-directory`）：设了 `CLAUDE_CONFIG_DIR` 后，个人设置、会话历史、插件和 `.claude.json` 都改用这个目录

## 7. 实测记录

§7.1 至 §7.5 中的备份与 `restore` 记录属于历史实现。现行 `claude-clean` 的直接删除规则见 §7.6，`posture restore` 仍按原规则恢复系统设置。

### 7.1 Owner macOS 本机（2026-12-11，合并前在 R8-5c 的分支上跑）

| 步骤 | 结果 |
|---|---|
| `plan --level all` | 239 条、567.7 MB；10 条保护路径一条都没进步骤（`skills/`、`plugins/`、4 个 `memory` 目录都在原位） |
| low：`apply` → `restore` | 6/6 一致 |
| medium：`plan` → `apply` → `restore` | 229 条、553.7 MB、225 个文件；apply 后目标归零、224 个 `.jsonl` 进备份；restore 229/229 全部回位 |
| high：`plan` → `apply` → `restore` | 4 条；apply 后 `~/.claude.json` 从 74 个键减到 72 个，钥匙串条目删除；restore 拿回 3 条，`.claude.json` 的 SHA-256 与 apply 前一致 |

- 第一版实现里 `remove-json-field` 的恢复会报 `file exists`（备份和目标同路径时 `O_EXCL` 覆盖写失败），已在 R8-5c 的后续提交里修掉：新增 `ClaudeJSONEditor.Restore`，用临时文件 + rename 覆盖，并补了 4 个测试。上表 high 层的 SHA-256 一致是修完以后重跑的结果。
- 登录凭据按设计不备份，删了不能恢复，实测后需要重新登录 Claude Code；这一条只影响 Claude Code，不影响其他客户端。
- 实测期间 `ps` 被系统拒绝（沙箱外仍然如此），当时用一次性临时补丁绕过进程检测跑完闭环；补丁没有提交（`git diff main...HEAD` 里没有它）。R8-5c 的补充提交实现了 `ps` → `lsof` 的回退，才是正式做法。
- 当时列出的 23 个未识别条目，R8-5e 按用途逐个查过（官方文档、changelog、目录名）：`transcripts`、`sessions` 归 medium，`.last-cleanup`、`.last-update-result.json`、`daemon.log` 归 low，另外 18 个不动，`plan` 仍然只把不动的列出来。

### 7.2 CI 端到端

`.github/workflows/ci.yml` 的 `test` 任务在 Ubuntu、macOS、Windows 上各跑一次 `scripts/test-claude-clean-e2e.sh`。临时 `HOME`（Windows 上是 `USERPROFILE`）里造一套假的 `~/.claude`、`~/.claude.json`，macOS 上再加 Claude Desktop 数据和浏览器 profile 目录，依次验证：

1. `plan --json` 列出全部三层、未识别条目和浏览器引导；每个引导步骤都带 `settings_url`（Safari 为空）和 `menu_path`，逐条按官方帮助文档核对过，来源和日期写在 `data/claude-paths.json` 的 `source` 里（浏览器数据只有 macOS 的路径，另外两个平台校验输出为空列表）。plan 的 `irreversible` 为 true，汇总带“不可恢复”警告，旧的 route-kit 备份批次作为 high 层条目列出。
2. `apply --apply --yes` 后目标全部删除，`deleted` 记下每一步和 `process_check`，保护路径逐字节未变。
3. 对 `~/.claude.json` 和 `~/.claude/.claude.json` 分别在 medium、high 执行后逐键核对全局 `mcpServers`、8 个迁移和更新标记及每个项目的 6 个 MCP 子键。只留有 MCP 配置的项目。
4. 预览或拒绝执行时，临时 HOME、旧批次和临时工作目录的快照保持一致。medium 只清理隔离根下属于当前用户的 scratch，high 只删除有完整清单的原批次和同秒的 `.1` 批次。
5. 模拟 Claude 正在运行（一个名为 `claude` 的进程）：`apply` 被拒绝。
6. 非终端、不带 `--yes`：`apply` 被拒绝（low 层也不再无确认直接跑）；`--skip-process-check` 和 `--yes` 同时给会报错。
7. 另造一个配置目录（`--config-dir` 和 `CLAUDE_CONFIG_DIR` 各跑一次）：只清理这个目录，默认 `~/.claude` 和默认 `~/.claude.json` 逐字节不变；`plan --level high` 指向这个目录时，`.claude.json` 的目标是该目录下的 `.claude.json`。
8. `projects/<p>/<s>/subagents/` 和 `tool-results/` 被删。保护清单里 13 个通用目标逐个验证重叠拒绝和字节不变。macOS 另核对第 14 项 `/Applications/Claude.app` 的平台声明，用临时 HOME 下的应用包替身验证同样的拒绝和字节对照。钥匙串命令由隔离夹具替代。
9. Linux 和 macOS 通过伪终端执行带 `--yes` 的命令，先看到每步明细再取消，验证文件不变。另一次在确认前破坏测试配置，让第 2 步失败，核对退出码与 JSON 中的三组步骤。

### 7.3 Linux / Windows 凭据路径的更正（R8-5e 第 1 条）

R8-5a 的数据清单里写过“Linux / Windows 的凭据路径没有官方文档，所以只收录 macOS 钥匙串”。这条不成立：官方 IAM 文档的 Credential management 一节写明 Linux 用 `~/.claude/.credentials.json`（0600），Windows 用 `%USERPROFILE%\.claude\.credentials.json`（继承用户配置目录的访问控制），macOS 在钥匙串写不进去时也回退到 `~/.claude/.credentials.json`。R8-5e 据此补了三条 `kind` 为 `credential-file` 的条目（三个平台各一条），

- 层级固定 high，和钥匙串条目一样：不备份、排在最后一步、需要 `CONFIRM`、`restore` 时列为“不可恢复，需要重新登录”；
- 判定“存在”只看文件在不在（`Lstat`），不打开、不读内容；
- 删除用 `os.Remove`，文件已经不在了就当成功，不报错。

未收录的仍然是：`CLAUDE_CONFIG_DIR` 下 macOS 钥匙串条目的命名规则（文档没写）。Linux 和 Windows 的 Desktop 数据目录已按 2026-12-19 的官方页面补入，见 §7.8。

### 7.4 键归类与未识别条目（R8-5e 第 3、4 条）

> 这一节被 §7.5 取代：`projects` 改成按子键处理，原来的“不动 25 个”里大部分改为清理。这里保留当年的核实记录。

`~/.claude.json` 的 74 个**键名**（只看键名，不看值）按 Owner 2026-12-11 的确认结果分成四组，写进 `data/claude-paths.json` 的 `json-field` 条目：

| 组 | 数量 | 内容 |
|---|---|---|
| high | 10 | `userID`、`machineID`、`firstStartTime`、`numStartups`、`claudeCodeFirstTokenDate`、`passesEligibilityCache`、`apiCreditLinkStatusCache`、`hasAvailableSubscription`、`hasCompletedOnboarding`、`lastOnboardingVersion` |
| medium | 31 | `projects`、`githubRepoPaths`、`skillUsage`、`pluginUsage`、`agentLastUsed`、`promptQueueUseCount`、`tipsHistory`、`tipsHistoryByCommand`、`tipLifetimeShownCounts`、`announcementImpressions`、`lastPlanModeUse`、`lastReleaseNotesSeen`、`lastShownEmergencyTip`、`closedIssuesLastChecked`、`feedbackSurveyState`、`subscriptionNoticeCount`、`remoteControlUpsellSeenCount`、`remoteControlSurfacesSeen`、`groveChoiceSeenAt`、`lastClawdEntranceVersion`、`seenNotifications`、`seenSecurityWarnings`、`hasSeenAutoDefaultNotice`、`hasSeenAutoModeEntryWarning`、`hasSeenTasksHint`、`hasOpenedAgentsView`、`hasUsedBackslashReturn`、`hasResetAutoModeOptInForDefaultOffer`、`fotwUpsellFulfilled`、`mcpNeedsAuthNoticed`、`claudeAiMcpEverConnected` |
| low | 8 | `cachedChromeExtensionInstalled`、`cachedExperimentData`、`cachedExperimentFeatures`、`cachedExtraUsageDisabledReason`、`cachedGrowthBookFeatures`、`cachedGrowthBookFeaturesAt`、`changelogLastFetched`、`groveConfigCache` |
| 不动 | 25 | 其余键：用户偏好、MCP 配置、键位与终端设置、`autoUpdates*`、3 个 `*MigrationComplete`、3 个 `unpin*`、`customApiKeyResponses`、`replBridgePlaceholders` 等 |

Owner 相对原建议改了 5 处，都不放进清单：`migrationVersion`、`installMethod`（与迁移/安装标记同类，删了会重跑迁移或影响自动更新）、`officialMarketplaceAutoInstallAttempted`、`officialMarketplaceAutoInstalled`（删了可能重新自动安装官方市场，间接改动受保护的 `plugins/`）、`hasRemoteEnvironment`（用途只按名字推测，查不清就不动）。

23 个未识别条目同样按确认结果处理：`sessions`、`transcripts` 归 medium，`.last-cleanup`、`.last-update-result.json`、`daemon.log` 归 low，其余 18 个不动。`settings.json.bak*` 只统计数量、列出文件名，不读不删。

端到端固定了三点：清理后 `~/.claude.json` 里只少了归类的字段（`theme`、`mcpServers`、未知键都在，medium 和 low 的键在 high 层不受影响），`restore` 之后整个文件与清理前的 SHA-256 一致，`state` 这类不动的条目仍列在“未识别”里。


### 7.5 项目子键与键归类的重做（R8-5f）

R8-5f 之前的 7.4 把 `projects` 当成一个普通键、整条删除，`--level medium` 和 `all` 会连带删掉每个项目单独加的 local scope MCP 服务器（`v2026.12.11` 已发布，README 在修好前挂了一条“不要跑 medium/all”的提醒，本项随 `v2026.12.11.1` 发布后撤掉）。Owner 2026-12-11 重新定了规则，见 R8-5f-REVIEW 的 §7，实现如下：

- 新增 `kind`：`json-subfield`（对一个 JSON 对象按子键处理，带 `keep_subfields` 和 `known_subfields`）、`json-keep`（声明“保留”的键，只参与“已知键”判定，不产生步骤）；新增 `action`：`prune-json-object`（复制原文件后按子键裁剪，可 `restore`）。
- 判空只看结构：键不存在、`null`、`{}`、`[]`、空字符串算空。扫描时读值只做布尔判断，不打印、不写日志、不写 manifest；plan 只显示“保留 N 个项目、整条删 M 个”。
- 顶层未知键按“Claude 写的”处理，按 medium 删除，plan 列出键名；`projects` 里的未知子键随裁剪一起删掉，plan 也列键名。
- `~/.claude/.claude.json` 与 `~/.claude.json` 用同一套展开规则，数据文件不重复；`CLAUDE_CONFIG_DIR` 让两者指向同一文件时按路径去重。
- 保护清单补 `rules/`、`output-styles/`、`workflows/`、`themes/`、`keybindings.json`（后者从“未识别”挪进来），并从保护清单移除 `projects/*/memory`、加进 medium 的清理范围。
- 端到端补了 §7.2 第 8 项。

### 7.6 不再备份 + 整个 `projects` 归 medium（R8-8，Owner 2026-12-11 决定）

Owner 推翻了 §2.4 第 2、3、4、4a 条的备份设计，O-17 作废。原因：备份里存的正是要清掉的身份字段、会话记录、项目笔记和 Desktop 数据；备份留在磁盘上，Claude（Glob/Grep、Cowork、Desktop 文件访问）、Spotlight、Time Machine、iCloud 都可能再读到或复制它，清理就没有真正生效。

- `apply --apply` 直接删除，不备份、不放废纸篓。移除 `restore`、`purge-backup` 子命令和 `--retain-days`、`--backup-dir` 参数，以及创建备份和过期清理的代码与端口。旧子命令会提示改用 `plan --level high` 查看历史批次。
- 因为删了不能恢复，low、medium、high 三层都要在终端输入 `CONFIRM`（取代 O-18 的“只有 high 层”）；非终端没有 `--yes` 就拒绝。`--skip-process-check` 仍然不能和 `--yes` 一起用。
- 旧的 route-kit 备份批次（`route-kit-backups/` 或 `os.UserConfigDir()/route-kit/claude-clean/`）作为 high 层条目列出并删除，可用 `--old-backups <dir>` 追加位置。仅处理通过 §2.4 核验的批次。
- 整个 `~/.claude/projects` 归 medium（一条 `dir` 规则），覆盖官方文档列出的 `<session>/subagents/`、`<session>/tool-results/`、`*.jsonl.superseded-*`、`*.orphaned-*.jsonl`，取代原来 `projects/*/*.jsonl` 和 `projects/*/memory` 两条。
- 删除不等于安全擦除，README 建议开启 FileVault（macOS）或 BitLocker（Windows）。

### 7.7 按官方目录说明补齐缺口（R8-9）

依据官方 https://code.claude.com/docs/en/claude-directory 的 Application data、Kept until you delete them、State files to keep 三节（2026-12-11 抓取）和社区工具（cccleaner、suyuan2022 claude-cleanup、chyroc、BellyBook）的 README，补齐数据文件：

- **官方列出的 Claude 自己写的**：`image-cache`、`uploads`、`dev-mods`、`feedback`、`feedback-bundles`、`usage-data`（medium）；`child-logs`、`logs`、`seed-admin`、`usage.jsonl`、`usage.with-fix.jsonl`（low）；`remote-settings.json`、`remote-settings-consent.json`、`policy-limits.json`、`policy-limits.json.stamp.json`（high）。
- **`child-logs` 换根特例**：设了 `CLAUDE_CONFIG_DIR` 时它仍留在 `~/.claude`，用数据文件的 `root: "home"` 标记，展开时强制走 home 而不是换根。
- **scratchpad** 由 `{scratch}` 展开。各平台优先使用 `CLAUDE_CODE_TMPDIR`。未设置时，macOS 使用 `/private/tmp/claude-<uid>/`，Linux 使用 `$TMPDIR/claude-<uid>/`（默认 `/tmp/claude-<uid>/`），Windows 使用 `%TEMP%\claude\`，缺少 `TEMP` 时才查 `TMP`。仅 Linux 读取 `TMPDIR`。找不到绝对临时根时跳过并警告，包括 Windows 未配置上述三个变量的情况。只删除能核实归属为当前用户的目录。依据为 [Claude Code 临时目录](https://code.claude.com/docs/en/env-vars) 和 [Windows 临时目录优先级](https://nodejs.org/api/os.html#ostmpdir)（2026-12-12）。
- **社区工具提到、官方没写的**：`~/.claude/.device-keys.json` 和钥匙串 `Claude Code-device-keys`（Cowork 设备凭据，high，按凭据处理）。
- **提示项**：plan 和 `cleanupPeriodDays` 一起提示 `desktopSessionCleanupPeriodDays`；README 提一句官方 `claude purge <项目路径>` 可以清单个项目。
- **待 Owner 决定**（见对话）：`skills/.trash/`、`plugins/.trash/` 和 `plugins/installed_plugins.set-aside.*` 等在受保护目录里，本轮不动。这一条已由 §7.8 取代。

### 7.8 保护目录里的官方残留，以及 Windows 和 Linux 的 Desktop 目录（2026-12-19）

对照 https://code.claude.com/docs/en/claude-directory （2026-12-19）和 Claude Desktop 的官方数据位置页，补上此前留下的缺口。Owner 这次要求把这些缺口做完。

- medium 清理 `skills/.trash/`、`plugins/.trash/`、`plugins/data/.set-aside/`，以及 `installed_plugins.set-aside.*.json`、`installed_plugins.unreadable.*.kept`。已安装的 skill、plugin、`installed_plugins.json` 和 `plugins/mcpb/` 仍保留。`jobs/` 和 `daemon/` 按官方“要保留的状态文件”不动。
- 保护路径重叠检查只放行上述残留。清理整个 `skills/` 或 `plugins/`，或清理其中其他子路径，仍然拒绝。
- Linux Desktop：`~/.config/Claude/`。Windows：`%APPDATA%\Claude\`，以及 MSIX 的 `%LOCALAPPDATA%\Packages\Claude_pzs8sxrjxfjjc\LocalCache\Roaming\Claude\` 和 `%LOCALAPPDATA%\Claude-Data\claude_pzs8sxrjxfjjc\`。3P：macOS `~/Library/Application Support/Claude-3p/` 与 `~/Library/Logs/Claude-3p/`，Windows `%LOCALAPPDATA%\Claude-3p\` 及官方列出的旧位置，Linux `~/.config/Claude-3p/`。
- `~/Claude/` 和 `~/Documents/Claude/` 是给用户浏览的产物，不随应用数据目录删除。
- `/heapdump` 写出的 `<session-id>.heapsnapshot` 和 `<session-id>-diagnostics.json` 只在计划里提示，不按 `*.heapsnapshot` 搜索删除。
- 浏览器检测补上 Linux 与 Windows 已核对的 Chrome 稳定版及官方通道目录、Chromium、Firefox 路径，以及 Windows 的 Edge、Brave 和 Linux 的 Brave。Linux Edge 的配置路径这次没有官方页面，标为未收录。检测不跟随 `XDG_CONFIG_HOME`。
- Windows 的 `{appdata}` 和 `{localappdata}` 优先用绝对路径的 `APPDATA`、`LOCALAPPDATA`；未设置时回退到用户目录下的 `AppData\Roaming` 和 `AppData\Local`。`jobs/` 和 `daemon/` 写入保护清单，清理路径与它们重叠时拒绝运行。
