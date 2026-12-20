import { patternOf, siteKey } from "./origins.js";
import { clearRequest } from "./site-requests.js";

// Sites the user allowed, and until when. Chrome's host permission is what
// lets the extension reach a site; this list records which permissions came
// through RemoteArc and when each one ends. A time-limited site is removed
// when its time is up, Chrome's permission included.

const HOUR = 3600000;
const END = "ra-site-end:";

// When an allowance chosen on the approval page ends: "hour", "today" (local
// midnight) or, for anything else, no end (null).
export function untilFor(duration, now = Date.now()) {
  if (duration === "hour") return now + HOUR;
  if (duration === "today") {
    const end = new Date(now);
    end.setHours(24, 0, 0, 0);
    return end.getTime();
  }
  return null;
}

const live = (entry, now = Date.now()) => Boolean(entry) && !(entry.until && entry.until <= now);

export async function siteList() {
  const { raSites } = await chrome.storage.local.get("raSites");
  return raSites || {};
}

// The sites the AI may use now, each with the time it ends (null: no end).
export async function allowedSites(now = Date.now()) {
  const allowed = {};
  for (const [key, entry] of Object.entries(await siteList()))
    if (live(entry, now)) allowed[key] = entry.until || null;
  return allowed;
}

// A site is allowed when the user granted Chrome's host permission for it
// through RemoteArc (popup or approval page), has not removed it, and its
// time, if it has one, is not up.
export async function siteAllowed(origin) {
  const key = siteKey(origin);
  if (!key) return false;
  if (!live((await siteList())[key])) return false;
  try {
    return await chrome.permissions.contains({ origins: [patternOf(origin)] });
  } catch {
    return false;
  }
}

// Chrome reports a grant of several sites while Share all tabs records the
// same sites, so changes to the list run one at a time and none is lost.
let siteUpdates = Promise.resolve();
function updateSites(change) {
  const next = siteUpdates.then(async () => {
    const sites = await siteList();
    if (change(sites) !== false) await chrome.storage.local.set({ raSites: sites });
  });
  siteUpdates = next.catch(() => undefined);
  return next;
}

async function schedule(key, until) {
  if (!chrome.alarms) return;
  if (until) await chrome.alarms.create(END + key, { when: until });
  else await chrome.alarms.clear(END + key);
}

// Records a site Chrome granted. until is a time, or null for no end; left
// out, a site already listed keeps its time (Chrome's own event has none).
export async function rememberSite(origin, until) {
  const key = siteKey(origin);
  if (!key) return;
  let changed = false;
  await updateSites((sites) => {
    if (sites[key] && until === undefined) return false;
    sites[key] = { grantedAt: sites[key]?.grantedAt || new Date().toISOString() };
    if (until) sites[key].until = until;
    changed = true;
  });
  if (changed) await schedule(key, until || null);
}

// One more hour from the later of now and the current end. A site with no
// end keeps having none.
export async function extendSite(origin) {
  const key = siteKey(origin);
  let until = null;
  await updateSites((sites) => {
    const entry = sites[key];
    if (!live(entry) || !entry.until) return false;
    entry.until = Math.max(entry.until, Date.now()) + HOUR;
    until = entry.until;
  });
  if (until) await schedule(key, until);
  return until;
}

export async function forgetSite(origin) {
  const key = siteKey(origin);
  await updateSites((sites) => {
    delete sites[key];
  });
  await schedule(key, null);
  try {
    await chrome.permissions.remove({ origins: [patternOf(origin)] });
  } catch {
    // a permission the manifest requires cannot be removed
  }
}

// Calls onEnd(origin) for each site whose time is up. Alarms can be lost
// when Chrome restarts, so a start also removes sites that ran out meanwhile
// and sets the others' alarms again.
export function watchSiteTimes(onEnd) {
  chrome.alarms?.onAlarm.addListener(async ({ name }) => {
    if (!name.startsWith(END)) return;
    const key = name.slice(END.length);
    const entry = (await siteList())[key];
    // Chrome may fire an alarm a little early; one set again later wins.
    if (entry?.until && entry.until <= Date.now() + 1000) await onEnd(key + "/");
  });
  return (async () => {
    for (const [key, entry] of Object.entries(await siteList())) {
      if (!entry.until) continue;
      if (live(entry)) await schedule(key, entry.until);
      else await onEnd(key + "/");
    }
  })();
}

// Chrome's own prompt grants the host permission; RemoteArc only records
// which sites came from it.
chrome.permissions.onAdded.addListener(async ({ origins }) => {
  for (const pattern of origins || []) {
    await rememberSite(pattern.replace(/\/\*$/, "/"));
    await clearRequest(pattern.replace(/\/\*$/, "/"));
  }
});
chrome.permissions.onRemoved.addListener(async ({ origins }) => {
  await updateSites((sites) => {
    for (const pattern of origins || []) delete sites[siteKey(pattern.replace(/\/\*$/, "/"))];
  });
});
