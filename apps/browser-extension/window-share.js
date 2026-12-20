import { originOf, patternOf } from "./origins.js";
import { rememberSite, siteAllowed } from "./site-access.js";

// Share all tabs in a window: every web page in it is shared like a tab on an
// allowed site. The worker passes its shared tabs (by tab id) and what to do
// with each newly shared one.

// Web pages in a window that are not yet shared with Click & fill. Browser and
// extension pages are never shared.
async function windowTabs(windowId, grants) {
  const tabs = await chrome.tabs.query({ windowId: Number(windowId) });
  return tabs.filter(
    (tab) => tab.id !== undefined && originOf(tab.url || "") && grants.get(tab.id)?.mode !== "site",
  );
}

// What the popup asks Chrome for, straight from the click: one prompt that
// names every site still needed for this window's tabs.
export async function windowSiteTargets(windowId, grants) {
  const tabs = await windowTabs(windowId, grants);
  const sites = new Set();
  for (const tab of tabs) {
    const origin = originOf(tab.url);
    if (!(await siteAllowed(origin))) sites.add(patternOf(origin));
  }
  return { tabs: tabs.length, sites: Array.from(sites) };
}

// After Chrome granted the sites, shares every web page in the window like a
// tab on an allowed site: read and Click & fill, kept across its site. Tabs on
// a site Chrome did not grant are left out and reported.
export async function shareTabsIn(windowId, grants, share) {
  let shared = 0;
  const skipped = new Set();
  for (const tab of await windowTabs(windowId, grants)) {
    const origin = originOf(tab.url);
    const granted = await chrome.permissions
      .contains({ origins: [patternOf(origin)] })
      .catch(() => false);
    if (granted) await rememberSite(origin);
    if (!granted || !(await siteAllowed(origin))) {
      skipped.add(origin);
      continue;
    }
    await share({
      ...grants.get(tab.id),
      tabId: tab.id,
      title: tab.title || "",
      url: tab.url,
      origin,
      mode: "site",
      grantedAt: new Date().toISOString(),
      permissions: ["read", "interact"],
    });
    shared += 1;
  }
  return { ok: true, shared, skipped: Array.from(skipped) };
}
