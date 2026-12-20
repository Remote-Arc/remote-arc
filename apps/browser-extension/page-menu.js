import { originOf, patternOf } from "./origins.js";
import { rememberSite, untilFor } from "./site-access.js";
import { clearRequest, reviewRequest } from "./site-requests.js";
import { say } from "./strings.js";

// RemoteArc on a web page's right-click menu: ask Arc about the page, share
// the tab with the AI to read, or let the AI use the site for an hour. Chrome
// puts the three under one RemoteArc Browser item.

export const DASHBOARD_ORIGIN = "https://agent.remotearc.app";
const MENU = [
  ["ra-ask-arc", "menu.askArc"],
  ["ra-share-tab", "menu.shareTab"],
  ["ra-site-hour", "menu.siteHour"],
];

export async function setUpMenus() {
  await chrome.contextMenus.removeAll();
  for (const [id, key] of MENU)
    chrome.contextMenus.create({
      id,
      title: say(key),
      contexts: ["page", "selection", "link", "image"],
      documentUrlPatterns: ["https://*/*", "http://*/*"],
    });
}

/**
 * The Dashboard's Arc chat with the tab attached, as the Dashboard reads it.
 * The address keeps its site and path only: a query or fragment can hold a
 * session or a one-time code, and none of it is needed to read the page.
 */
export function arcPageLink(deviceId, tab) {
  const link = new URL("/dashboard/agent/chat", DASHBOARD_ORIGIN);
  link.searchParams.set("page", deviceId + ":" + tab.id);
  link.searchParams.set(
    "title",
    String(tab.title || "")
      .trim()
      .slice(0, 200),
  );
  try {
    const { protocol, origin, pathname } = new URL(tab.url);
    if (protocol === "https:" || protocol === "http:")
      link.searchParams.set("url", origin + pathname);
  } catch {
    // A tab without a readable address goes without one.
  }
  return link.href;
}

/**
 * One click on the menu. `deps` are the worker's: `deviceId()` is this
 * browser's id on RemoteArc, empty until it is connected; `pair()` starts
 * connecting it; `share(tab)` shares a tab, keeping access it already has;
 * `grant(tab)` shares it again with what its site now allows.
 */
export function menuClicked(info, tab, deps) {
  const origin = originOf(tab?.url || "");
  if (!MENU.some(([id]) => id === info.menuItemId) || !origin || !(tab.id >= 0))
    return Promise.resolve();
  // Chrome asks for the site only during the click itself, so before any await.
  const asked =
    info.menuItemId === "ra-site-hour"
      ? chrome.permissions.request({ origins: [patternOf(origin)] }).then(
          (granted) => (granted ? "granted" : "declined"),
          () => "page",
        )
      : null;
  return (async () => {
    if (asked) {
      const answer = await asked;
      // Without the click (an older Chrome), the approval page asks instead, set to an hour.
      if (answer === "page") return reviewRequest(origin, "hour");
      if (answer === "declined") return;
      await rememberSite(origin, untilFor("hour"));
      await clearRequest(origin);
    }
    const deviceId = await deps.deviceId();
    if (!deviceId) return deps.pair();
    if (asked) return deps.grant(tab);
    await deps.share(tab);
    if (info.menuItemId === "ra-ask-arc")
      await chrome.tabs.create({
        url: arcPageLink(deviceId, tab),
        index: tab.index + 1,
        openerTabId: tab.id,
      });
  })();
}
