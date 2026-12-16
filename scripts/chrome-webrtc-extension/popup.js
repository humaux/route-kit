"use strict";

const policy = chrome.privacy?.network?.webRTCIPHandlingPolicy;
const limit = "disable_non_proxied_udp";
const scope = "regular_only";
const button = document.querySelector("button");
const zh = navigator.language.startsWith("zh");
const label = (cn, en) => zh ? cn : en;
document.documentElement.lang = zh ? "zh-CN" : "en";
document.querySelector("footer").textContent = label(
  "仅限当前普通配置。更改后请刷新网页。语音、视频或点对点连接可能受影响。",
  "This regular profile only. Reload tabs after changes. Calls and peer connections may be affected.");

function action({ levelOfControl, value }) {
  if (levelOfControl === "controlled_by_this_extension") return "clear";
  if (levelOfControl === "controllable_by_this_extension" && value !== limit) return "set";
  return "";
}

function render(title, detail, next = "") {
  document.querySelector("#status").textContent = title;
  document.querySelector("#detail").textContent = detail;
  button.dataset.action = next;
  button.disabled = !next;
  button.textContent = next === "set" ? label("限制非代理 UDP", "Limit non-proxied UDP")
    : next === "clear" ? label("撤销此扩展的设置", "Remove this override")
    : label("暂不可操作", "Control unavailable");
}

let busy = false;
let changed = false;
async function refresh(request) {
  if (busy) {
    changed = true;
    return;
  }
  busy = button.disabled = true;
  try {
    let state = await policy.get({});
    // A policy or another extension may have taken control since the popup opened.
    if (request && request === action(state)) {
      if (request === "set") await policy.set({ value: limit, scope });
      else await policy.clear({ scope });
      state = await policy.get({});
    }
    const next = action(state);
    if (next === "clear" && state.value === limit) {
      render(label("已限制非代理 UDP", "Non-proxied UDP limited"),
        label("Chrome 已确认此扩展的 WebRTC 设置。", "Chrome confirmed this extension’s WebRTC setting."), next);
    } else if (next === "set") {
      render(label("尚未启用限制", "Limit is off"),
        label("WebRTC 可能在网页代理之外直接发送 UDP。", "WebRTC can send UDP outside the web proxy."), next);
    } else if (!next && state.levelOfControl !== "controllable_by_this_extension") {
      render(label("设置由其他来源管理", "Managed elsewhere"),
        label("请检查浏览器策略或其他隐私扩展。", "Check browser policies or other privacy extensions."));
    } else if (!next) {
      render(label("浏览器已限制非代理 UDP", "Already limited"),
        label("此扩展未接管该设置。", "This extension does not control the setting."));
    } else {
      render(label("限制未生效", "Limit not applied"),
        label("可以撤销此扩展的设置。", "You can remove this extension’s override."), next);
    }
  } catch {
    render(label("无法确认设置", "Setting unverified"),
      label("请重新打开此窗口并检查浏览器权限。", "Reopen this popup and check browser permissions."));
  } finally {
    busy = false;
    if (changed) {
      changed = false;
      refresh();
    }
  }
}

button.addEventListener("click", () => refresh(button.dataset.action));
policy?.onChange.addListener(() => refresh());
refresh();
