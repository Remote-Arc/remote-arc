import { say } from "./strings.js";

// What the AI last did in each tab (session storage, so it ends with the
// browser session), and where the user held it back: paused on one tab, ended
// a tab's sharing, or stopped it in the whole browser. The popup follows both
// as they change.

// How long after its last step the popup still says the AI is working.
export const RECENT_MS = 12000;

const READS = [
  "browser_read_page",
  "browser_get_selected_text",
  "browser_extract_links",
  "browser_extract_table",
];
const ACTIONS = {
  click: "click",
  check: "click",
  uncheck: "click",
  fill: "fill",
  fill_form: "form",
  select: "select",
  press: "type",
  scroll: "scroll",
  upload: "upload",
};

// The kind of work a message to the page does: "" for the worker's own checks
// (ping, state, quiet), which the user does not need to see.
export function activityKind(tool, args = {}) {
  if (READS.includes(tool)) return "read";
  if (tool === "browser_click") return "click";
  if (tool === "browser_fill") return "fill";
  if (tool === "ra_act") return ACTIONS[String(args.action || "")] || "";
  return "";
}

// Each list in session storage changes one write at a time, so two calls in
// different tabs never lose each other's change.
export function serialized(key, empty) {
  let updates = Promise.resolve();
  const read = async () => {
    const stored = await chrome.storage.session.get(key);
    return stored[key] || empty();
  };
  const update = (change) => {
    const next = updates.then(async () => {
      const value = await read();
      change(value, Date.now());
      await chrome.storage.session.set({ [key]: value });
    });
    updates = next.catch(() => undefined);
    return next;
  };
  return { read, update };
}

const activity = serialized("raActivity", () => ({}));

// The bar on the page itself (page-indicator.js). It is told the state and
// the words to show; a page without the script simply does not answer.
function tellPage(tabId, state, kind = "") {
  const words = {
    working: say("page.working"),
    paused: say("page.paused"),
    pause: say("page.pause"),
    stop: say("page.stop"),
    tag: ["fill", "form", "type"].includes(kind)
      ? say("page.fill")
      : kind === "select"
        ? say("page.select")
        : kind === "upload"
          ? say("page.upload")
          : "",
  };
  chrome.tabs
    .sendMessage(Number(tabId), {
      source: "remote-arc-browser",
      tool: "ra_indicator",
      arguments: { state, kind, words },
    })
    .catch(() => undefined);
}

export function noteActivity(tabId, kind) {
  if (!kind || tabId === undefined || tabId === null) return;
  const id = Number(tabId);
  activity
    .update((items, now) => {
      // Only the last few seconds are ever shown.
      for (const [key, item] of Object.entries(items))
        if (now - Number(item?.at || 0) >= RECENT_MS) delete items[key];
      items[id] = { kind, at: now };
    })
    .catch(() => undefined);
  tellPage(id, "working", kind);
}

// The steps of the last RECENT_MS, by tab id.
export async function recentActivity(now = Date.now()) {
  const items = await activity.read().catch(() => ({}));
  const recent = {};
  for (const [tabId, item] of Object.entries(items))
    if (now - Number(item?.at || 0) < RECENT_MS) recent[tabId] = item;
  return recent;
}

// The worker checks these before every step on a page, not only when a call
// starts, so it keeps them in memory as well. Stop all is kept in local
// storage: it holds after Chrome restarts or the extension updates, until the
// user resumes. Pauses and ended tabs last for the browser session.
const held = { all: false, tabs: new Set(), ended: new Set() };
const loaded = (async () => {
  const [{ raStopped }, { raHold }] = await Promise.all([
    chrome.storage.local.get("raStopped"),
    chrome.storage.session.get("raHold"),
  ]);
  if (raStopped === true) held.all = true;
  for (const id of raHold?.tabs || []) held.tabs.add(Number(id));
  for (const id of raHold?.ended || []) held.ended.add(Number(id));
})().catch(() => undefined);

let saving = Promise.resolve();
function save() {
  const all = held.all;
  const raHold = { tabs: [...held.tabs], ended: [...held.ended] };
  saving = saving
    .then(() =>
      Promise.all([
        chrome.storage.local.set({ raStopped: all }),
        chrome.storage.session.set({ raHold }),
      ]),
    )
    .catch(() => undefined);
  return saving;
}

// Each change is made in memory at once, so a step that starts after it sees
// it, then written to storage.
async function change(edit) {
  await loaded;
  edit();
  await save();
}

export async function holdState() {
  await loaded;
  return { all: held.all, tabs: [...held.tabs] };
}

export const isPaused = (tabId) => held.tabs.has(Number(tabId));

// The tab whose sharing the user ended last, if any.
export const lastEndedTab = () => [...held.ended].at(-1);

export async function pauseTab(tabId) {
  const id = Number(tabId);
  await change(() => held.tabs.add(id));
  tellPage(id, "paused");
  return { ok: true };
}

export async function resumeTab(tabId) {
  const id = Number(tabId);
  await change(() => held.tabs.delete(id));
  tellPage(id, "resumed");
  return { ok: true };
}

// Stop all access holds every AI call in this browser until Resume, so the AI
// cannot open a new tab on an allowed site in place of the shared ones.
export async function stopAll() {
  await change(() => (held.all = true));
  return { ok: true };
}

export async function resumeAll() {
  await change(() => (held.all = false));
  return { ok: true };
}

// The user ended this tab's sharing (Off or the × in the popup). Until they
// share it again or close it, the AI is told not to reopen it on its own.
export async function endTab(tabId) {
  const id = Number(tabId);
  await change(() => {
    held.ended.delete(id);
    held.ended.add(id);
    // Only recent tabs matter; the list stays short.
    for (const old of [...held.ended].slice(0, -50)) held.ended.delete(old);
  });
}

export async function unendTab(tabId) {
  const id = Number(tabId);
  await loaded;
  if (!held.ended.has(id)) return;
  await change(() => held.ended.delete(id));
}

// A tab that is no longer shared forgets its pause and its last step.
export async function forgetTab(tabId) {
  const id = Number(tabId);
  await loaded;
  if (held.tabs.has(id)) await change(() => held.tabs.delete(id));
  await activity.update((items) => {
    delete items[id];
  });
  tellPage(id, "ended");
}

export const STOPPED_MESSAGE =
  "AI_STOPPED: the user stopped all AI access in this browser. If you were in the middle of a step, it may have finished. Do not try again on your own: tell the user what you were doing and ask whether to continue. They turn it back on with Resume in the RemoteArc Browser button in Chrome's toolbar.";

// Throws when the user stopped the AI, paused it on this tab, or ended this
// tab's sharing. Synchronous, so a check and the step after it cannot be split
// by a stop.
export function assertNotHeldNow(tabId) {
  if (held.all) throw new Error(STOPPED_MESSAGE);
  if (tabId === undefined || tabId === null) return;
  const id = Number(tabId);
  if (held.tabs.has(id))
    throw new Error(
      "TAB_PAUSED: the user paused your AI on this tab. If you were in the middle of a step, it may have finished. Tell the user what you were doing and ask whether to continue. They resume it from the RemoteArc Browser button in Chrome's toolbar; then call this again.",
    );
  if (held.ended.has(id))
    throw new Error(
      "TAB_STOPPED: the user stopped sharing this tab with you. Do not open it again, or its site in another tab, on your own: tell the user what you were doing and ask whether to continue. If they want you to, they share it again from the RemoteArc Browser button in Chrome's toolbar.",
    );
}

export async function assertNotHeld(tabId) {
  await loaded;
  assertNotHeldNow(tabId);
}

// The bar on the page can only take access away. Pause holds its own tab, if
// that tab is shared; Stop stops the AI in the whole browser, as Stop all
// access in the popup does, so it cannot carry on in another tab.
const PAGE_REQUESTS = ["ra-page-pause", "ra-page-stop"];
export const isPageRequest = (message) => PAGE_REQUESTS.includes(message?.type);

export async function pageRequest(message, tabId, { shared, stopEverything }) {
  if (message.type === "ra-page-pause") {
    if (!shared(tabId)) return { ok: false };
    return pauseTab(tabId);
  }
  await stopEverything();
  return { ok: true };
}
