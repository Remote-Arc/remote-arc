import { originOf } from "./origins.js";
import { say } from "./strings.js";
import { noteStep, stepOf } from "./tab-timeline.js";

// A step the AI asked the user to do on a shared tab (shared_tab_act with
// action ask_help): sign in, enter a code, answer a check. The bar on the
// page and the popup show it with "Done, continue" until the user presses it,
// the owner answers on their phone or in the Dashboard, the AI acts on the
// tab again, or the tab is no longer shared. An upload the user approves
// first (file-uploads.js) is shown the same way, with Allow and Don't allow;
// its answer stays through the AI's other steps, until that upload.
// Kept in session storage, so it ends with the browser session.

const HELP_MAX = 200;
const steps = new Map();

const loaded = (async () => {
  const { raHelp } = await chrome.storage.session.get("raHelp");
  for (const [id, step] of Object.entries(raHelp || {})) steps.set(Number(id), step);
})().catch(() => undefined);

let saving = Promise.resolve();
function save() {
  const raHelp = Object.fromEntries(steps);
  saving = saving.then(() => chrome.storage.session.set({ raHelp })).catch(() => undefined);
  return saving;
}

// The page bar shows the step until it is done; a page without the bar
// simply does not answer.
function tellPage(tabId, state, step = null) {
  const upload = Boolean(step?.upload);
  chrome.tabs
    .sendMessage(Number(tabId), {
      source: "remote-arc-browser",
      tool: "ra_indicator",
      arguments: {
        state,
        words: {
          needs: !step
            ? ""
            : upload
              ? say("page.uploadAsk", { file: step.upload })
              : say("page.needs", { help: step.help }),
          done: say(upload ? "page.uploadAllow" : "page.helpDone"),
          deny: upload ? say("page.uploadDeny") : "",
          stop: say("page.stop"),
          thanks: say("page.helpThanks"),
        },
      },
    })
    .catch(() => undefined);
}

export const helpText = (value) =>
  String(value ?? "")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, HELP_MAX);

// The AI asks, and asks again to check. "done" once the user pressed Done
// on the page or in the popup (the step then ends), else "waiting". One step
// per tab: a later ask on the same tab replaces its words.
export async function askHelp(tabId, origin, help) {
  await loaded;
  const id = Number(tabId);
  // An upload's answer is the upload's, not this step's.
  const step = steps.get(id)?.upload ? undefined : steps.get(id);
  if (step?.done) {
    steps.delete(id);
    await save();
    tellPage(id, "helped");
    return "done";
  }
  const next = { help, origin, at: step?.at || Date.now(), done: false };
  steps.set(id, next);
  await save();
  tellPage(id, "needs", next);
  // Asking again to check adds nothing to the timeline.
  if (step?.help !== help) await noteStep(id, stepOf({ action: "help", help }));
  return "waiting";
}

// shared_tab_act ask_help: shows the step, or clears it once the owner
// answered on their phone or in the Dashboard. Needs no Click & fill.
export async function answerHelp(tab, args, inject) {
  const origin = originOf(tab.url || "");
  const answer = { ok: true, action: "ask_help", origin, tab_id: tab.id };
  if (args.answered) {
    await clearHelp(tab.id);
    return { ...answer, help: "cleared" };
  }
  const help = helpText(args.help);
  if (!help) throw new Error("help must say what the user should do on this page.");
  await inject(tab.id).catch(() => undefined);
  return { ...answer, help: await askHelp(tab.id, origin, help) };
}

// An upload the owner approves first, by its key: "allowed" once they
// pressed Allow for it (kept until the upload is done, so a failed try can
// go again), "declined" for Don't allow (which ends the ask), else "waiting"
// while the bar and the popup show it.
export async function askUpload(tabId, origin, file, key = file) {
  await loaded;
  const id = Number(tabId);
  const step = steps.get(id);
  const same = Boolean(step?.upload) && step.key === key;
  if (same && step.declined) {
    steps.delete(id);
    await save();
    return "declined";
  }
  if (same && step.done) return "allowed";
  const next = { help: say("help.upload", { file }), upload: file, key, origin, at: Date.now() };
  steps.set(id, { ...next, done: false });
  await save();
  tellPage(id, "needs", next);
  if (!same) await noteStep(id, stepOf({ action: "uploadAsk", file }));
  return "waiting";
}

// The user did the step and pressed Done, or allowed the upload. The AI
// hears it the next time it checks.
export async function helpDone(tabId) {
  await loaded;
  const id = Number(tabId);
  const step = steps.get(id);
  if (!step || step.done || step.declined) return { ok: false };
  steps.set(id, { ...step, done: true });
  await save();
  tellPage(id, "helped");
  await noteStep(id, stepOf({ action: step.upload ? "uploadAllowed" : "helped" }));
  return { ok: true };
}

// Don't allow, for an upload: the bar goes, and the AI is told the next
// time it checks.
export async function helpDeclined(tabId) {
  await loaded;
  const id = Number(tabId);
  const step = steps.get(id);
  if (!step?.upload || step.done || step.declined) return { ok: false };
  steps.set(id, { ...step, declined: true });
  await save();
  tellPage(id, "ended");
  await noteStep(id, stepOf({ action: "uploadDeclined" }));
  return { ok: true };
}

// The step ends: answered in the app, the AI moved on, or the tab is no
// longer shared.
export async function clearHelp(tabId, { upload = true } = {}) {
  await loaded;
  const id = Number(tabId);
  // An upload's ask and its answer stay through the AI's other steps.
  if (!steps.has(id) || (!upload && steps.get(id).upload)) return;
  const waiting = !steps.get(id).done;
  steps.delete(id);
  await save();
  if (waiting) tellPage(id, "helped");
}

export async function clearAllHelp() {
  await loaded;
  for (const id of [...steps.keys()]) await clearHelp(id);
}

// Steps still waiting for the user, by tab id, for the popup.
export async function pendingHelp() {
  await loaded;
  const waiting = {};
  for (const [id, step] of steps) if (!step.done && !step.declined) waiting[id] = step;
  return waiting;
}

// What a press on the page's bar does, for a step waiting on that tab.
export const pageHelpAnswer = (message) =>
  message?.type === "ra-page-help-done"
    ? helpDone
    : message?.type === "ra-page-help-deny"
      ? helpDeclined
      : null;

// A page load takes the bar away: show the step again on the new page.
export async function showHelpAgain(tabId, inject) {
  await loaded;
  const step = steps.get(Number(tabId));
  if (!step || step.done || step.declined) return;
  await inject(Number(tabId)).catch(() => undefined);
  tellPage(tabId, "needs", step);
}
