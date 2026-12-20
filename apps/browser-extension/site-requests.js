import { originOf, siteKey } from "./origins.js";

// Sites the AI asked for that the user has not answered yet. The popup shows
// the newest one, and Review brings back the page that asks.

const REQUEST_LIFETIME_MS = 30 * 60 * 1000;

// `duration` picks the page's first choice: "hour" when the person asked for an hour.
const approvalUrl = (origin, duration) =>
  chrome.runtime.getURL(
    "approve.html?origin=" +
      encodeURIComponent(origin) +
      (duration ? "&duration=" + encodeURIComponent(duration) : ""),
  );

let updates = Promise.resolve();
function updateRequests(change) {
  const next = updates.then(async () => {
    const { raRequests } = await chrome.storage.session.get("raRequests");
    const items = raRequests || {};
    change(items, Date.now());
    await chrome.storage.session.set({ raRequests: items });
  });
  updates = next.catch(() => undefined);
  return next;
}

export function noteRequest(origin) {
  const key = siteKey(origin);
  if (!key) return Promise.resolve();
  return updateRequests((items, now) => {
    items[key] = { origin, at: now };
  });
}

export function clearRequest(origin) {
  const key = siteKey(origin);
  return updateRequests((items) => {
    delete items[key];
  });
}

// Newest first, without the ones older than REQUEST_LIFETIME_MS.
export async function openRequests(now = Date.now()) {
  const { raRequests } = await chrome.storage.session.get("raRequests").catch(() => ({}));
  return Object.values(raRequests || {})
    .filter((item) => item?.origin && now - Number(item.at || 0) < REQUEST_LIFETIME_MS)
    .sort((a, b) => b.at - a.at);
}

// Brings the approval page for a site to the front, or opens it.
export async function reviewRequest(origin, duration) {
  if (!originOf(origin)) throw new Error("The site in this request is not valid.");
  const url = approvalUrl(originOf(origin), duration);
  const open = (await chrome.tabs.query({})).find((tab) => tab.url === url);
  if (open?.id !== undefined) {
    await chrome.tabs.update(open.id, { active: true });
    if (open.windowId !== undefined)
      await chrome.windows?.update(open.windowId, { focused: true }).catch(() => undefined);
    return { ok: true };
  }
  await chrome.tabs.create({ url, active: true });
  return { ok: true };
}

const prompted = new Map();

// Shows the user a page with one Allow button for the site (Chrome then asks
// for the permission itself), at most once a minute. The call that needed it
// fails with SITE_NOT_ALLOWED so the AI asks the user and tries again.
export async function askForSite(origin) {
  const last = prompted.get(origin) || 0;
  await noteRequest(origin);
  if (Date.now() - last > 60000) {
    prompted.set(origin, Date.now());
    await reviewRequest(origin);
  }
  throw new Error(
    "SITE_NOT_ALLOWED: " +
      origin +
      " is not allowed for AI in this browser yet. Remote Arc opened a page in the user's browser with an Allow button; ask the user to click Allow there (once per site), then call this again.",
  );
}
