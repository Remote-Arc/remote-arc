import { originOf, siteKey } from "./origins.js";

// Sites the AI asked for that the user has not answered yet. The popup shows
// the newest one, and Review brings back the page that asks.

const REQUEST_LIFETIME_MS = 30 * 60 * 1000;

const approvalUrl = (origin) =>
  chrome.runtime.getURL("approve.html?origin=" + encodeURIComponent(origin));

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
export async function reviewRequest(origin) {
  if (!originOf(origin)) throw new Error("The site in this request is not valid.");
  const url = approvalUrl(originOf(origin));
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
