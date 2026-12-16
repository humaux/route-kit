# route-kit

Verifiable routing rules, a read-only doctor, and egress-aligned device posture for Mihomo, Surge and sing-box.

> v0.x · [Latest release](https://github.com/humaux/route-kit/releases/latest) · [All releases](https://github.com/humaux/route-kit/releases). During testing, the latest release may be a test build. Pin a tag for repeatable installs. Check for a new tag after upstream changes.

## Rule sets

Each release ships these nine sets in Mihomo, Surge and sing-box formats. Order matters: the first matching rule wins. `ai-block` sits before `ai` so exact third-party telemetry hosts such as `statsig.anthropic.com` are rejected before `anthropic.com` matches `ai`; `ai` sits before `reject` so AI feature-flag hosts such as `cdn.growthbook.io` are never blocked by the ad list.

| Set | Matches | Final action |
|---|---|---|
| `private` | LAN and private names | DIRECT |
| `webrtc-guard` | STUN/TURN ports (3478, 5349, 19302–19309) | REJECT |
| `ai-block` | Exact third-party AI telemetry hosts (see `data/sets/ai-block.json`) | REJECT |
| `ai` | Hand-curated AI services (see `data/sets/ai.json`) | PROXY |
| `ai-ip` | Anthropic official Inbound IPv4/IPv6 CIDRs (see `data/sets/ai-ip.json`) | PROXY |
| `reject` | Ads and trackers | REJECT |
| `proxy` | Blocked-abroad domains | PROXY |
| `direct` | Mainland services | DIRECT |
| `cn-ip` | Mainland IPv4 and IPv6 CIDRs | DIRECT |

Unmatched traffic takes the final action, `PROXY`.

> **WebRTC and DNS privacy.** A browser can send STUN over UDP outside an HTTP proxy. Only traffic reaching the client can match `rk-webrtc-guard`. A host candidate from the [benchmark range](https://www.iana.org/assignments/iana-ipv4-special-registry/) alone does not show a public IP leak. Compare a browser's ICE candidates with independent direct and proxy exits on the same device. A resolver in the same country as the proxy cannot establish which path a DNS query took. See [RFC 8828](https://www.rfc-editor.org/rfc/rfc8828.html#section-3).

Keep mDNS masking enabled where available. A visible Android VPN interface can still appear as a local `host` when app bypass is off. Check that the VPN includes the browser. Compare IPv4 and IPv6 separately, with distinct direct and proxy references for each family. The online script seeds the ten existing guard ports for a cold start on supported cores. This cannot control browser address masking or UDP outside the tunnel. `doctor` cannot inspect browser ICE. A nonempty `--proxy` skips its standalone UDP STUN and system DNS probes unless you explicitly request them. The IPv6 check uses the HTTP client through the proxy, so it can succeed even on an IPv4-only home connection.

**IPv6 without a router advertisement.** A computer can assign itself a [link-local address](https://www.rfc-editor.org/rfc/rfc4862.html#section-5.3) (`fe80::/10`). A VPN can add a [local address](https://www.iana.org/assignments/iana-ipv6-special-registry/) such as a `fd…` address. Neither proves a public path. In FlClash 0.9.6 the [Android VPN switch](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/android/service/src/main/java/com/follow/clash/service/VpnService.kt#L173-L192) controls the VPN interface. The [desktop TUN decision](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/crates/engine/src/engine/tun.rs#L80-L96) uses the core setting and host addresses. Check the interface, route and same-family exit separately. Turning off IPv6 leaves IPv4 WebRTC available.

**Phones.** In FlClash 0.9.5 and 0.9.6 for Android, long-press the active regular profile under Profiles. Open Extend → Go to script configuration → Add → Import from URL. Paste the URL for either the online or the bundled script. Return to Extend, choose the script under [Extend script](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/lib/views/profiles/extend/script.dart#L34-L45), and tap Apply now if shown. Verify that the selection survives reopening the profile. Use rule mode with the VPN on. Check [VPN coverage](https://developer.android.com/develop/connectivity/vpn#per-app) for Chrome and any app hosting the page. If app access control is enabled, select these apps in allowlist mode or leave them unselected in blocklist mode. Leave app bypass off. On iOS, check that the active VPN covers Safari and that your client actually loaded the guard. Keep `.local` masking. A [Safari simulator control](https://github.com/humaux/route-kit/actions/runs/49127197338/job/151121632179) showed a masked host and a synthetic STUN mapping together. Check server-reflexive (`srflx`) candidates separately. Desktop Chrome extensions do not apply to either test.

**Upgrading to [FlClash 0.9.6](https://github.com/concord-net/FlClash/releases/tag/v0.9.6)?** The new Concord core can skip unsupported entries with a warning. Check the selected node, the attached script and the matched rule after updating. [Android Chrome 124](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582230) still showed a numeric host while FlClash rejected the test requests to UDP 3478 and 19302. For the bundled script, [check a fresh connection](docs/adr/0002-client-distribution.md#4-客户端实测表) after startup. In two Linux trials of six fresh starts each, the proxy fallback took 13 and 11 requests that should have been rejected. Each trial had 480 checks. A second pass in the same processes matched the loaded rules.

If the client shows rule matches, check a test request to UDP 3478 or 19302 for `REJECT`. In Mihomo look for `rk-webrtc-guard`. Surge and Shadowrocket reference `surge-webrtc-guard.list` by URL. If the app hides rule details, mark the match as unknown. The guard covers ten ports. A public mapping that matches the independent direct address and differs from the proxy of the same family needs attention even if gathering later times out. A local host alone, missing logs or no candidates cannot establish the public path. Retest on the same network and node after reconnecting. Check calls and games before keeping a change.

**FlClash on Android.** When the script is attached, check Tools → Requests for the matching rule. In a local Android 15 emulator, Chrome 124 with the script attached still showed a local host. With a UDP-capable test exit, the VPN rejected UDP 3478 and 19302 while 3479 remained reachable in the [first run](https://github.com/humaux/route-kit/actions/runs/49140619072/job/151164447352) and [reverse order](https://github.com/humaux/route-kit/actions/runs/49141351511/job/151166794934). With the updated script and a proxy that cannot carry UDP, expect `Network → REJECT` for a 3479 request that would otherwise use the default proxy. This does not establish a phone’s public path. Keep your private route settings unchanged for this check.

**Android startup protection.** FlClash can show Stop while the VPN route is still being set up. To block browser traffic during that gap, open Android Settings → VPN → the gear beside FlClash. Note the current settings. If supported, enable [Always-on VPN, then Block connections without VPN](https://developer.android.com/develop/connectivity/vpn#always-on). The first keeps the VPN service running. The second blocks connections outside it. Apps excluded from the VPN may go offline. To undo the change, restore the blocking switch first, then the always-on switch. In the [Chrome and WebView sample at `17c44af`](docs/adr/0002-client-distribution.md#4-客户端实测表), both emulators showed Stop before the test route appeared. Each unprotected cold start sent one STUN request to the local responder. Neither sent one with both switches on. The route may already be ready by the first check on other starts. When [FlClash stopped during ICE gathering](https://github.com/humaux/route-kit/actions/runs/49578662605), the local responder received one more request per browser after shutdown with ordinary settings and none with both switches on. Numeric local addresses remained visible in both cases.

**After connecting or switching networks.** The client's DIRECT rules still apply. Check that the VPN covers the browser and start a fresh ICE session. Compare with fresh direct and proxy references for each address family on this network. If a public candidate matches the direct path and differs from the proxy, pause sensitive calls and check the active profile and the browser's latest request.

**Which setting hides the address?** A complete sample with only `.local` hosts shows mDNS masking. A numeric host alongside a name is still visible. A blank list or a timeout cannot confirm masking. Compare [IPPure](https://ippure.com/Browser-WebRTC-Leak-Detect) before and after a change on the same network and node. A missing result cannot prove that traffic stayed inside the VPN. Share only counts and categories.

**Android Chrome.** A FlClash script cannot enable [Chrome's desktop mDNS flag](https://github.com/chromium/chromium/blob/a0dd112bd0c97c7a7e6a330c33856bd93c33c089/chrome/browser/about_flags.cc#L5173-L5176). On [managed devices](https://support.google.com/chrome/a/answer/9490493?hl=en), administrators can evaluate [WebRtcIPHandling](https://github.com/chromium/chromium/blob/a0dd112bd0c97c7a7e6a330c33856bd93c33c089/components/policy/resources/templates/policy_definitions/WebRtc/WebRtcIPHandling.yaml#L37-L54) set to `disable_non_proxied_udp`. Chromium lists Android support from version 160. This can disrupt calls. Restore the prior policy to undo it. In an [Android 15 emulator](https://github.com/humaux/route-kit/actions/runs/49517739429/job/152448839273), Chromium 160 (AndroidDesktop_x64) sent no STUN requests to the local test server under this policy, including after a restart. The default and restored settings each sent one despite mDNS masking. Google Play Chrome on a phone remains untested. For personal devices, see Brave below.

**Android Brave.** Check that FlClash covers Brave. If app access control is enabled, select Brave in allowlist mode or leave it unselected in blocklist mode. In Brave 1.101.63, open Settings → Brave Shields & privacy → WebRTC IP handling policy. Note the current setting and select [Disable non-proxied UDP](https://github.com/brave/brave-browser/wiki/WebRTC-Custom-Settings). Return through Settings, restart Brave and check a fresh session. Calls may slow down or fail. Restore the previous option to undo. This affects Brave only. Manual CI pairs Brave with FlClash on Android 12L using a local STUN responder. The default control requires masked hosts and a mapping on UDP 3479 with the script attached. With the browser restriction, gathering must complete with no numeric or unknown hosts, no mappings and zero requests on 3479 and 3478, including after restarting Brave. Restoring the default must restore 3479 while FlClash rejects 3478. A second comparison keeps Brave running while the VPN stops. Port 3479 must stay quiet with the browser restriction and regain a mapping when it is removed. Public routing on a physical phone needs a separate check.

**FlClash on Windows and macOS.** In 0.9.5 and 0.9.6, the HTTP proxy alone creates no TUN interface. The default TUN address is `198.18.0.1/30` with both the [0.9.5 core](https://github.com/chen08209/Clash.Meta/blob/fea29264f541cba170bb8b7dda84697aa1dbcc3b/config/config.go#L1688-L1707) and [Concord](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/crates/engine/src/tun.rs#L132-L137). A custom `dns.fake-ip-range` can change it. Compare a numeric `host` candidate with the active adapter in `ipconfig` (Windows) or `ifconfig` (macOS). A matching virtual address reveals interface information. A `.local` name masks the address. Check public `srflx` candidates separately, even when the name is masked.

In isolated [Windows](https://github.com/humaux/route-kit/actions/runs/49248068450/job/151510925182) and [macOS](https://github.com/humaux/route-kit/actions/runs/49248373112/job/151511949025) tests with the bundled core, Chrome 158 showed only mDNS host names in the default profile, including with TUN on. Local STUN still returned a simulated mapping. The separate profile below sent no requests to that responder. A second check routed only the local TUN peer through the tunnel. UDP 3478 hit the guard. UDP 3479 hit a test-only catch-all rejection. Both timed out, so the core logs were essential. These tests used no public exit or desktop GUI.

**Desktop browser protection.** Check the browser as well as the client. In a Windows test with FlClash 0.9.5, Chrome 156 and only an HTTP proxy, both the online and bundled scripts exposed direct IPv4 and IPv6 through WebRTC even with mDNS masking. In Chrome, the [WebRTC Network Limiter](https://chromewebstore.google.com/detail/webrtc-network-limiter/npeicpdbkakmehahjeeohfdhnlpdklia) requires selecting the option to disable non-proxied UDP. In managed desktop Edge, check [WebRtcLocalhostIpHandling](https://learn.microsoft.com/en-us/deployedge/microsoft-edge-browser-policies/webrtclocalhostiphandling). Record the previous setting, retest on the same network and node, then check calls. Restore that setting if needed. The test applied the Chrome preference in a disposable profile. No candidates appeared under that setting. This observation does not establish protection on other devices.

<a name="chrome-webrtc-extension"></a>

### Desktop Chrome in your usual profile / 桌面 Chrome 日常配置

1. Review the three files in [chrome-webrtc-extension](scripts/chrome-webrtc-extension). Use that directory from a checkout, or extract the `route-kit-webrtc-extension` artifact from a successful [CI run on main](https://github.com/humaux/route-kit/actions/workflows/ci.yml?query=branch%3Amain+event%3Apush) to a folder you will keep.
2. In `chrome://extensions`, turn on Developer mode and [load the unpacked folder](https://developer.chrome.com/docs/extensions/get-started/tutorial/hello-world#load-unpacked) containing `manifest.json`. Open **route-kit WebRTC** and choose **Limit non-proxied UDP**. Keep Developer mode on while using the unpacked extension. Check the confirmation, reload tabs, then retest on the same network and try a call.
3. To undo, choose **Remove this override** and reload tabs. If a policy or another extension controls the setting, check there first. If you prefer to leave Developer mode off, use the separate profile below.

1. 先检查[扩展目录](scripts/chrome-webrtc-extension)里的三个文件。可直接使用本仓库的这个目录，或在[主线 CI](https://github.com/humaux/route-kit/actions/workflows/ci.yml?query=branch%3Amain+event%3Apush)成功记录中下载 `route-kit-webrtc-extension`，解压到固定目录。
2. 打开 `chrome://extensions`，开启开发者模式，点「加载已解压的扩展程序」，选择含 `manifest.json` 的目录。打开 **route-kit WebRTC**，点「限制非代理 UDP」。使用解压版期间保持开发者模式开启。确认已生效后刷新网页，在同一网络复测并试一次通话。
3. 要恢复原设置，点「撤销此扩展的设置」并刷新网页。如果由策略或其他扩展管理，请先检查相应设置。希望保持开发者模式关闭时，可选下方独立窗口。

The extension only requests [privacy](https://developer.chrome.com/docs/extensions/reference/api/privacy). Installation leaves WebRTC unchanged. The switch applies to this regular desktop profile and can affect calls. It does not configure a proxy, force mDNS or cover other apps, phones or incognito windows.

扩展只申请 [privacy 权限](https://developer.chrome.com/docs/extensions/reference/api/privacy)，安装时不改 WebRTC。开关只影响当前桌面普通配置，可能影响通话。它不设置代理、不强制 mDNS，也不覆盖其他应用、手机或无痕窗口。

<a name="chrome-webrtc"></a>

### Desktop Chrome in a separate profile / 桌面 Chrome 独立窗口

Start your proxy client. Save the matching launcher from this repository and review it before running. It opens a fresh desktop profile with [non-proxied WebRTC UDP disabled](https://developer.chrome.com/docs/extensions/reference/api/privacy#property-WebRTCIPHandlingPolicy). With no arguments, make sure your system proxy or VPN covers Chrome. The launcher leaves your regular profile and system settings unchanged.

先启用代理客户端。从下表保存对应脚本，检查内容后在下载目录运行。脚本只在新建的独立配置中限制 WebRTC 直接发出 UDP，不改日常配置和系统设置。无参数启动时，请确认系统代理或 VPN 已覆盖 Chrome。手机不适用。

| Desktop / 桌面系统 | Launcher / 脚本 | Run / 运行 |
|---|---|---|
| Windows | [chrome-webrtc.cmd](scripts/chrome-webrtc.cmd) | `.\chrome-webrtc.cmd` |
| macOS / Linux | [chrome-webrtc.sh](scripts/chrome-webrtc.sh) | `sh ./chrome-webrtc.sh` |

**Local HTTP proxy.** If only the local proxy is running, use `.\chrome-webrtc.cmd --proxy-port 7890` on Windows or `sh ./chrome-webrtc.sh --proxy-port 7890` on macOS/Linux. Replace `7890` with the client's HTTP or mixed port (1–65535, no leading zeros). This sets [one HTTP proxy](https://chromium.googlesource.com/chromium/src/+/HEAD/net/docs/proxy.md#manual-proxy-settings) on loopback for this instance, with no direct fallback in the proxy list. A wrong port can break browsing. Check the client and restart the launcher with the correct port. WebRTC still needs its separate UDP restriction.

**只开了本机代理时**，Windows 运行 `.\chrome-webrtc.cmd --proxy-port 7890`，macOS 或 Linux 运行 `sh ./chrome-webrtc.sh --proxy-port 7890`。把示例数字换成客户端实际的 HTTP 或混合端口（1–65535，无前导零），不要填 SOCKS 专用端口或订阅链接。这个窗口只指定本机回环 HTTP 代理，代理列表没有直连回退。端口填错可能打不开网页，请核对端口后重新运行。WebRTC 另由独立配置限制非代理 UDP。

Check the HTTPS exit and ICE candidates in the new window before using it. Keep the network and node fixed. A direct public address warrants stopping to check coverage. No candidates alone are inconclusive. Browser versions or managed policies may affect the result. Test calls and games. To revert, close this instance and launch normally. The printed temporary folder can retain browsing data. Remove only that folder after Chrome exits.

先在新窗口核对网页出口和 ICE 候选，复测时保持网络、节点不变。发现直连公网地址就先停用并检查接管范围。没有候选仍不足以判定安全。浏览器版本或管理策略可能影响结果，注意复测通话和游戏。回退时关闭这个实例，按原方式启动。终端显示的临时目录可能保留浏览数据，退出后只清理本次创建的目录。

With `--proxy`, `doctor` links here. Its `scripts/` commands assume you are in the repository root. If you downloaded just the CLI, save the launcher above and run it from its download folder. CI checks the launcher's generated profile and proxy flag in headless Chrome against a local HTTP receiver and a STUN receiver. CI also reopens the same temporary profile with the same proxy flag and repeats both checks without rewriting its preferences. Both direct and proxied page tests require a working default STUN control, then complete ICE gathering with zero local requests in each fresh protected profile before navigation. Only CI runs these checks. The separate public ICE diagnostic retains an unrestricted control that can expose the runner's direct address.

`doctor --proxy` 输出中的 `scripts/` 路径以仓库根目录为准。只下载了 CLI 时，保存上表中的脚本，在下载目录运行。CI 以无头 Chrome 加载启动器生成的配置和代理参数，同时检查本地 HTTP 与 STUN 接收端。另用相同的代理参数重开原临时配置，再测两项，全程不重写偏好。直连与代理实访都先验证默认配置能发出 STUN 请求。每个站点使用独立的防护配置，访问前须在同一配置内完成 ICE 采集且本地收包为零。这些检查只在 CI 运行。单独的公网 ICE 诊断保留未限制的对照组，可能暴露测试机直连地址。

`doctor` reads `mihomo.tun_enabled` and `mihomo.webrtc_guard_listed` from the selected controller. Missing evidence is `null`. A listed reject rule can be bypassed by the selected mode or an earlier rule. Neither field establishes OS VPN coverage or actual browser UDP delivery.

### Choosing an AI node per client

| Client | AI traffic goes to | Can pick a dedicated AI node? |
|---|---|---|
| ProjectClash / FlClash / Clash Verge Rev and other Mihomo clients (`route-kit-mihomo.js`) | `route-kit-ai` select group (first member `route-kit`) | Yes: select a node inside `route-kit-ai` |
| Surge (`route-kit-surge.sgmodule`) | the policy named by the `ai` argument (required, no default) | Yes: set `ai` to a policy group |
| sing-box | `ai` selector outbound (default member `proxy`) | Yes: switch the `ai` selector |
| Shadowrocket (`route-kit-shadowrocket.conf`) | `PROXY` | No, not verified in official docs |
| v2rayN / v2rayNG (`route-kit-v2rayn-routing.json`) | `proxy` outbound | No: routing JSON can only reference existing outbound tags |

## Claude telemetry

`ai-block` rejects exact third-party telemetry hosts (Datadog, Sentry, Fathom, `statsig.anthropic.com`). First-party telemetry paths on `claude.ai` and `api.anthropic.com` share the main API domains and cannot be blocked by hostname.

For Claude Code, add these environment variables to `~/.claude/settings.json` under `env` (source: [Claude Code Data Usage](https://docs.claude.com/en/docs/claude-code/data-usage)):

```json
{
  "env": {
    "DISABLE_TELEMETRY": "1",
    "DISABLE_ERROR_REPORTING": "1",
    "DISABLE_FEEDBACK_COMMAND": "1",
    "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
    "CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY": "1"
  }
}
```

Environment variables alone do **not** disable every Datadog channel. Per the Claude Code 2.1.196 opt-out matrix ([reverse-engineering analysis](https://gist.github.com/AdnaneKhan/7a2040bcdebdc923ef73a19f8831132d)):

| Channel | Endpoint | `DISABLE_ERROR_REPORTING` | `DISABLE_TELEMETRY` / `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` / `DO_NOT_TRACK` |
|---|---|---|---|
| First-party usage stats | `api.anthropic.com/api/event_logging/v2/batch` | No effect | Disables |
| Datadog error reporting | `browser-intake-us5-datadoghq.com` | Disables | Disables |
| Datadog event intake | `http-intake.logs.us5.datadoghq.com` | **Cannot disable** | **Cannot disable** (controlled by Anthropic server-side flag, off by default) |

- Use environment variables **together with** `ai-block`: the Datadog event intake channel (`http-intake.logs.us5.datadoghq.com`) can only be blocked by `ai-block`.
- The matrix above reflects Claude Code 2.1.196; newer versions may change behavior—verify against live client logs.
- The **Claude in Chrome** extension loads `cdn.segment.com` and the Datadog SDK ([anthropics/claude-code#51691](https://github.com/anthropics/claude-code/issues/51691)); it is not controlled by Claude Code environment variables, and those hosts are blocked by upstream `reject` and `ai-block`.
- **Claude Desktop** 18.19841.0 and later send crash reports to `claude.ai`, so blocking Sentry only affects older versions ([Claude Desktop Telemetry](https://claude.com/docs/third-party/claude-desktop/telemetry)). Managed configuration exposes `disableEssentialTelemetry` and `disableNonessentialTelemetry`; `route-kit posture` does not modify these settings.

Known side effects:
- Disabling telemetry may also disable feature-flag evaluation, so some features may be unavailable (per official docs).
- Blocking telemetry domains at the network layer can cause Claude Code to display `offline` ([anthropics/claude-code#1805](https://github.com/anthropics/claude-code/issues/1805)) or trigger retry loops ([anthropics/claude-code#85707](https://github.com/anthropics/claude-code/issues/85707)).

## Cleaning the local Claude environment

`route-kit claude-clean` deletes the data Claude Code and Claude Desktop wrote on this machine and keeps what you wrote or installed, which leaves them close to a freshly installed state. It is a privacy cleanup, not a way around a ban: it only deletes local data, and the official client generates new identifiers on its own. **Deletion cannot be undone**, so check the plan first.

The executable includes its version's cleanup paths, protected paths and browser domains. You can run `route-kit claude-clean plan` from any directory. To override all three lists, pass `--data <dir>` to the subcommand. The directory must contain `claude-paths.json`, `claude-protected.json` and `claude-browser-domains.json`. An error loading any file stops the command.

Three layers, all cleaned by default (`--level low|medium|high|all`):

| Layer | Contents |
|---|---|
| low | Regenerable caches and logs (`~/.claude/cache`, `shell-snapshots`, `usage.jsonl`, `child-logs`, ...) |
| medium | Session transcripts, prompt history, file history, plans, tasks, automatic project and agent memory, preferences and usage records inside `~/.claude.json`, and the whole `~/.claude/projects` directory (including `subagents/` and `tool-results/`) |
| high | Identity and account fields in `~/.claude.json`, keychain credentials, old client backups, remote-settings and policy caches, Claude Desktop data including Cowork sessions and VM images |

- Run `plan` first: it prints the total count and size, the count and size per layer, how much of it is Cowork, and the entries it did not recognize. `--verbose` lists every step. `plan --json` and `apply --json` without `--apply` print the same single JSON document for the same options. Only the `apply` subcommand accepts `--apply`, `--yes` and `--skip-process-check`. The summary starts with a warning that the deletion cannot be undone.
- `apply --apply` deletes the targets directly, without a backup or the trash. Older versions created backup batches. The current `claude-clean` has no `restore` or `purge-backup`. Review verified batches slated for deletion with `plan --level high`. For custom backup locations, add `--old-backups <dir>` for each directory to both the preview and the apply command. Editing `~/.claude.json` writes a temporary file (mode `0600`) in the same directory and atomically replaces the original, so no old copy is left behind.
- Deleting is not secure erasure: the space is simply freed and the blocks may still be recoverable. Turn on FileVault (macOS) or BitLocker (Windows) if you need the freed space to stay unreadable.
- Scan warnings go to stderr before execution. In a terminal, every layer lists the targets, layers and sizes before asking you to type `CONFIRM`, even with `--yes`. Any other answer cancels the run. Non-interactive runs require `--yes`. You cannot combine it with `--skip-process-check`, which always requires a terminal.
- If a step fails, `apply` stops and exits with status 1. The failed step may have made partial changes. With `--json`, stdout lists completed steps in `deleted`, the failed step in `failure.step` and the remaining steps in `failure.unexecuted`. Prompts and diagnostics go to stderr.
- The high layer checks old route-kit backup directories against their original `manifest.json` and contents. It leaves ambiguous batches alone. The medium layer skips scratch directories whose ownership it cannot verify as yours.
- Login credentials are deleted and you sign in again afterwards.
- Browser cleanup is manual. At every level, `plan.browsers` reports detected browser profiles. The `plan.guided` array is empty at `low` and `medium`. Only `high` and `all` include manual steps. If only manual steps remain, a confirmed run returns `deleted: []` and lists the pending work in `plan.guided`. The program lists the installed profiles and, for each one, prints the steps plus a direct address (`chrome://settings/content/all`, `edge://settings/content/all`, `brave://settings/content/all`, `about:preferences#privacy`) or, for Safari, the menu path: sign out at claude.ai, clear the Claude domains in the browser site-data settings, then remove the Claude in Chrome extension. It never reads or writes browser files, and it does not clear `google.com` or `apple.com`, because that would sign you out of every Google or Apple service.
- `CLAUDE_CONFIG_DIR` or `--config-dir <dir>` changes which directory is cleaned: the `~/.claude` entries, the protected paths and `~/.claude.json` all move with it, and the flag wins over the environment variable. `plan` starts with `config dir: <path> (<source>)`. On macOS with a non-default directory the keychain entry may be named differently, so the program lists it as a manual step instead of deleting it.
- `~/.claude.json` keeps **9 keys**: your global `mcpServers` and the migration and update markers (`migrationVersion`, `*MigrationComplete`, `fable5ToFableAliasMigrationTimestamp`, `installMethod`, `autoUpdatesProtectedForNative`, `officialMarketplaceAutoInstalled`, `officialMarketplaceAutoInstallAttempted`). Everything else is treated as written by Claude: 19 identity and account fields at the high layer (including `oauthAccount`, `anonymousId`, `extraUsage`, `metrics`), 44 whole keys at the medium layer (including `theme` and `autoUpdates`) plus one separate rule for subkeys in `projects`, 8 regenerable caches at the low layer. A key that is not on that list is removed at the medium layer and named in the plan.
- Inside `projects`, every project keeps only its six MCP subkeys (`mcpServers`, `enabledMcpServers`, `disabledMcpServers`, `enabledMcpjsonServers`, `disabledMcpjsonServers`, `mcpContextUris`). Usage records, `allowedTools` and the trust record are removed at the medium layer, and a project is dropped entirely once none of the six is left non-empty, so the plan reports how many projects kept their MCP servers and how many were dropped. `~/.claude/.claude.json`, the older copy of the same file, follows the same rules; when `CLAUDE_CONFIG_DIR` makes both point at one file it is cleaned once.
- The whole `~/.claude/projects` directory is cleaned at the medium layer, which also covers the `subagents/`, `tool-results/`, `*.jsonl.superseded-*` and `*.orphaned-*.jsonl` files that a per-file pattern missed, and it makes Claude forget the notes it wrote about your projects. A project's own `.claude/agent-memory/` belongs to the project directory and is left alone. The official client can clear a single project with `claude purge <path>`.
- Account and organization UUIDs are assigned by the server. Removing the local copy only drops this machine's copy and the sign-in state; signing in with the same account returns the same UUIDs.
- `settings.json` backups (`settings.json.bak*`) are only counted and named in the plan, never read or deleted: they can hold API keys.
- `plan` also reports whether `CLAUDE_CODE_SKIP_PROMPT_HISTORY` is set (new sessions are then not written to disk, and `--resume` and `--continue` stop working), the `cleanupPeriodDays` value from `settings.json`, and the `desktopSessionCleanupPeriodDays` value that controls how long Claude Desktop and Cowork keep their session records. It reads only those keys and changes neither. A missing file uses both client defaults. In a readable settings object, each missing key uses its own default, each invalid value is unknown, and each valid value is reported. If the file cannot be read as a settings object, both periods are unknown. See `plan.warnings` for details.
- It never touches `settings.json`, `settings.local.json`, `CLAUDE.md`, `keybindings.json`, `skills/`, `plugins/`, `agents/`, `hooks/`, `commands/`, `rules/`, `output-styles/`, `workflows/`, `themes/`, any project directory, or the Claude Desktop application.
- It does not change the timezone or the telemetry environment variables. Use `posture` for the timezone and the `env` block above for telemetry.
- If Claude Code or Claude Desktop is running, `apply` refuses to start. When neither `ps` nor `lsof` can list processes it stops and explains why; only then can `--skip-process-check` continue, and it still needs `CONFIRM`.

Browser detection covers the macOS profile directories today. The data file has no Linux or Windows browser paths yet, so the plan reports no browsers there.

## Using a release

Pin a release tag rather than tracking `main`. Each release is immutable and has a `SHA256SUMS` file. A numeric suffix distinguishes releases on the same UTC date.

```text
https://github.com/humaux/route-kit/releases/download/<tag>/<asset>
```

Replace `<tag>` with a tag from the Releases page. Assets are named `<client>-<set>.<ext>`, for example `mihomo-ai.mrs`, `surge-ai.txt`, `sing-box-ai.srs`.

Verify a download:

```sh
curl -fsSLO https://github.com/humaux/route-kit/releases/download/<tag>/SHA256SUMS
curl -fsSLO https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-ai.mrs
sha256sum -c SHA256SUMS --ignore-missing
```

### Mihomo / Clash family (ProjectClash / Clash Verge Rev / FlClash / Clash Party / Clash Nyanpasu)

Copy **one** of these URLs into the override script manager. Keep the node subscription separate.

| Client | Where to add the script | Updating it |
|---|---|---|
| ProjectClash (macOS) | Override library → Add from link → Script. Use the small online script. | Refresh the script manually. The reviewed importer limits downloads to 1 MiB. |
| FlClash 0.9.5 (Windows / Android), 0.9.6 (Android) | Scripts → Import URL. Attach it to a regular profile. If external sets fail, try the bundled URL. Android tests used a local mirror on emulators only. | Refresh the remote script or enable resource updates. Custom profiles can skip overrides. |
| Clash Party 2.0.5 | Paste the URL ending in `.js` on the Overrides page and enable it for your profile. | Refresh the override manually. |
| Clash Nyanpasu 2.0.1 | Import a remote JavaScript transform and add it to your profile chain. | Refresh manually or schedule remote updates. |
| Clash Verge Rev | Open the script link and paste its contents into the profile script editor. The subscription field expects YAML. | Replace the script text when upgrading. |

- Online, nine external sets · `https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`
- Bundled, nine inline sets · `https://github.com/humaux/route-kit/releases/latest/download/route-kit-flclash.js`

For a fixed version replace `latest/download` with `download/<tag>`. Refreshing a pinned link keeps that version. The online script also pins its nine providers to its own release. Check the [client evidence](docs/adr/0002-client-distribution.md#4-客户端实测表) before relying on automatic updates.

Both scripts load 9 `rk-` rule-providers and keep your existing groups and proxies in `route-kit`. The `route-kit-ai` group follows it by default. You can select a separate node for AI traffic.

The shared routing policy sets the 10-rule first-match order for all clients. The sequence is `private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`, then a default proxy. The two Mihomo scripts add four UDP safeguards after the corresponding proxy rules, for 14 entries in total.

**If calls or games stop connecting**, check the selected node's UDP support. In rule mode, if Mihomo skips a proxy rule because the selected node cannot carry UDP, the script rejects that datagram before it can fall through to a direct route. This includes ports outside the ten-port guard. Select a UDP-capable node and retry with a new connection. An explicit direct route still goes direct. Browser traffic outside the tunnel needs separate browser protection.

The script enables sniffing only when the subscription omits `sniffer`. It leaves `dns` unchanged. See [ADR-0004](docs/adr/0004-dns-split-research.md) for the `fake-ip` recommendation and its device validation limits.

**Slow first connection.** Check the matched rule and exit in the connection log. Switching proxy nodes cannot speed up a `DIRECT` connection. If a script URL times out, keep the working script. If the client can download through the active proxy, try the same URL with a working subscription connected. HTTP 200 alone does not establish a complete download. When checking a downloaded copy, compare its SHA-256 against the same tag's `SHA256SUMS` before replacing the working script.

1. Note the selections in `route-kit` and `route-kit-ai`. Test groups can have different members and probe URLs. At startup an existing `url-test` group can use its first node while checks run. Open a new connection to the same site at startup and again after the checks finish. Reusing an open connection can hide a change of exit.
2. In `route-kit`, try another existing test group or pin a node that works well for your sites. Compare the first request again after restarting the profile. Check that the client kept your selection.
3. If AI traffic gets slower, test a separate node in `route-kit-ai` against each AI service you use. The same node may improve one service and slow another. Select `route-kit` there to follow the main group again, or restore both original selections.

#### Manual Mihomo profile

If you cannot use a JS override in Clash Meta for Android (CMFA), OpenClash or legacy Clash for Windows, first check that your core supports these provider formats. This excerpt shows four of the nine sets. Replace `<tag>` with one release tag and `PROXY` with an existing policy. Add the omitted providers and insert their rules in [table order](#rule-sets) before your proxy fallback.

On compatible cores, `payload` supplies the ten port rules while the first download is pending. The guard only sees traffic that reaches the core. The local exception takes precedence even on guarded ports.

```yaml
rules:
  - DOMAIN,my-own-host.example.com,DIRECT   # your rules go first
  - RULE-SET,rk-private,DIRECT
  - RULE-SET,rk-webrtc-guard,REJECT
  - RULE-SET,rk-ai,PROXY
  - RULE-SET,rk-reject,REJECT

rule-providers:
  rk-private:
    type: http
    behavior: domain
    format: mrs
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-private.mrs"
    interval: 86400
  rk-webrtc-guard:
    type: http
    behavior: classical
    format: text
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-webrtc-guard.list"
    payload:
      - DST-PORT,19302
      - DST-PORT,19303
      - DST-PORT,19304
      - DST-PORT,19305
      - DST-PORT,19306
      - DST-PORT,19307
      - DST-PORT,19308
      - DST-PORT,19309
      - DST-PORT,3478
      - DST-PORT,5349
    interval: 86400
  rk-ai:
    type: http
    behavior: domain
    format: mrs
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-ai.mrs"
    interval: 86400
  rk-reject:
    type: http
    behavior: domain
    format: mrs
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-reject.mrs"
    interval: 86400
```

### FlClash on Windows — slow first page after launch or an update

Use **Import URL** with the bundled link above. Keep the previous script until the download succeeds and select only one override. If the script download times out, retry the link on a stable connection. The bundled script (up to 3.25 MiB) unpacks all nine sets before the first request. No separate downloads are needed. Check the matched rule on a new connection. Inline sets do not appear in the external downloads list.

If you keep the smaller `route-kit-mihomo.js` with external providers, follow these checks.

Open the connection details for the slow page. If a domestic host such as `www.toutiao.com` uses `MATCH` and the `route-kit` proxy, check the rule-provider downloads. Refresh failed sets and try a new connection after all nine have loaded. An empty `rk-reject` can also send requests that should be blocked to the default proxy.

The online script supplies 13 exact hostnames while `rk-direct` is loading on the FlClash 0.9.5 Windows core. A count of 13 means the full list is still missing. Other cores may ignore this initial list. [Windows test details](docs/adr/0002-client-distribution.md#4-客户端实测表)

### FlClash: downloads get slow when domestic and overseas traffic run together

Domestic direct traffic and proxied traffic share one uplink. Overseas nodes have high latency, so when bandwidth is tight the proxied side usually degrades first. In TUN mode, direct traffic also passes through FlClash, so the phone's CPU can become the bottleneck.

Suggested settings:

- **Access control** → app access control, in blacklist mode: select the apps that are domestic-only (app stores, video, music). The app describes this mode as “Selected apps are excluded from the VPN”, so those apps never enter FlClash. Keep browsers and apps that need WebRTC protection off this list.
- **Stack mode** (in the network config page): if it is currently `gvisor`, try `system` or `mixed`.

To find the slow connection, open the connections page, pick the slow connection, and check which rule it matched and which outbound it used.

Setting names were checked against `arb/intl_en.arb` and `arb/intl_zh.arb` in [concord-net/FlClash](https://github.com/concord-net/FlClash) on 2026-12-11, and `stackMode` is defined in `lib/views/config/network.dart`. Menu paths differ between releases; if a name does not match your build, follow the client UI.

### Shadowrocket and Surge

- Shadowrocket · Add a configuration by URL and select configuration routing. `https://github.com/humaux/route-kit/releases/latest/download/route-kit-shadowrocket.conf`
- Surge · Install a module by URL. Set both `proxy` and `ai` to existing policies. They can use the same policy. `https://github.com/humaux/route-kit/releases/latest/download/route-kit-surge.sgmodule`

This manual **Surge** excerpt shows five of the nine sets. Replace `<tag>` with one release tag and `<your-proxy-group>` with an existing policy. Insert the omitted sets in [table order](#rule-sets) before `FINAL`.

For **Shadowrocket**, change every `DOMAIN-SET` to `RULE-SET` and use `PROXY` for `<your-proxy-group>`. Both clients use `RULE-SET` for the guard.

```ini
[Rule]
DOMAIN,my-own-host.example.com,DIRECT
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-private.txt,DIRECT
RULE-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-webrtc-guard.list,REJECT
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-ai.txt,<your-proxy-group>
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-reject.txt,REJECT
RULE-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-cn-ip.list,DIRECT,no-resolve
FINAL,<your-proxy-group>
```

### sing-box 1.14+

Merge this route fragment into your profile. Keep existing local rules you need ahead of these rules. Define `direct`, `proxy` and an `ai` selector that defaults to `proxy`. Keep `{tag}` literal for sing-box to expand. If rule downloads return EOF, try HTTP/1 as shown. Omit `http_client` for the default transport. Neither transport guaranteed a successful download on the test network. The setting only affects rule downloads.

```json
{
  "route": {
    "rule_set": [{
      "type": "remote",
      "tag": ["private", "webrtc-guard", "ai-block", "ai", "ai-ip", "reject", "proxy", "direct", "cn-ip"],
      "format": "binary",
      "url": "https://github.com/humaux/route-kit/releases/latest/download/sing-box-{tag}.srs",
      "http_client": { "version": 1 }
    }],
    "rules": [
      {"rule_set": ["private"], "action": "route", "outbound": "direct"},
      {"rule_set": ["webrtc-guard"], "action": "reject"},
      {"rule_set": ["ai-block"], "action": "reject"},
      {"rule_set": ["ai"], "action": "route", "outbound": "ai"},
      {"rule_set": ["ai-ip"], "action": "route", "outbound": "ai"},
      {"rule_set": ["reject"], "action": "reject"},
      {"rule_set": ["proxy"], "action": "route", "outbound": "proxy"},
      {"rule_set": ["direct"], "action": "route", "outbound": "direct"},
      {"rule_set": ["cn-ip"], "action": "route", "outbound": "direct"}
    ],
    "final": "proxy"
  }
}
```

### v2rayN and v2rayNG

Pin all three URLs to the same release before importing. Replace `latest/download` with the same `download/<tag>` in each URL. Refresh all three together and export your rules before replacing them.

- GeoSite · `https://github.com/humaux/route-kit/releases/latest/download/route-kit-geosite.dat`
- GeoIP · `https://github.com/humaux/route-kit/releases/latest/download/route-kit-geoip.dat`
- Routing · `https://github.com/humaux/route-kit/releases/latest/download/route-kit-v2rayn-routing.json`

In v2rayN 7.25.6 keep both custom files beside the stock data files. Import the JSON URL in a dedicated routing rule set. In v2rayNG 2.3.15 add both data URLs under resource files, use the complete file names as remarks and download the resources. Import the JSON **contents** from the clipboard. See [replacement and backup details](docs/adr/0002-client-distribution.md#v2rayn-和-v2rayng-导入).

## Commands

The CLI is built into each release as `route-kit-<tag>-<os>-<arch>`.

- `route-kit build --lock upstream.lock --ai data/sets/ai.json --ai-block data/sets/ai-block.json --ai-ip data/sets/ai-ip.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --out dist` fetches the pinned upstreams and writes all client formats.
- `route-kit verify --lock upstream.lock --ai data/sets/ai.json --ai-block data/sets/ai-block.json --ai-ip data/sets/ai-ip.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --samples data/samples/first-match.json` checks the first-match regression table. An empty table is an error.
- `route-kit doctor [--mihomo <url>] [--secret <token>] [--proxy <url>] [--dns-host <host>] [--stun <hosts>] [--lock upstream.lock --ai data/sets/ai.json --ai-block data/sets/ai-block.json --ai-ip data/sets/ai-ip.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --samples data/samples/first-match.json] [--raw] [--json]` runs a read-only check of dual-source egress location/timezone alignment, DNS fake-ip, IPv6 egress, WebRTC STUN leak candidates, OS location-services status, and Mihomo controller status (IPs redacted to prefix by default). Without `--proxy`, the system DNS check defaults to `api.anthropic.com` and STUN to `stun.l.google.com:19302,stun.cloudflare.com:3478`. With a nonempty `--proxy`, the defaults become `dns_skipped=true` and `webrtc.status=skipped`. Enable each separately with `--dns-host <host>` or `--stun <host:port,...>`. Both probes run outside the CLI proxy. The resolver can see the query and STUN servers can see the UDP source. An empty STUN list disables the probe. `--raw` only affects output. Other requests such as resolving the proxy hostname may still use DNS. Supplying any first-match input requests verification. Input errors name the failing option or upstream stage without printing the file path or its contents. Doctor prints the full report and exits with status 1 on a sample mismatch, an empty or null sample table, missing required input, or failure to load or assemble rules or samples.
- `route-kit posture plan [--proxy <url>] [--json]` prints the timezone/location posture plan without changing the system.
- `route-kit posture apply [--proxy <url>] [--backup posture-backup.json] [--apply] [--force] [--yes]` previews changes by default. With `--apply`, review the system changes and type `CONFIRM` at the terminal. For non-interactive use, pass `--apply --yes`. The tool saves the original settings before the first change (`0600` on Unix) and logs each step to stderr. `--force` allows overwriting the backup and still requires confirmation.
- `route-kit posture restore --backup posture-backup.json` restores system posture from a backup file.
- `route-kit claude-clean <plan|apply> [--level low|medium|high|all] [--data <dir>] [--config-dir <dir>] [--json] [--apply] [--yes] [--old-backups <dir>] [--skip-process-check] [--verbose]` deletes the local Claude Code and Claude Desktop data; see [Cleaning the local Claude environment](#cleaning-the-local-claude-environment).
- `route-kit version` prints the release tag.

See [ADR-0001](docs/adr/0001-scope-architecture-boundaries.md) for architecture and boundaries, and [ADR-0002](docs/adr/0002-client-distribution.md) for how each client family imports a single entry file.

## Own rules

route-kit has no override layer. Put your own rules in your client config **before** the route-kit rule sets, or fork the repository.

## Development

Builds and tests run only in CI (`.github/workflows/ci.yml`). Do not run `go build` or `go test` locally; see [AGENTS.md](AGENTS.md).

The `native` job runs Mihomo, sing-box and Xray against local receivers. On an Android x86_64 emulator, CI launches FlClash and v2rayNG and checks that v2rayNG imports and exports all 10 routing rules in order. The import also checks that old locked rules stay first and an old unlocked rule disappears. This test leaves the VPN off. On `main` and manual runs, CI checks public release links separately from the current build. The separate Xray test checks outbound tags through local SOCKS. Only the protected subscription job uses the live subscription for requests and browser visits. Manual runs also visit eight public sites without a subscription. Compare timings within one runner and site. A desktop result cannot predict phone latency.

The protected job reports `first-explicit-proxy-request` for the initial exit check, before the browser visits. Times are cumulative milliseconds to the local proxy connection, TLS handshake, first byte and completion. Retries, ambiguous route counts and missing timings are excluded. `priorProxyRoute` reports whether earlier log lines show a proxy route (`observed`), show none (`unobserved`) or provide insufficient evidence (`unknown`). Background checks may warm a connection without leaving a route record.

## 简介（中文）

route-kit 提供四样东西：

1. **规则**：`private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`，按此首条命中顺序校验后发布（`ai-block` 与 `ai` 排在 `reject` 前）。
2. **doctor** 只读检查双源出口位置与时区、DNS Fake-IP、HTTP 客户端的 IPv6 出口、STUN 映射、系统定位服务与 Mihomo 控制器状态，默认脱敏为前缀。
3. **posture** 按出口 IP 调整系统时区和自动时区、定位设置。默认只显示计划。执行 `posture apply --apply` 时先核对可能需要管理员权限的步骤，在终端输入 `CONFIRM`。非交互脚本须传 `--apply --yes`。确认后先写备份（Unix 权限为 `0600`），再逐项向标准错误输出原值、目标值和结果。`--force` 允许覆盖已有备份，仍需确认。可用 `posture restore` 恢复。
4. **claude-clean**：删掉 Claude Code 和 Claude Desktop 自己写的数据，保留你自己写的或安装的配置（MCP、skills、plugins、hooks 等），效果接近刚安装；默认只出计划，`--apply` 才执行，直接删除不备份，三层都要输入 `CONFIRM`。

使用方法：在客户端配置里固定某个 release tag 的地址（上文示例），并在 route-kit 规则之前放自己的规则。校验下载文件用 `SHA256SUMS`。同一天多次发布用后缀区分（`vYYYY.MM.DD.N`），下一版用下一个日期。上游数据每天自动检查，有变化会自动发版；用固定 tag 地址的用户需要换到新 tag 才能拿到新数据。

### 清理 Claude 本机环境（claude-clean）

`route-kit claude-clean` 删掉 Claude Code 和 Claude Desktop 自己写的数据，保留你自己写的或安装的配置，效果接近刚安装。它是隐私清理，不是用来规避封禁的：只删除本地数据，新的标识由官方客户端自己生成。**删除不能恢复**，所以先看计划再动手。

可执行文件内置同版本的清理路径、保护路径和浏览器域名清单，可在任意目录运行 `route-kit claude-clean plan`。要替换三份清单，可给子命令传 `--data <目录>`。该目录须同时提供 `claude-paths.json`、`claude-protected.json` 和 `claude-browser-domains.json`，任一文件加载出错，命令就会终止。

三层，默认全部清理（`--level low|medium|high|all`）：

| 层 | 内容 |
|---|---|
| low | 可再生缓存和日志（`~/.claude/cache`、`shell-snapshots`、`usage.jsonl`、`child-logs` 等） |
| medium | 会话记录、输入历史、文件修改历史、计划、任务、自动记忆、`~/.claude.json` 里的偏好和使用记录，以及整个 `~/.claude/projects` 目录（含 `subagents/`、`tool-results/`） |
| high | `~/.claude.json` 里的身份与账号字段、钥匙串登录凭据、旧备份、remote-settings 和 policy 缓存、Claude Desktop 数据（含 Cowork 会话和虚拟机镜像） |

- 先跑 `plan`：输出总条数和总大小、每层的条数和大小、Cowork 占多少、有哪些条目没被识别。加 `--verbose` 逐条列出。参数相同时，`plan --json` 和不带 `--apply` 的 `apply --json` 输出相同的单份 JSON。只有 `apply` 子命令接受 `--apply`、`--yes` 和 `--skip-process-check`。汇总第一行会提醒“本次删除不可恢复”。
- `apply --apply` 直接把目标删掉，不放进备份目录，也不进废纸篓。旧版生成过备份批次，现行 `claude-clean` 已移除 `restore` 和 `purge-backup`。用 `plan --level high` 查看通过核验、将被删除的历史批次。若曾自定义备份目录，预览和执行时都要为每个目录加上 `--old-backups <dir>`。改 `~/.claude.json` 时在同一目录写临时文件（`0600`），再原子替换原文件，不留旧版本。
- 删除只是从文件系统移除，不等于安全擦除，被释放的块可能还能被恢复。需要保证释放的空间读不回来就开 FileVault（macOS）或 BitLocker（Windows）。
- 执行前，扫描警告写入标准错误。在终端里，三层都会先逐项列出目标、层级和大小。即使带了 `--yes`，也要输入完整的 `CONFIRM`，其他输入会取消执行。非交互运行必须加 `--yes`。跳过进程检查的 `--skip-process-check` 只能在终端里确认，不能与 `--yes` 合用。
- 如果某一步失败，`apply` 会立即停止，退出码为 1。失败步骤可能已经做了部分改动。使用 `--json` 时，标准输出中的 `deleted` 列出已完成步骤，`failure.step` 标明失败步骤，`failure.unexecuted` 列出未执行步骤。提示和错误信息写入标准错误。
- high 层会核对旧版 route-kit 备份目录、原有的 `manifest.json` 和目录内容，无法确认的批次会保留。medium 层只清理能确认归当前用户所有的临时工作目录。
- 登录凭据直接删掉，删完重新登录一次。
- 浏览器需要手动清理，`plan.browsers` 在各层都列出检测到的浏览器配置文件。`low` 和 `medium` 的 `plan.guided` 为空数组，只有 `high` 和 `all` 提供手动步骤。如果只剩手动步骤，确认执行后 `deleted` 为空数组，`plan.guided` 列出待办步骤。程序列出装了哪些浏览器和几个配置文件，每个都给出直达地址（`chrome://settings/content/all`、`edge://settings/content/all`、`brave://settings/content/all`、`about:preferences#privacy`），Safari 给菜单路径；步骤是先在 claude.ai 退出登录，再在站点数据设置里清掉 Claude 的几个域名，最后移除 Claude in Chrome 扩展。程序不读写浏览器文件，也不会清 `google.com`、`apple.com`，那样会让所有 Google 或 Apple 服务退出登录。
- `CLAUDE_CONFIG_DIR` 或 `--config-dir <dir>` 可以换一个要清理的目录：`~/.claude` 下的条目、保护路径和 `~/.claude.json` 都跟着换根（设了 `CLAUDE_CONFIG_DIR` 后 `.claude.json` 也在该目录下，见官方文档 `claude-directory`），参数优先于环境变量。`plan` 第一行是 `config dir: <路径>（来源）`。macOS 上换了非默认目录时，钥匙串条目名可能不同，程序只把它列为手动步骤，不删。
- `~/.claude.json` 只保留 **9 个键**：你自己的全局 `mcpServers`，以及迁移和更新标记（`migrationVersion`、各 `*MigrationComplete`、`fable5ToFableAliasMigrationTimestamp`、`installMethod`、`autoUpdatesProtectedForNative`、`officialMarketplaceAutoInstalled`、`officialMarketplaceAutoInstallAttempted`）。其余都按“Claude 写的”处理：high 层 19 个身份与账号字段（含 `oauthAccount`、`anonymousId`、`extraUsage`、`metrics`），medium 层删除 44 个整键（含 `theme`、`autoUpdates`），另有 1 项 `projects` 子键规则，low 层 8 个可重新生成的缓存。不在清单里的键按 medium 层删除，并在计划里列出键名。
- `projects` 里每个项目只保留 6 个 MCP 子键（`mcpServers`、`enabledMcpServers`、`disabledMcpServers`、`enabledMcpjsonServers`、`disabledMcpjsonServers`、`mcpContextUris`）。使用记录、`allowedTools` 和信任记录在 medium 层删除；6 个 MCP 子键都不存在或都为空时，整个项目条目删掉，所以计划里会写保留了几个项目的 MCP 配置、整条删了几个。`~/.claude/.claude.json` 是同一个文件的旧副本，按同一套规则处理；被 `CLAUDE_CONFIG_DIR` 指到同一个文件时只清理一次。
- 整个 `~/.claude/projects` 目录在 medium 层清理，这样 `subagents/`、`tool-results/`、`*.jsonl.superseded-*`、`*.orphaned-*.jsonl` 这些以前按文件模式漏掉的内容也能覆盖到，清理后 Claude 会忘掉之前记下的项目笔记。项目目录里的 `.claude/agent-memory/` 属于项目目录，不动。官方客户端可以只清单个项目：`claude purge <项目路径>`。
- 账号 UUID、组织 UUID 由服务端分配。清掉本地副本只是删掉本机的这份和登录状态；用同一账号重新登录，还是同一个 UUID。
- `settings.json` 的备份文件（`settings.json.bak*`）只在计划里统计数量、列出文件名，不读也不删：里面可能有 API key。
- `plan` 还会提示 `CLAUDE_CODE_SKIP_PROMPT_HISTORY` 是否设了（设了以后新会话不写到磁盘，`--resume` 和 `--continue` 也用不了），`settings.json` 里 `cleanupPeriodDays` 的值，以及 `desktopSessionCleanupPeriodDays`（控制 Claude Desktop 和 Cowork 保留会话记录的时长）。只读这几个键，都不改。文件缺失时，两项均适用客户端默认行为。能读出配置对象时，逐键报告：缺失键适用该项默认行为，无效值标为未知，有效值照常显示。无法读取文件或解析成配置对象时，两项均为未知。原因写入 `plan.warnings`。
- 不改 `settings.json`、`settings.local.json`、`CLAUDE.md`、`keybindings.json`、`skills/`、`plugins/`、`agents/`、`hooks`、`commands/`、`rules/`、`output-styles/`、`workflows/`、`themes/`、任何项目目录和 Claude Desktop 应用本身。
- 不改时区和遥测环境变量：时区用 `posture`，遥测用上面那组 `env`。
- Claude Code 或 Claude Desktop 正在运行时会拒绝执行。`ps` 和 `lsof` 都不能用时程序报错并说明原因，这时才允许加 `--skip-process-check`，而且必须在终端输入 `CONFIRM`。

浏览器检测目前只有 macOS 的 profile 目录；数据文件里还没有 Linux 和 Windows 的浏览器路径，所以这两个平台上 `plan` 不列浏览器。

### 用链接添加覆写脚本

复制下方一个地址，保留原节点订阅。固定版本可将 `latest/download` 换成 `download/<tag>`。刷新固定地址只会拿到同一版。测试阶段的 latest 可能指向测试版。

- 内置版，随脚本载入九集 · `https://github.com/humaux/route-kit/releases/latest/download/route-kit-flclash.js`
- 在线版，另行拉取九集 · `https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`

| 客户端 | 添加方式 |
|---|---|
| Mac 上的 ProjectClash | 覆写库 → 从链接添加 → 覆写脚本。选在线版，手动刷新。已核源码的链接下载上限为 1 MiB。 |
| FlClash 0.9.5、0.9.6（Android） | 脚本管理 → 从 URL 导入 → 给普通订阅启用。支持远程脚本更新，自定义配置可能跳过覆写。 |
| Clash Party 2.0.5 | 在覆写页粘贴以 `.js` 结尾的地址，给订阅启用。换版时手动刷新。 |
| Clash Nyanpasu 2.0.1 | 从 URL 导入，选择远程 JavaScript 处理脚本并加入处理链。远程来源可定时更新。 |
| Clash Verge Rev | 未核实直接导入脚本 URL 的入口。打开脚本链接，复制正文到扩展脚本编辑器。别把 JS 地址填入节点订阅。 |

小火箭用配置链接，Surge 用模块链接，sing-box 用远程规则集。v2rayN 与 v2rayNG 的导入对象不同。[各端步骤与实测边界](docs/adr/0002-client-distribution.md#4-客户端实测表)

### FlClash 在 Windows 启动或更新后打开国内网页慢

Windows 若经常缺集，优先用上面的内置版链接。内置脚本不超过 3.25 MiB，首次请求前自动解压九集，无需另行下载规则。若链接超时，保留旧脚本，在网络稳定时重试。成功后只启用一个覆写。内置集不会列在外部下载列表里，请在新连接里查看命中的规则和出口。

如果继续使用较小的在线版 `route-kit-mihomo.js`，可按下面的方法检查。

在连接详情里查看卡顿请求命中的规则和出口。如果 `www.toutiao.com` 等国内域名命中 `MATCH`、走了 `route-kit` 代理，请先检查规则集的下载状态。刷新加载失败的集合，等 9 个集合加载完成后再新建连接复查。`rk-reject` 为空时，本应拦截的请求也可能走默认代理。

在线版给 `rk-direct` 提供了 13 个启动时可用的精确域名。Windows 版 FlClash 0.9.5 内核显示仅 13 条时，完整列表仍未加载。其他内核可能忽略这份初始列表。[Windows 实测范围](docs/adr/0002-client-distribution.md#4-客户端实测表)

### 怎样看 CI 的客户端测试结果

- `native` 用回环接收端验证三个内核的实际出口。`android-clients` 在模拟器上启动 FlClash 和 v2rayNG，并核对 v2rayNG 导入和导出的 10 条规则及顺序。重导时再检查两条已锁定规则是否保留在最前，以及未锁定的旧规则是否被替换。模拟器未启用 VPN。
- 主线和手动 CI 都校验发布链接。手动 CI 还会直接访问 8 个公开站点，单独记录腾讯新闻首页和 `robots.txt` 响应。只有推送到主线或定时运行主线 CI 时，`subscription-wiring` 才会用受保护的订阅通过 Mihomo 实访。
- 对同一目标，先在一个进程里请求两次，再用新进程建连。第二次成功且 `connects=0` 才算复用。只比较整组 `status=ok` 的结果。腾讯新闻测首页，其他目标仍用小请求，不跨站比较响应大小不同的资源。
- 浏览器核对网页来源和正文，将登录、验证、跨站跳转、超时和正文不足单列。同源跳转后，两次访问的最终地址也必须一致才计为一对。首字节到首次内容绘制的间隔可以帮助定位首屏等待。脚本和样式只统计此时已完成的请求。若浏览器记录了长动画帧，另列绘制前开始的最长脚本及其强制布局耗时。它可能跨越首次绘制，无记录时留空。
- 比较同一台机器、同一网站的结果。手机与电脑可以共用规则，首次连接、页面绘制和应用流畅度仍要分设备测量。

### 如何读泄漏检查

- **DNS**　不指定代理时，`doctor` 默认查询系统解析结果。命中 Fake-IP，或解析器与网页出口同国，都不能确定上游走向。CI 对照 6 个随机测试域名。直连时 Chrome 应为全部目标发起 DNS 事务或系统解析任务，使用本地 HTTP 代理时应交出 6 个 CONNECT 且无目标解析作业或 DNS 事务。再在同一浏览器中让 3 个目标直连、3 个走代理，分别按域名核对解析作业和 CONNECT。单纯查询缓存不算网络请求。这项检查只覆盖浏览器交给代理的环节。另一个隔离测试对同一随机域名先直接询问本地 DNS，再询问 Mihomo 的 DNS 监听器。用上游实际收到的请求来源和两次不同的回答验证转发。隔离测试还对照直达解析器和经 TUN 接管的 UDP 53 查询。IPv4 传输查询 A 记录，IPv6 传输查询 A 和 AAAA 记录。核对接收方、来源和回答，并检查原解析器是否另收到副本。模拟上游仍使用 IPv4 回环。仅在一次性网络命名空间的测试网卡允许来自本机模拟解析器的回包。仍未验证手机或订阅的真实上游、系统其他程序及加密 DNS。
- **WebRTC**　[ICE 的 host 候选](https://www.rfc-editor.org/rfc/rfc8445.html#section-5.1.1.1)来自本地接口。`198.18.0.0/15` 属于非全球可达的测试网段，可能是虚拟接口。浏览器仍可看见这类信息。只出现它，不能判定真实公网地址泄漏。网页代理未必接管 UDP，TUN 也要核对实际命中。
- **节点不支持 UDP 时**　使用包含本修复的在线版或内置版，更新脚本后重新应用到订阅，选择规则模式。若内核因节点不支持 UDP 跳过代理规则，脚本会拒绝该数据包，防止它转为直连。清单外的 3479 也受这项保护。遇到通话、游戏或 QUIC 连接失败，在对应的 `route-kit` 或 `route-kit-ai` 组选择确认支持 UDP 的节点，再新建连接。原先明确选择直连的流量仍会直连。只开启系统 HTTP 代理时，浏览器自行发送的 UDP 可能绕过内核。
- **Android · FlClash + Chrome**　在 FlClash 0.9.5 或 0.9.6 的「配置」中长按当前普通订阅，进入「扩展 → 前往配置脚本 → 添加 → 通过URL导入」，提交在线版或内置版的链接，只启用一个。返回「扩展」，在「扩展脚本」中选中刚导入的脚本，若出现「立即应用」就点它。重新进入确认已选中，选择规则模式，保持 VPN 开启。检查[应用访问控制](https://developer.android.com/develop/connectivity/vpn#per-app)，黑名单中不要勾选 Chrome，白名单则勾选 Chrome。应用内打开网页时也要覆盖宿主应用。保持“允许应用绕过 VPN”关闭。系统代理的排除域名、绕过私有路由和应用名单分别生效。即使禁止应用绕过，仍可能看到 [FlClash 的虚拟网卡地址](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/android/service/src/main/java/com/follow/clash/service/VpnService.kt#L238-L243)。单凭本地 `host` 无需修改 DNS、IPv6、MTU 或协议栈。
- **升级到 [FlClash 0.9.6](https://github.com/concord-net/FlClash/releases/tag/v0.9.6) 后**　新版换用 Concord 内核。部分不兼容的配置项会被跳过并提示警告。请核对节点、绑定的脚本和实际命中的规则。[Android 模拟器中的 Chrome 124](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582230) 仍显示数字地址，同时 FlClash 记录了对 UDP 3478 和 19302 的拒绝。使用内置版时，启动后请新建连接核对规则。[Linux 隔离内核两组对照](docs/adr/0002-client-distribution.md#4-客户端实测表)各启动六次，首轮各 480 次检查中分别有 13 次和 11 次应拒绝却走了代理兜底。同进程复测全部符合预期。
- **FlClash 接管核对**　可在工具的请求记录里核对规则。Android 15 模拟器中，FlClash 绑定脚本后，Chrome 124 仍可见本地候选。在出口支持 UDP 的本地对照中，[正序](https://github.com/humaux/route-kit/actions/runs/49140619072/job/151164447352)和[反序](https://github.com/humaux/route-kit/actions/runs/49141351511/job/151166794934)均拒绝 UDP 3478、19302，放行 3479。更新脚本后，若 3479 应走默认代理而所选节点不支持 UDP，预期会看到 `Network → REJECT`。真机公网路径仍待验证，无需据此调整绕过私有路由的开关。
- **Android 启动和断线保护**　FlClash 已显示「停止」时，VPN 路由可能还没建好。要在这段时间阻止应用联网，在系统设置里搜索「VPN」，点 FlClash 旁的齿轮，先记下原设置。若设备支持，依次打开[「始终开启 VPN」和「阻止不使用 VPN 的连接」](https://developer.android.com/develop/connectivity/vpn#always-on)。前者负责启动，后者限制 VPN 外的连接。被排除的应用可能断网。要撤销，先恢复阻止连接的开关，再恢复始终开启的开关。
- **连接或切网后**　客户端内部的 DIRECT 规则仍会生效。确认 VPN 覆盖浏览器，重新打开检测页发起新的 ICE 采集。取当前网络下同一地址族的直连和代理出口作对照。若公网候选匹配直连且与代理出口不同，先暂停敏感通话，核对当前配置、应用名单和当次请求。
- **在线版模拟器对照**　Android 12L WebView 和 Android 15 Chrome 124 都测两类出口，分别在绑定脚本前、绑定后、FlClash 冷重启后检查请求。Chrome 保持同一进程，未绑定和绑定重启后各切网一次，等 VPN 底层网络切到蜂窝后测 19303，切回 Wi-Fi 后测 19304。支持 UDP 的对照始终用 3479。HTTP 节点组先用 3479，切到蜂窝和切回 Wi-Fi 后分别用 3480、3481，避免误读旧记录。只有接收端零送达且请求详情显示对应目标命中拒绝规则才算拦截。切换瞬间、真实蜂窝网和公网出口另测。
- **内置版模拟器对照**　在 [`17c44af` 的 Chrome 124 和 WebView 对照](docs/adr/0002-client-distribution.md#4-客户端实测表) 中，两端从本地链接加载脚本，在冷启动首次检查时都未看到目标路由。普通模式下，本地测试端各收到 1 次 STUN 请求，开启系统保护后均为 0。其他轮次首查时路由可能已就绪。另在确认 FlClash 停机后对照，开启保护前、开启后、恢复原设置后分别收到 1、0、1 次。在另一轮测试中，[ICE 采集期间停止 FlClash](https://github.com/humaux/route-kit/actions/runs/49578662605)，普通模式下两端各再收到 1 次请求，开启系统保护后均为 0。两组仍显示本地数字地址。真机公网出口和通话连续性另测。
- **Android Chrome 的策略**　FlClash 脚本无法启用 [Chrome 桌面端的 mDNS 开关](https://github.com/chromium/chromium/blob/a0dd112bd0c97c7a7e6a330c33856bd93c33c089/chrome/browser/about_flags.cc#L5173-L5176)。Chromium 的 [WebRtcIPHandling 定义](https://github.com/chromium/chromium/blob/a0dd112bd0c97c7a7e6a330c33856bd93c33c089/components/policy/resources/templates/policy_definitions/WebRtc/WebRtcIPHandling.yaml#L37-L54)从 Android 版 Chrome 160 起列出支持。[受管理设备](https://support.google.com/chrome/a/answer/9490493?hl=en)的管理员可评估 `disable_non_proxied_udp`。该策略可能影响通话，撤销时恢复原设置。在 [Android 15 模拟器](https://github.com/humaux/route-kit/actions/runs/49517739429/job/152448839273)中，Chromium 160（AndroidDesktop_x64）启用策略后和重启后，本地测试端均未收到 STUN 请求。默认和恢复默认时虽只显示 mDNS 本地主机名，仍各收到 1 次。手机上的 Google Play 版 Chrome 尚未验证。个人手机可用下面的 Brave 设置。
- **Android Brave**　先确认 FlClash 的 VPN 覆盖 Brave。若启用了应用访问控制，白名单模式勾选 Brave，黑名单模式不勾选。在 Brave 1.101.63 打开 Settings → Brave Shields & privacy → WebRTC IP handling policy，记下原选项，选择 [Disable non-proxied UDP](https://github.com/brave/brave-browser/wiki/WebRTC-Custom-Settings)。逐级返回，重启 Brave 后用新页面复测。通话可能变慢或无法接通，恢复原选项即可撤销。此设置只影响 Brave。手动 CI 在 Android 12L 模拟器上同时运行 FlClash 和 Brave，用本地 STUN 应答。绑定脚本并使用浏览器默认设置时，本地候选应全部为 mDNS 名称，UDP 3479 仍可获得映射。启用浏览器限制后及重启 Brave 后，3479 和 3478 均须采集完成、零请求、无反射候选，也不能出现数字地址或无法识别的本地候选。恢复默认后，3479 须恢复映射，3478 仍须由 FlClash 拒绝。另一组保持 Brave 进程不变，启用浏览器限制后停止 VPN，3479 仍须完整采集且零送达，撤销限制后须恢复映射。真机公网路径需另测。
- **iOS · Safari**　确认当前 VPN 覆盖 Safari，客户端已加载对应平台的规则并启用规则分流。保留 `.local` 隐藏。它只说明本地候选被遮蔽，公网映射需另查。[Safari 模拟器对照](https://github.com/humaux/route-kit/actions/runs/49127197338/job/151121632179)中，UDP 3478 和 3479 均同时出现 mDNS 隐藏的本地候选和模拟映射，采集正常结束。这只验证浏览器和本地应答，未连接真实 VPN。两端都不能套用桌面 Chrome 扩展的结果。
- **读懂结果**　采集完成且至少有一条本地候选，全部是有效的 `.local` 名称时，才记为 `mdns-only`。名称和数字地址同时出现时，数字地址依然可见。空列表或超时无法确认隐藏。用 [IPPure](https://ippure.com/Browser-WebRTC-Leak-Detect) 做前后对照时，区分页面未加载与检测结束后未检出。两种情况都无法证明所有流量经过 VPN。
- **手机复测**　记下原设置，每次只改一项并重连。在同一网络和节点复测。若客户端有日志，核对发往 UDP 3478 或 19302 的测试请求是否被 `REJECT`。Mihomo 查 `rk-webrtc-guard`，Surge 和 Shadowrocket 按 URL 查 `surge-webrtc-guard.list`。界面未显示规则详情时，命中情况记为未知。如果公网映射（`srflx`）与同一地址族的直连地址相同、与代理出口不同，即使随后超时也要排查直连风险。只有本地候选、未采集到候选或缺少可区分的同族对照时，公网路径仍未知。分别核对 IPv4 和 IPv6，再切换 Wi-Fi 与蜂窝网络重复对照。检查语音、视频和游戏，有影响时恢复原设置。只分享分类和计数。
- **IPv6 地址与出口**　路由器没通告 IPv6 前缀时，系统仍可生成 [链路本地地址](https://www.rfc-editor.org/rfc/rfc4862.html#section-5.3)（`fe80::/10`）。虚拟网卡也可以有 `fd…` 开头的本地地址。两者都不能直接当作公网出口或 Fake-IP。FlClash 0.9.6 的 [Android 网络开关](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/android/service/src/main/java/com/follow/clash/service/VpnService.kt#L173-L192)影响 VPN 地址、[路由](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/android/service/src/main/java/com/follow/clash/service/models/VpnOptions.kt#L42-L54)和 VPN DNS。按 [Android 规则](https://developer.android.com/reference/android/net/VpnService.Builder#allowFamily(int))，未添加且未显式放行的地址族默认会被 VPN 阻止，范围限于受它管辖的流量。桌面 [TUN](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/crates/engine/src/engine/tun.rs#L80-L96) 还看内核通用开关和主机地址，[链路本地地址也计入](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/crates/engine/src/tun.rs#L140-L161)。[内核 DNS](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/crates/dns/src/build.rs#L384-L387) 解析 AAAA 还受 `dns.ipv6` 控制。这些选项都不会停用整机 IPv6。系统停用影响更多应用，且无法阻止 IPv4 WebRTC。
- **客户端接管**　`doctor` 的 `mihomo_webrtc` 行显示这个内核的 TUN 开关和是否列出 `rk-webrtc-guard` 拒绝规则。JSON 对应 `mihomo.tun_enabled`、`mihomo.webrtc_guard_listed`，信息不足为 `null`。还要核对规则模式和前置规则。客户端可能在系统层另建 VPN，开关和规则都不能证明浏览器流量经过该内核。若保护规则未列出，先核对当前启用的覆盖脚本和规则列表。桌面 Chrome 可按上方独立窗口命令复测。
- **冷启动**　在线脚本给 `rk-webrtc-guard` 预置原有 10 个端口，供支持该行为的内核在首次下载失败时使用。内置版已有完整集合。CI 用 Mihomo v1.19.34 在隔离网络里对照空缓存有无预置规则的情况。IPv4、IPv6 都要同时核对接收端和内核日志，预置时，清单中的 10 个 UDP 端口均应拒绝。移除预置后，这些端口在隔离配置中应放行。两组都用 3479 验证放行路径。这只覆盖进入 TUN 的测试流量，其他端口及未被接管的应用需另查。
- **浏览器对照**　在同一 Chrome 版本上按默认、偏好设置和上方脚本生成的配置分别创建一次性配置。后两组都限制非代理 UDP，不改用户配置。CI 用脚本准备配置并由自动化启动 Chrome，未操作桌面交互窗口。仅使用数据通道与两个默认 STUN 服务，不申请麦克风或摄像头。Linux 和手动任务的 Windows、macOS 用 IPv4 回环接收端检查 STUN 请求，默认组必须有包，两种限制组均须完成采集且无包。预检通过后，离线测试还会对传给访问回调的页面再做一次回环检查。限制组若出现未遮蔽的本地候选、映射候选或未识别的候选，任务失败。主线在 TUN 关闭时，分别核对 IPv4 和 IPv6。采集前后的直连 HTTPS 出口须一致，代理出口须由采集 ICE 的同一浏览器配置访问并有内核代理记录，缺少同族对照时不归因。两出口明确不同且候选命中直连时，`direct-match` 提示暴露风险。`exit-observed` 仅表示看到了代理出口。`inconclusive`、超时或没有候选都不能证明安全。CI 不记录候选地址。限制非代理 UDP 可能影响通话，调整后要验证语音、视频和游戏。
- **Windows 实测**　使用 v2026.12.13.1、FlClash 0.9.5 随附内核和无头 Chrome 156，只给浏览器设置 HTTP 代理，关闭 TUN。在线版和内置版各测 5 次，默认组每次均有 mDNS 隐藏的本地候选和公网映射候选。最终双栈对照中两版的映射均匹配直连 IPv4 和 IPv6，均不同于同族代理出口。一次性配置限制非代理 UDP 后，10 次均未收集到候选。这组测试未操作扩展界面。另在 [Windows CI 的 Chrome 158 商店扩展对照](https://github.com/humaux/route-kit/actions/runs/49150435760/job/151195856518)中，仅安装、选中限制非代理 UDP、重开浏览器、恢复原设置四个阶段，本地 STUN 接收请求数分别为 6、0、0、6。该对照不覆盖公网、Edge、Windows TUN 或手机。
- **桌面防护与回退**　先记下当前选项。在桌面 Chrome 可使用 Google 的 [WebRTC Network Limiter](https://chromewebstore.google.com/detail/webrtc-network-limiter/npeicpdbkakmehahjeeohfdhnlpdklia)，安装后还需进入扩展选项，选择禁用非代理 UDP。受管理的桌面 Edge 可让管理员核对 [WebRtcLocalhostIpHandling](https://learn.microsoft.com/en-us/deployedge/microsoft-edge-browser-policies/webrtclocalhostiphandling) 的 `disable_non_proxied_udp`。保持网络和节点不变，新开页面复测两个地址族，再检查语音、视频和游戏。若有兼容性问题，恢复原设置并重新检查暴露风险。使用 TUN 时应另核对浏览器是否纳入接管，以及两种地址族的 UDP 是否确实进入内核。
- **FlClash 桌面地址**　Windows 和 macOS 上，单开 HTTP 代理不会创建 TUN 网卡。开启 TUN 后，[0.9.5 随附内核](https://github.com/chen08209/Clash.Meta/blob/fea29264f541cba170bb8b7dda84697aa1dbcc3b/config/config.go#L1688-L1707)和 [0.9.6 的 Concord 内核](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/crates/engine/src/tun.rs#L132-L137)默认分配 `198.18.0.1/30`，修改 `dns.fake-ip-range` 后地址可能变化。用 Windows 的 `ipconfig` 或 macOS 的 `ifconfig` 对照当前虚拟网卡。若网页的 `host` 与它相同，说明网页看到了虚拟接口信息。若显示 `.local`，说明浏览器隐藏了该候选的地址。两种情况都要另查公网 `srflx`。
- **桌面本地对照**　在 [Windows](https://github.com/humaux/route-kit/actions/runs/49248068450/job/151510925182) 和 [macOS](https://github.com/humaux/route-kit/actions/runs/49248373112/job/151511949025) 的隔离环境运行随附内核。Chrome 158 默认配置即使开启 TUN，也只列出 mDNS 主机名，回环 STUN 仍返回模拟映射。上方独立窗口的配置对同一接收端为零请求。另将测试流量送往 TUN 本地对端，3478 命中保护规则，3479 命中仅测试用的兜底拒绝。两次都超时，需看内核记录才能区分。该对照未测公网出口和桌面 GUI。
- **手机与电脑**　[FlClash 0.9.6 的 Android VPN 地址](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/android/service/src/main/java/com/follow/clash/service/VpnService.kt#L238-L243)仍为 `198.18.0.1/30`。网页显示数字还是随机的 `.local` 名称，取决于浏览器和站点权限。[Chromium 的 mDNS 构建条件](https://github.com/chromium/chromium/blob/a0dd112bd0c97c7a7e6a330c33856bd93c33c089/net/features.gni#L31-L33)在普通 Android 手机与桌面间有差别。[WebKit 可生成随机名称](https://github.com/WebKit/WebKit/blob/5597d1400b2698e48530561a28137ee1bce7a7b2/Source/WebKit/NetworkProcess/webrtc/NetworkMDNSRegister.cpp#L120-L125)。保留 mDNS 隐藏。分流脚本无法替浏览器隐藏本地候选。即使 `host` 已隐藏，仍要单独核对 STUN 返回的 `srflx`。手动 CI 在 Linux、Windows 和 macOS 的 Chrome 上分别测量，不代表手机实测。
- **命令行对照**　`doctor` 无法枚举浏览器候选。指定非空 `--proxy` 时，默认跳过独立的系统 DNS 与 STUN 检查，JSON 分别为 `dns_skipped=true` 与 `webrtc.status=skipped`。IPv6 检查经代理发出，成功只能说明这条 HTTP 路径可用。解析代理主机名等请求仍可能用到系统 DNS。只有确实需要时才分别指定 `--dns-host <主机名>` 或 `--stun <主机:端口,...>`。这两项不经过命令行代理，可能向解析器透露查询名，向 STUN 服务器透露 UDP 来源。省略对应参数即可恢复跳过。`--stun=` 会禁用探测，`--raw` 只改变输出。`webrtc.scope=stun_only`，按同族匹配、同族不匹配、缺同族出口、特殊地址和探测失败分别计数。指定非空 `--proxy` 后，文本和 JSON 均显示 `proxy_guidance`，提醒用户单独验证浏览器 UDP。仅观察到基准测试段、私网等排除项，或没有同地址族的出口可比较时报告 `blocked_or_unknown`。`aligned` 表示可比较的映射命中了已观察的出口。`possible_leak` 表示至少一个映射不同，请在同一设备复核。默认隐藏混合 DNS 结果中的真实地址以及 DNS、IPv6、STUN 的底层错误细节。分享报告前仍要检查自填的主机名和服务地址，避免公开 `--raw` 输出。

### 代理网页首次打开慢

先看连接详情里的命中规则和出口。切换代理节点不会加快 `DIRECT` 请求。如果是脚本链接超时，先保留可用的脚本。客户端支持通过当前代理下载时，可先连上能用的订阅，再刷新原链接。即使收到 HTTP 200，脚本也可能未下载完整。能查看下载内容时，用同一发布版本的 `SHA256SUMS` 核对脚本 SHA-256，校验失败就保留旧版。

1. 记下 `route-kit` 和 `route-kit-ai` 的原选择。不同测速组的成员和测速网址可能不同。订阅的自动测速组（`url-test`）在启动时可能先用第一个节点。刚启动和测速结束后，分别向同一网站新建连接比较。复用旧连接可能看不出出口变化。
2. 在 `route-kit` 中试另一个已有的测速组，或直接选访问常用网站较快的节点。重新启动配置，确认客户端保留了选择，再比较第一次请求。
3. 如果 AI 访问变慢，在 `route-kit-ai` 里单独试一个节点，逐个测试常用的 AI 服务。同一节点可能让一个服务变快、另一个变慢。要恢复跟随主组，在这里选 `route-kit`。要撤销全部调整，把两个组都改回原选择。

主线 CI 将首次显式代理请求标为 `first-explicit-proxy-request`。它在浏览器访问前检查出口，按顺序记录连接本地代理、完成 TLS 握手、收到首字节和请求完成的累计毫秒数。发生重试、路由记录不唯一或缺少计时时排除该样本。`priorProxyRoute` 表示此前日志中观察到代理路由（`observed`）、未观察到（`unobserved`）或证据不足（`unknown`）。后台测速可能没有路由记录，未观察到代理路由也不能证明节点是冷启动。

### FlClash：国内外同时下载会变慢

国内直连和代理流量共用一条宽带；海外节点延迟高，带宽不够时代理那一边通常先变慢。TUN 模式下直连流量也要经过 FlClash 处理，手机 CPU 可能成为瓶颈。

- **访问控制 → 应用访问控制**：用黑名单模式选中纯国内的 App（应用商店、视频、音乐）。黑名单模式的界面说明是“选中应用将会被排除在VPN之外”，这些 App 完全不经过 FlClash。浏览器和需要 WebRTC 防护的应用不要加入黑名单。
- **栈模式**（在网络配置页）：如果当前是 `gvisor`，可以试 `system` 或 `mixed`。
- **判断哪条连接慢**：在连接页选一条连接，看它命中了哪条规则、走的是哪个出口。

设置名称按 [concord-net/FlClash](https://github.com/concord-net/FlClash) 的 `arb/intl_zh.arb` 核对（2026-12-11），栈模式定义在 `lib/views/config/network.dart`。不同版本的菜单层级可能不同，名称对不上时以客户端界面为准。

## License

GPL-3.0-or-later. Upstream data sources and their licenses are listed in [NOTICE.md](NOTICE.md).
