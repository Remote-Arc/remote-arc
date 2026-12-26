import { serialized } from "./ai-activity.js";
import { say } from "./strings.js";

// What the AI did in each shared tab, step by step: the side panel's timeline
// and the ball on the page (page-ball.js) show it. Kept in session storage, so
// it stays on this computer and ends with the browser session; a tab's steps
// go when the tab closes. A value the AI typed is kept short, and a one-time
// secret or a sign-in code is never kept.

const MAX_STEPS = 100;
const MAX_TABS = 30;
const VALUE_CHARS = 80;
// Steps further apart than this start a new run of work.
export const RUN_GAP_MS = 10 * 60000;

const timeline = serialized("raTimeline", () => ({}));

const clip = (value, chars) => {
  const text = String(value ?? "")
    .replace(/\s+/g, " ")
    .trim();
  return text.length > chars ? text.slice(0, chars - 1) + "…" : text;
};

// A page's address without its query or fragment, which can hold tokens.
export function placeOf(url) {
  try {
    const { host, pathname } = new URL(String(url || ""));
    return clip(host + (pathname === "/" ? "" : pathname), 120);
  } catch {
    return "";
  }
}

// The step a call that worked adds, or null for one the timeline leaves out
// (scrolling, waiting, confirming a submit). args are the AI's arguments with
// action, or { action: "open" | "read" } for a tab opened or read; result is
// what the page answered, or the tab.
export function stepOf(args = {}, result = {}) {
  const action = String(args.action || "");
  const name = clip(result?.name, 80);
  if (action === "open" || action === "navigate")
    return { kind: "open", place: placeOf(result?.url || args.url) };
  if (action === "back" || action === "reload") return { kind: action };
  if (action === "click" || action === "check" || action === "uncheck")
    return { kind: action, name };
  if (action === "fill") {
    // A secret, or any value where the AI may fill sign-in codes, is hidden.
    if (args.secret !== undefined || args._auth?.otp === true)
      return { kind: "fill", name, hidden: true };
    return { kind: "fill", name, value: clip(args.value, VALUE_CHARS) };
  }
  if (action === "fill_form")
    return {
      kind: "form",
      count: Array.isArray(args.fields) ? Math.min(args.fields.length, 40) : 0,
    };
  if (action === "select")
    return { kind: "select", name, value: clip(result?.selected, VALUE_CHARS) };
  if (action === "press") return { kind: "press", key: clip(args.key, 20) };
  if (action === "read") return { kind: "read", title: clip(result?.title, 120) };
  if (action === "help") return { kind: "help", help: clip(args.help, 200) };
  if (action === "helped") return { kind: "helped" };
  // A file's name, never where it came from or the link it came through.
  if (action === "upload")
    return { kind: "upload", name, file: clip(result?.uploaded?.name || args.file?.name, 120) };
  if (action === "uploadAsk") return { kind: "uploadAsk", file: clip(args.file, 120) };
  if (action === "uploadAllowed" || action === "uploadDeclined") return { kind: action };
  return null;
}

// What a step says, as a line and the detail under it.
export function describeStep(step, lang) {
  const named = (key) =>
    step.name ? say(`step.${key}`, { name: step.name }, lang) : say(`step.${key}Any`, {}, lang);
  switch (step.kind) {
    case "open":
      return { title: say("step.open", {}, lang), detail: step.place || "" };
    case "back":
    case "reload":
    case "helped":
    case "uploadAllowed":
    case "uploadDeclined":
      return { title: say(`step.${step.kind}`, {}, lang), detail: "" };
    case "upload":
      return { title: named("upload"), detail: step.file || "" };
    case "uploadAsk":
      return { title: say("step.uploadAsk", {}, lang), detail: step.file || "" };
    case "click":
    case "check":
    case "uncheck":
      return { title: named(step.kind), detail: "" };
    case "fill":
      return {
        title: named("fill"),
        detail: step.hidden ? say("step.hidden", {}, lang) : step.value || "",
      };
    case "form":
      return { title: say("step.form", { count: step.count }, lang), detail: "" };
    case "select":
      return { title: named("select"), detail: step.value || "" };
    case "press":
      return { title: say("step.press", { key: step.key }, lang), detail: "" };
    case "read":
      return { title: say("step.read", {}, lang), detail: step.title || "" };
    case "help":
      return { title: say("step.help", {}, lang), detail: step.help || "" };
    default:
      return { title: "", detail: "" };
  }
}

// The steps since the AI last went quiet for RUN_GAP_MS.
export function currentRun(steps = []) {
  let start = steps.length;
  while (start > 0) {
    const later = steps[start];
    if (later && later.at - steps[start - 1].at > RUN_GAP_MS) break;
    start -= 1;
  }
  return steps.slice(start);
}

// What the ball shows on hover: the last step and how many this run has.
export function ballSummary(steps = [], lang) {
  const run = currentRun(steps);
  const last = run.at(-1);
  return {
    text: last ? describeStep(last, lang).title : "",
    count: run.length,
  };
}

/** "Step {n}": the ball puts the number in itself, as it changes with each step. */
export const stepWords = () => say("ball.step", { n: "{n}" });

function tellBall(tabId, steps) {
  chrome.tabs
    .sendMessage(Number(tabId), {
      source: "remote-arc-browser",
      tool: "ra_ball",
      arguments: { step: ballSummary(steps), words: { step: stepWords() } },
    })
    .catch(() => undefined);
}

const lastAt = (steps) => Number(steps?.at(-1)?.at || 0);

// Adds a step. Reading the same page again only moves its time, so a check
// after every action does not fill the list.
export async function noteStep(tabId, step) {
  if (!step || tabId === undefined || tabId === null) return;
  const id = String(Number(tabId));
  let steps = [];
  await timeline
    .update((tabs, now) => {
      steps = tabs[id] || [];
      const last = steps.at(-1);
      if (step.kind === "read" && last?.kind === "read" && last.title === step.title) last.at = now;
      else steps.push({ ...step, at: now });
      tabs[id] = steps = steps.slice(-MAX_STEPS);
      const ids = Object.keys(tabs).sort((a, b) => lastAt(tabs[a]) - lastAt(tabs[b]));
      for (const old of ids.slice(0, Math.max(0, ids.length - MAX_TABS))) delete tabs[old];
    })
    .catch(() => undefined);
  tellBall(id, steps);
}

export async function timelineOf(tabId) {
  const tabs = await timeline.read().catch(() => ({}));
  return tabs[String(Number(tabId))] || [];
}

export async function forgetTimeline(tabId) {
  await timeline
    .update((tabs) => {
      delete tabs[String(Number(tabId))];
    })
    .catch(() => undefined);
}
