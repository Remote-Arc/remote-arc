import { originOf, siteKey } from "./origins.js";
import { siteAllowed } from "./site-access.js";
import { say } from "./strings.js";
import { ballSummary, stepWords, timelineOf } from "./tab-timeline.js";

// The ball on the edge of a shared tab's page (page-ball.js). It shows that
// the AI may use the page and what it did last; a click opens the side
// panel's timeline. It is only on shared tabs, never on a site where the user
// hid it, and nowhere once they turn it off in settings.

const MAX_HIDDEN = 200;
const TOP = { least: 0.08, most: 0.85, start: 0.35 };

export async function ballSettings() {
  const { raBall, raBallHidden, raBallTop } = await chrome.storage.local.get([
    "raBall",
    "raBallHidden",
    "raBallTop",
  ]);
  return {
    on: raBall !== false,
    hidden: Array.isArray(raBallHidden) ? raBallHidden : [],
    top: Number.isFinite(raBallTop) ? raBallTop : TOP.start,
  };
}

function tellBall(tabId, args) {
  chrome.tabs
    .sendMessage(Number(tabId), { source: "remote-arc-browser", tool: "ra_ball", arguments: args })
    .catch(() => undefined);
}

// The page the tab was shared on, or a page of a site the user allowed.
async function mayShow(grant, url, settings) {
  const origin = originOf(url || "");
  const key = siteKey(origin);
  if (!settings.on || !key || settings.hidden.includes(key)) return false;
  return (grant.mode !== "site" && origin === grant.origin) || (await siteAllowed(origin));
}

// Puts the ball on a shared tab's page, after it is shared and after each
// page load.
export async function showBall(grant, url, inject) {
  const settings = await ballSettings();
  if (!(await mayShow(grant, url, settings))) return;
  try {
    await inject(grant.tabId);
  } catch {
    return;
  }
  tellBall(grant.tabId, {
    show: true,
    top: settings.top,
    words: {
      open: say("ball.open"),
      hide: say("ball.hide"),
      idle: say("ball.idle"),
      step: stepWords(),
    },
    step: ballSummary(await timelineOf(grant.tabId)),
  });
}

async function hideOnTabs(match) {
  const tabs = await chrome.tabs.query({}).catch(() => []);
  for (const tab of tabs) if (tab.id !== undefined && match(tab)) tellBall(tab.id, { show: false });
}

// The × on the ball: never on this site again, until the user shows it on
// every site from settings.
async function hideOnSite(url) {
  const key = siteKey(originOf(url || ""));
  if (!key) return { ok: false };
  const { hidden } = await ballSettings();
  if (!hidden.includes(key))
    await chrome.storage.local.set({ raBallHidden: [...hidden, key].slice(-MAX_HIDDEN) });
  await hideOnTabs((tab) => siteKey(originOf(tab.url || "")) === key);
  return { ok: true };
}

// Where the user dragged the ball, as a share of the window's height. Every
// page uses it from then on.
async function moveBall(top) {
  const share = Number(top);
  if (!Number.isFinite(share)) return { ok: false };
  await chrome.storage.local.set({ raBallTop: Math.min(TOP.most, Math.max(TOP.least, share)) });
  return { ok: true };
}

const BALL_REQUESTS = ["ra-ball-open", "ra-ball-hide", "ra-ball-move"];
export const isBallRequest = (message) => BALL_REQUESTS.includes(message?.type);

// What the ball on a page asks. Chrome opens the side panel only in the
// click's own turn, so it is asked before anything else is awaited.
export function ballRequest(message, tab) {
  if (message.type === "ra-ball-open") {
    if (!chrome.sidePanel?.open) return Promise.resolve({ ok: false });
    return chrome.sidePanel.open({ windowId: tab.windowId }).then(() => ({ ok: true }));
  }
  if (message.type === "ra-ball-move") return moveBall(message.top);
  return hideOnSite(tab.url);
}

// The settings switch, and "show on every site again". grants are the shared
// tabs, which get the ball back when it is turned on.
export async function changeBall(message, grants, inject) {
  if (message.enabled !== undefined)
    await chrome.storage.local.set({ raBall: Boolean(message.enabled) });
  if (message.everywhere) await chrome.storage.local.set({ raBallHidden: [] });
  const settings = await ballSettings();
  if (!settings.on) await hideOnTabs(() => true);
  else
    for (const grant of grants) {
      const tab = await chrome.tabs.get(grant.tabId).catch(() => null);
      if (tab) await showBall(grant, tab.url, inject);
    }
  return { ok: true, on: settings.on, hidden: settings.hidden.length };
}
