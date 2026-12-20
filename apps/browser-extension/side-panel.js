import { panelHtml } from "./side-panel-view.js";
import { language } from "./strings.js";
import { timelineOf } from "./tab-timeline.js";

// The side panel: follows the tab in front of its window, and redraws as the
// AI works there (its steps, pauses and requests arrive through storage).
// Every control names its action in data-action.

const root = document.querySelector("#panel");
const send = (type, payload = {}) => chrome.runtime.sendMessage({ type, ...payload });

let tab = null;
let drawn = "";
let pressing = false;
let waiting = false;
let refreshTimer;

document.documentElement.lang = language() === "zh" ? "zh-CN" : "en";

async function load() {
  [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  const [state, steps] = await Promise.all([
    send("browser-state"),
    tab?.id === undefined ? [] : timelineOf(tab.id),
  ]);
  return { state: state && !state.error ? state : {}, steps };
}

// Redraws only when something changed, never while a control is pressed (the
// click would land on a control that is gone), and keeps the focused control
// focused and the list of steps where the user scrolled it.
async function refresh() {
  const { state, steps } = await load();
  if (pressing) {
    waiting = true;
    return;
  }
  const html = panelHtml(state, tab, steps);
  if (html === drawn) return;
  const focused = document.activeElement?.dataset?.focus;
  const list = root.querySelector(".steps");
  const scrolled = list ? list.scrollTop : 0;
  // New steps come in at the bottom: the newest stays in sight unless the
  // user scrolled up to read earlier ones.
  const atEnd = !list || list.scrollTop + list.clientHeight >= list.scrollHeight - 24;
  root.innerHTML = html;
  drawn = html;
  if (focused) root.querySelector(`[data-focus="${CSS.escape(focused)}"]`)?.focus();
  const next = root.querySelector(".steps");
  if (next) next.scrollTop = atEnd ? next.scrollHeight : scrolled;
}

function refreshSoon() {
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(() => refresh().catch(() => undefined), 80);
}

const ACTIONS = {
  close: () => window.close(),
  "pause-tab": () => send("pause-tab", { tabId: tab?.id }),
  "resume-tab": () => send("resume-tab", { tabId: tab?.id }),
  "help-done": () => send("help-done", { tabId: tab?.id }),
  "stop-all": () => send("stop-all"),
  "resume-all": () => send("resume-all"),
};

root.addEventListener("click", async (event) => {
  const button = event.target.closest?.("[data-action]");
  const action = ACTIONS[button?.dataset.action];
  if (!action) return;
  await action();
  refreshSoon();
});

root.addEventListener("pointerdown", () => (pressing = true));
addEventListener("pointerup", () => {
  pressing = false;
  if (waiting) {
    waiting = false;
    refreshSoon();
  }
});

chrome.storage.onChanged.addListener(refreshSoon);
chrome.tabs.onActivated.addListener(refreshSoon);
chrome.tabs.onUpdated.addListener((tabId) => tabId === tab?.id && refreshSoon());
// "Working" ends a few seconds after the last step, and the minutes move on.
setInterval(refreshSoon, 5000);
refresh().catch(() => undefined);
