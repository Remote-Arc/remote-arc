import { patternOf } from "./origins.js";
import { ICONS, accessLevel, forgetIcon, hostOf, popupHtml } from "./popup-view.js";
import { language, say } from "./strings.js";

// The popup: draws the worker's state (popup-view.js), follows it while it is
// open and sends the user's choices back. Every control names its action in
// data-action; the handlers below are keyed by it.

const root = document.querySelector("#view");
const status = document.querySelector("#status");
const send = (type, payload = {}) => chrome.runtime.sendMessage({ type, ...payload });

let state = { connected: false };
let view = "main";
let windowId;
let drawn = "";
let statusTimer;
let refreshTimer;
// What is pressed now, a pointer or a key, and how many presses of each.
const down = { pointer: false, key: false };
const presses = { pointer: 0, key: 0 };
let held = false;

document.documentElement.lang = language() === "zh" ? "zh-CN" : "en";

function tell(text, keep = false) {
  status.textContent = text || "";
  status.hidden = !text;
  clearTimeout(statusTimer);
  if (text && !keep) statusTimer = setTimeout(() => tell(""), 5000);
}

const fail = (error) => tell(error instanceof Error ? error.message : String(error), true);

// Redraws only when something changed, and keeps the focused control focused.
// A redraw replaces every control, so none happens while one is pressed: the
// click would land on a control that is gone. It waits for the press to end,
// unless the user's own choice changes the screen.
function draw(now = false) {
  if ((down.pointer || down.key) && !now) {
    held = true;
    return;
  }
  const screen = !state.connected ? "welcome" : view;
  const html = popupHtml(state, view);
  if (html === drawn) return;
  const focused = document.activeElement?.dataset?.focus;
  root.className = "view view-" + screen;
  root.innerHTML = html;
  drawn = html;
  if (focused) root.querySelector(`[data-focus="${CSS.escape(focused)}"]`)?.focus();
}

async function refresh() {
  const next = await send("browser-state", { windowId });
  if (next && typeof next === "object" && !next.error) state = next;
  draw();
}

// Several changes in a row become one redraw.
function refreshSoon() {
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(() => refresh().catch(fail), 80);
}

// Sends a choice to the worker, then says how it went.
async function run(pending, message) {
  const result = await pending;
  if (result?.error) {
    fail(result.error);
    return result;
  }
  if (message) tell(typeof message === "function" ? message(result) : message);
  return result;
}

function sharedText(result) {
  const count = Number(result?.shared || 0);
  const shared = count === 1 ? say("status.sharedOne") : say("status.shared", { count });
  const skipped = result?.skipped?.length
    ? " " + say("status.skipped", { sites: result.skipped.map(hostOf).join(", ") })
    : "";
  return shared + skipped;
}

function showScreen(next, focus) {
  view = next;
  draw(true);
  root.querySelector(`[data-focus="${focus}"]`)?.focus();
}

// Chrome shows its own prompt for a site only when asked straight from the
// click, so the two handlers that need one call it before anything else.
const ACTIONS = {
  connect: async () => {
    tell(say("welcome.pairing"), true);
    await run(send("start-pairing"));
  },
  "open-settings": () => showScreen("settings", "back"),
  "close-settings": () => showScreen("main", "settings"),
  "set-access": async (button) => {
    if (button.dataset.level === accessLevel(state.activeGrant)) return;
    await run(send("set-tab-access", { level: button.dataset.level }));
  },
  "toggle-site": async () => {
    const origin = state.activeSite?.origin;
    if (!origin) return;
    if (state.activeSite.allowed) {
      await run(
        send("remove-site", { origin }),
        say("status.siteRemoved", { site: hostOf(origin) }),
      );
      return;
    }
    const granted = await chrome.permissions.request({ origins: [patternOf(origin)] });
    if (!granted) return tell(say("status.siteDenied"));
    await run(send("site-allowed", { origin }));
  },
  "share-window": async () => {
    const sites = state.windowShare?.sites || [];
    if (sites.length && !(await chrome.permissions.request({ origins: sites })))
      return tell(say("status.siteDenied"));
    await run(send("share-window-tabs", { windowId }), sharedText);
  },
  "pause-tab": (button) => run(send("pause-tab", { tabId: Number(button.dataset.tabId) })),
  "resume-tab": (button) => run(send("resume-tab", { tabId: Number(button.dataset.tabId) })),
  "revoke-tab": (button) => run(send("revoke-tab-id", { tabId: Number(button.dataset.tabId) })),
  "stop-all": () => run(send("stop-all"), say("status.stopped")),
  "resume-all": () => run(send("resume-all")),
  "help-done": (button) => run(send("help-done", { tabId: Number(button.dataset.tabId) })),
  "help-deny": (button) => run(send("help-deny", { tabId: Number(button.dataset.tabId) })),
  "go-to-tab": async (button) => {
    const tab = await chrome.tabs.update(Number(button.dataset.tabId), { active: true });
    if (tab?.windowId !== undefined) await chrome.windows.update(tab.windowId, { focused: true });
  },
  "review-request": (button) => run(send("review-request", { origin: button.dataset.origin })),
  "extend-site": (button) => run(send("extend-site", { origin: button.dataset.origin })),
  "remove-site": (button) =>
    run(
      send("remove-site", { origin: button.dataset.origin }),
      say("status.siteRemoved", { site: hostOf(button.dataset.origin) }),
    ),
  "toggle-codes": () => run(send("set-allow-codes", { enabled: !state.allowCodes })),
  "toggle-ball": () => run(send("ball-settings", { enabled: state.ball?.on === false })),
  "toggle-uploads": () => run(send("upload-settings", { on: state.uploads?.on === false })),
  "toggle-upload-ask": () => run(send("upload-settings", { ask: !state.uploads?.ask })),
  "show-ball": () => run(send("ball-settings", { everywhere: true })),
  // Chrome opens the side panel only straight from the click.
  "open-panel": async () => {
    if (windowId === undefined || !chrome.sidePanel?.open) return;
    await chrome.sidePanel.open({ windowId });
    window.close();
  },
  disconnect: async () => {
    await run(send("disconnect-browser"), say("status.disconnected"));
    view = "main";
  },
};

root.addEventListener("click", (event) => {
  const control = event.target.closest("[data-action]");
  if (!control || control.disabled) return;
  const handler = ACTIONS[control.dataset.action];
  if (!handler) return;
  // Called within the click itself, so Chrome sees the user's gesture.
  let done;
  try {
    done = handler(control);
  } catch (error) {
    done = Promise.reject(error);
  }
  Promise.resolve(done).then(refresh).catch(fail);
});

// A press ends after its click has been handled. Chrome may handle a new
// press before that, so the end of one press never ends a later one, and a
// key never ends a pointer's press.
function press(kind) {
  down[kind] = true;
  presses[kind] += 1;
}
function release(kind) {
  const ended = presses[kind];
  setTimeout(() => {
    if (presses[kind] !== ended) return;
    down[kind] = false;
    if (held && !down.pointer && !down.key) {
      held = false;
      draw();
    }
  });
}
root.addEventListener("pointerdown", () => press("pointer"));
root.addEventListener("keydown", (event) => {
  if (event.key === "Enter" || event.key === " ") press("key");
});
for (const type of ["pointerup", "pointercancel"])
  addEventListener(type, () => release("pointer"), true);
addEventListener("keyup", () => release("key"), true);
// The popup itself losing focus, not a control in it (that blur does not
// reach the window outside the capture phase).
addEventListener("blur", () => {
  release("pointer");
  release("key");
});

// Arrow keys move between Off, Read and Click & fill. They stop at either
// end: going round from Off to Click & fill would give the AI full access.
root.addEventListener("keydown", (event) => {
  const radio = event.target.closest?.('[role="radio"]');
  const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
  if (!radio || !step) return;
  event.preventDefault();
  const radios = Array.from(radio.parentElement.querySelectorAll('[role="radio"]'));
  const next = radios[radios.indexOf(radio) + step];
  if (!next) return;
  next.focus();
  next.click();
});

// A site icon that does not load becomes the plain globe.
root.addEventListener(
  "error",
  (event) => {
    const image = event.target;
    if (!(image instanceof HTMLImageElement) || !image.hasAttribute("data-favicon")) return;
    forgetIcon(image.getAttribute("src"));
    image.parentElement?.classList.add("tile-blank");
    image.outerHTML = ICONS.globe;
  },
  true,
);

// The worker keeps grants, pauses, the AI's steps and requests in storage:
// the popup follows them, and a timer lets a finished step fade out.
chrome.storage?.onChanged?.addListener(refreshSoon);
// A time-limited site counts down while the popup is open.
setInterval(refreshSoon, 30000);
setInterval(() => refresh().catch(() => undefined), 3000);

(async () => {
  windowId = (await chrome.windows?.getCurrent?.().catch(() => null))?.id;
  await refresh();
})().catch(fail);
