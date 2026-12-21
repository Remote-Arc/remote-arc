import { createRelayConnection } from "./relay-connection.js";
import { helloFor } from "./browser-device.js";
import { originOf, patternOf, siteKey } from "./origins.js";
import { deliverSecret, peekSecret, prepareSecret, spendSecret } from "./one-time-secrets.js";
import {
  activityKind,
  assertNotHeld,
  assertNotHeldNow,
  endTab,
  forgetTab,
  holdState,
  isPageRequest,
  isPaused,
  lastEndedTab,
  noteActivity,
  pageRequest,
  pauseTab,
  recentActivity,
  resumeAll,
  resumeTab,
  stopAll,
  unendTab,
} from "./ai-activity.js";
import { askForSite, clearRequest, openRequests, reviewRequest } from "./site-requests.js";
import {
  allowedSites,
  extendSite,
  forgetSite,
  rememberSite,
  siteAllowed,
  untilFor,
  watchSiteTimes,
} from "./site-access.js";
import { startPairing } from "./pairing.js";
import { menuClicked, setUpMenus } from "./page-menu.js";
import { shareTabsIn, windowSiteTargets } from "./window-share.js";
import { ballRequest, ballSettings, changeBall, isBallRequest, showBall } from "./side-ball.js";
import { forgetTimeline, noteStep, stepOf } from "./tab-timeline.js";
import { confirmSubmit, guardFinal } from "./submit-ledger.js";
import {
  answerHelp,
  clearHelp,
  helpDeclined,
  helpDone,
  pageHelpAnswer,
  pendingHelp,
  showHelpAgain,
} from "./tab-help.js";
import { changeUploads, readUpload, uploadGate, uploadSettings } from "./file-uploads.js";
import { sleep, waitComplete, watchLoad } from "./page-loads.js";

const READ_TOOLS = [
  "browser_list_tabs",
  "browser_get_current_tab",
  "browser_read_page",
  "browser_get_selected_text",
  "browser_extract_links",
  "browser_extract_table",
];
const INTERACT_TOOLS = ["browser_click", "browser_fill", "browser_open_tab", "browser_act"];
// The Relay calls these when the user enters a one-time secret; the AI only
// ever holds the handle and spends it through a fill.
const SECRET_TOOLS = ["secret_prepare", "secret_deliver"];
const TOOLS = [...READ_TOOLS, ...INTERACT_TOOLS, ...SECRET_TOOLS];
const VERSION = chrome.runtime.getManifest().version;
// The bar that shows the AI at work, and the ball on the edge of the page, go
// into the page with the page script.
const PAGE_SCRIPTS = [
  "page-indicator.js",
  "page-ball.js",
  "page-keys.js",
  "page-files.js",
  "content-script.js",
];

// Tabs the AI may use, by tab id. mode "tab": shared by the user from the
// popup; access ends when the tab leaves its page, unless the user allowed
// the site. mode "site": on a site the user allowed (opened by Remote Arc, or
// shared there); access follows the tab across pages of allowed sites.
const grants = new Map();

const storageGet = (keys) => chrome.storage.local.get(keys);
const storageSet = (values) => chrome.storage.local.set(values);

// Grants survive the service worker being suspended (Chrome stops idle
// workers), but not a browser restart.
const restored = (async () => {
  try {
    const { raGrants } = await chrome.storage.session.get("raGrants");
    for (const grant of raGrants || []) grants.set(grant.tabId, grant);
  } catch {
    // session storage unavailable: grants start empty
  }
})();

async function persistGrants() {
  try {
    await chrome.storage.session.set({ raGrants: Array.from(grants.values()) });
  } catch {
    // best effort
  }
}

async function credentials() {
  return storageGet(["deviceId", "deviceToken", "relayUrl", "deviceName"]);
}

async function activeTab() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  return tab || null;
}

// ---- Connection ----------------------------------------------------------

async function currentState(windowId) {
  await restored;
  const creds = await credentials();
  const tab = await activeTab();
  const origin = originOf(tab?.url || "");
  const sites = await allowedSites();
  return {
    connected: Boolean(creds.deviceId && creds.deviceToken),
    deviceName: creds.deviceName,
    socketConnected: relay.connected(),
    activeTab: tab?.id
      ? { id: tab.id, url: tab.url, title: tab.title, favIconUrl: tab.favIconUrl || "" }
      : null,
    activeGrant: tab?.id ? grants.get(tab.id) || null : null,
    activeSite: origin
      ? { origin, allowed: await siteAllowed(origin), until: sites[siteKey(origin)] || null }
      : null,
    sites: Object.keys(sites).sort(),
    siteUntil: sites,
    grants: await Promise.all(
      Array.from(grants.values()).map(async (grant) => ({
        ...grant,
        favIconUrl: (await chrome.tabs.get(grant.tabId).catch(() => null))?.favIconUrl || "",
      })),
    ),
    version: VERSION,
    allowCodes: await allowCodes(),
    windowShare: windowId !== undefined ? await windowShareTargets(windowId) : null,
    hold: await holdState(),
    activity: await recentActivity(),
    requests: await openRequests(),
    help: await pendingHelp(),
    ball: await ballSettings(),
    uploads: await uploadSettings(),
  };
}

const relay = createRelayConnection(
  credentials,
  (creds) =>
    helloFor(creds, VERSION, TOOLS, [
      "browser_tab_grant_v2",
      "browser_multi_tab_v1",
      "browser_interact_v1",
      "browser_site_grants_v1",
      "browser_act_v1",
      "browser_auth_policy_v1",
      "one_time_secret_v1",
      "browser_upload_v1",

      "device_probe_v1",
    ]),
  executeTool,
);
const connectSocket = relay.connect;

// ---- Tabs ----------------------------------------------------------------

async function resolveSharedTab(tabId, caller) {
  await restored;
  let grant = null;

  if (tabId !== undefined && tabId !== null) {
    grant = grants.get(Number(tabId)) || null;
  } else if (grants.size === 1) {
    grant = grants.values().next().value || null;
  } else if (grants.size > 1) {
    throw new Error("Multiple tabs are shared. Call browser_list_tabs and pass tab_id.");
  }

  if (!grant) {
    // With no tab named, no tab is shared: the one the user ended last, if
    // any, is the one the AI meant.
    assertNotHeldNow(tabId ?? lastEndedTab());
    throw new Error(
      "No matching shared tab. A shared tab stops being shared when it moves to another site. Ask the user to choose Read or Click & fill for the tab in the RemoteArc Browser popup, or to allow its site there, or open one with shared_tab_open, then call this again. Do not switch to remote debugging for this page: it asks the user to approve every step.",
    );
  }

  const tab = await chrome.tabs.get(grant.tabId).catch(() => null);
  if (!tab) {
    await revokeGrant(grant.tabId);
    throw new Error("The shared tab is no longer available.");
  }
  await assertNotHeld(tab.id);

  const origin = originOf(tab.url || "");
  if (grant.mode === "site") {
    // Without permission for the page the tab moved to, Chrome does not
    // even tell Remote Arc its address.
    if (!origin) {
      throw new Error(
        "SITE_NOT_ALLOWED: this tab moved to a site that is not allowed for AI. Ask the user to open the RemoteArc Browser popup on that tab and allow its site there, then call this again.",
      );
    }
    if (!(await siteAllowed(origin))) await askForSite(origin, { purpose: "moved", caller });
    if (grant.url !== tab.url || grant.origin !== origin) {
      grants.set(tab.id, { ...grant, url: tab.url, origin, title: tab.title || "" });
      await persistGrants();
    }
    return { tab, grant: grants.get(tab.id) };
  }

  if (tab.url !== grant.url) {
    const current = await followTab(grant, tab.url, tab.title);
    if (!current) {
      throw new Error(
        "SITE_NOT_ALLOWED: this tab moved to another site, so it is no longer shared. Ask the user to open the RemoteArc Browser popup on that tab and choose Read or Click & fill, or allow its site, then call this again. Do not switch to remote debugging for this page: it asks the user to approve every step.",
      );
    }
    return { tab, grant: current };
  }

  return { tab, grant };
}

// A shared tab keeps access on the site it was shared from, which is as far as
// Chrome keeps activeTab, and on sites the user allowed. Returns the grant for
// the new page, or null once access has ended.
async function followTab(grant, url, title) {
  const origin = originOf(url || "");
  const allowed = await siteAllowed(origin);
  const current = grants.get(grant.tabId) || null;
  if (current !== grant) return current;
  if (!allowed && (!origin || origin !== grant.origin)) {
    await revokeGrant(grant.tabId);
    return null;
  }
  const updated = { ...grant, url, title: title || grant.title };
  if (allowed) Object.assign(updated, { mode: "site", origin, permissions: ["read", "interact"] });
  grants.set(grant.tabId, updated);
  await persistGrants();
  return updated;
}

async function listSharedTabs() {
  await restored;
  const hold = await holdState();
  const items = [];
  for (const grant of grants.values()) {
    const tab = await chrome.tabs.get(grant.tabId).catch(() => null);
    if (!tab) {
      await revokeGrant(grant.tabId);
      continue;
    }
    items.push({
      tabId: grant.tabId,
      title: tab.title || grant.title || "",
      url: tab.url || grant.url,
      origin: grant.origin,
      permissions: grant.permissions || ["read"],
      mode: grant.mode || "tab",
      openedByRemoteArc: Boolean(grant.opened),
      paused: hold.tabs.includes(grant.tabId),
    });
  }
  return { tabs: items, allowed_sites: Object.keys(await allowedSites()).sort(), version: VERSION };
}

// Each step of work on a page is checked as it is sent, not only when the
// call began: a stop, a pause or the end of sharing since then ends the call.
const send = async (tabId, tool, args = {}) => {
  const kind = activityKind(tool, args);
  if (kind) {
    assertNotHeldNow(tabId);
    if (!grants.has(Number(tabId))) throw new Error("The shared tab is no longer available.");
    noteActivity(tabId, kind);
  }
  return chrome.tabs.sendMessage(tabId, { source: "remote-arc-browser", tool, arguments: args });
};

// Pausing a tab holds the AI on its site: it may not carry on in another tab.
function assertSiteNotPaused(origin) {
  for (const grant of grants.values())
    if (isPaused(grant.tabId) && siteKey(grant.origin) === siteKey(origin))
      throw new Error(
        "TAB_PAUSED: the user paused your AI on a tab of this site. Do not carry on in another tab: tell the user what you were doing and ask whether to continue. They resume it from the RemoteArc Browser button in Chrome's toolbar; then call this again.",
      );
}

// The page script is injected again after each page load.
async function ensureInjected(tabId) {
  try {
    const r = await send(tabId, "ra_ping");
    if (r?.ok) return;
  } catch {
    // not injected on this page yet
  }
  await chrome.scripting.executeScript({ target: { tabId }, files: PAGE_SCRIPTS });
}

async function quietIn(tabId, quietMs, limitMs) {
  try {
    return await send(tabId, "ra_quiet", { quiet_ms: quietMs, limit_ms: limitMs });
  } catch {
    return null;
  }
}

// After an action, waits for what it started: a page load to finish, or the
// page to stop changing. No fixed delays.
async function settle(tabId, watch, navWindowMs, quietMs, quietLimitMs) {
  if (navWindowMs > 0 && (await watch.started(navWindowMs))) {
    await waitComplete(tabId);
    await ensureInjected(tabId).catch(() => undefined);
    await quietIn(tabId, 150, 1500);
    return true;
  }
  if (quietLimitMs > 0) await quietIn(tabId, quietMs, quietLimitMs);
  return false;
}

async function groupTab(tabId) {
  try {
    const { raGroup } = await chrome.storage.session.get("raGroup");
    let groupId = raGroup;
    if (groupId !== undefined) {
      try {
        await chrome.tabGroups.get(groupId);
      } catch {
        groupId = undefined;
      }
    }
    groupId = await chrome.tabs.group(
      groupId !== undefined ? { tabIds: [tabId], groupId } : { tabIds: [tabId] },
    );
    await chrome.tabGroups.update(groupId, { title: "RemoteArc", color: "green" });
    await chrome.storage.session.set({ raGroup: groupId });
  } catch {
    // tab groups are a convenience
  }
}

async function snapshotOf(tabId) {
  await ensureInjected(tabId);
  return send(tabId, "browser_read_page");
}

async function openTab(args, assertLive, caller) {
  let url;
  try {
    url = new URL(String(args.url || ""));
  } catch {
    throw new Error("url must be a full http(s) address.");
  }
  if (url.protocol !== "https:" && url.protocol !== "http:")
    throw new Error("url must be a full http(s) address.");
  assertSiteNotPaused(url.origin);
  if (!(await siteAllowed(url.origin))) await askForSite(url.origin, { purpose: "open", caller });
  assertLive();
  const tab = await chrome.tabs.create({ url: url.href, active: Boolean(args.active) });
  await groupTab(tab.id);
  await waitComplete(tab.id);
  const now = await chrome.tabs.get(tab.id);
  const origin = originOf(now.url || "");
  if (!origin || !(await siteAllowed(origin))) {
    throw new Error(
      "SITE_NOT_ALLOWED: the page redirected to " +
        (origin || "a site that is not allowed") +
        ". Ask the user to allow that site, then open it again.",
    );
  }
  await ensureInjected(tab.id);
  const grant = {
    tabId: tab.id,
    title: now.title || "",
    url: now.url,
    origin,
    mode: "site",
    opened: true,
    grantedAt: new Date().toISOString(),
    permissions: ["read", "interact"],
  };
  // The page took a while to load: the user may have stopped or paused the
  // AI since. The check and the grant run together, with no wait between.
  assertLive();
  assertNotHeldNow();
  assertSiteNotPaused(origin);
  grants.set(tab.id, grant);
  await persistGrants();
  await showBadge(grant);
  await noteStep(tab.id, stepOf({ action: "open" }, now));
  const result = { ok: true, tabId: tab.id, url: now.url, title: now.title || "" };
  if (args.snapshot !== false) result.snapshot = await send(tab.id, "browser_read_page");
  assertNotHeldNow(tab.id);
  return result;
}

// ---- shared_tab_act --------------------------------------------------------

async function allowCodes() {
  const { raAllowCodes } = await storageGet("raAllowCodes");
  return raAllowCodes !== false;
}

async function act(args, assertLive, caller) {
  const action = String(args.action || "");
  if (action === "confirm") return confirmSubmit(args);

  const { tab, grant } = await resolveSharedTab(args.tab_id, caller);
  // A step only the user can do needs no Click & fill: the AI only shows it.
  if (action === "ask_help") {
    assertLive();
    assertNotHeldNow(tab.id);
    return answerHelp(tab, args, ensureInjected);
  }
  if (!grant.permissions?.includes("interact")) {
    throw new Error(
      "Click & fill is not enabled for this tab. Ask the user to enable it in the RemoteArc Browser popup, or to allow the site.",
    );
  }
  const tabId = tab.id;
  // Before each step: the call is still live, and the user has not stopped,
  // paused or ended this tab, or taken Click & fill away, since it began.
  const check = () => {
    assertLive();
    assertNotHeldNow(tabId);
    const current = grants.get(tabId);
    if (current && !current.permissions?.includes("interact"))
      throw new Error(
        "Click & fill is not enabled for this tab. Ask the user to enable it in the RemoteArc Browser popup, or to allow the site.",
      );
  };
  check();
  // An upload checks its field, then waits while the owner approves each one
  // (file-uploads.js). Acting on the tab ends a step the AI asked for; an
  // upload's ask ends only with that upload.
  const held = action === "upload" ? await uploadGate(tab, args, ensureInjected) : null;
  if (held) return held;
  await clearHelp(tabId, { upload: false });

  if (action === "close") {
    if (!grant.opened)
      throw new Error("Only tabs Remote Arc opened can be closed. Ask the user to close this tab.");
    await revokeGrant(tabId);
    assertLive();
    await chrome.tabs.remove(tabId);
    return { ok: true, action, tabId };
  }

  const watch = watchLoad(tabId);
  try {
    let result;
    let effect = null;
    let navigated = false;
    if (action === "navigate") {
      const target = originOf(String(args.url || ""));
      if (!target) throw new Error("url must be a full http(s) address.");
      assertSiteNotPaused(target);
      if (!(await siteAllowed(target))) await askForSite(target, { purpose: "navigate", caller });
      check();
      noteActivity(tabId, "navigate");
      await chrome.tabs.update(tabId, { url: String(args.url) });
      navigated = await settle(tabId, watch, 3000, 0, 0);
      result = { ok: true, action };
    } else if (action === "back" || action === "reload") {
      if (action === "back") {
        // Chrome's Back skips pages reached without a real user gesture,
        // which every scripted click is; the page's own history still has them.
        try {
          await chrome.tabs.goBack(tabId);
        } catch {
          await ensureInjected(tabId);
          check();
          const r = await send(tabId, "ra_back");
          if (r?.error) throw new Error(r.error);
        }
      } else {
        check();
        await chrome.tabs.reload(tabId);
      }
      navigated = await settle(tabId, watch, 2000, 150, 1500);
      result = { ok: true, action };
    } else if (action === "wait") {
      noteActivity(tabId, "wait");
      const limit = Math.min(Math.max(Number(args.timeout_ms) || 10000, 250), 30000);
      const until = Date.now() + limit;
      let met = false;
      let state = null;
      while (Date.now() < until && !met) {
        check();
        try {
          await ensureInjected(tabId);
          state = await send(tabId, "ra_state", { text: args.text || "" });
          met =
            (!args.text || state?.has_text) &&
            (!args.url_contains || String(state?.url || "").includes(String(args.url_contains)));
        } catch {
          state = null;
        }
        if (!met) await sleep(200);
      }
      if (!met)
        throw new Error(
          "WAIT_TIMEOUT: the page did not show " +
            (args.text ? '"' + args.text + '"' : "") +
            (args.url_contains ? ' a URL containing "' + args.url_contains + '"' : "") +
            " within " +
            limit +
            " ms.",
        );
      result = { ok: true, action, url: state?.url };
    } else {
      await ensureInjected(tabId);
      const auth = args._auth || {};
      const contentArgs = {
        ...args,
        allow_codes:
          auth.otp === true &&
          Array.isArray(auth.origins) &&
          auth.origins.includes(originOf(tab.url || "")) &&
          (await allowCodes()),
      };
      delete contentArgs._auth;
      // A one-time secret is filled like any value, so password, payment,
      // CAPTCHA, code and file fields stay blocked for it too.
      if (args.secret !== undefined) {
        if (action !== "fill" || args.value !== undefined)
          throw new Error("secret works only with action=fill, in place of value.");
        contentArgs.value = await peekSecret(String(args.secret), tab.url);
        delete contentArgs.secret;
      }
      if (action === "upload")
        contentArgs.file = await readUpload(args.file, (await credentials()).relayUrl);
      if (action === "click" || (action === "press" && ["Enter", "Space"].includes(args.key))) {
        const kind = await send(tabId, "ra_effect", {
          snapshot_id: args.snapshot_id,
          ref: args.ref,
          key: args.key,
        });
        if (kind?.error) throw new Error(kind.error);
        check();
        effect = await guardFinal(args, kind, tab);
        check();
        const response = await send(tabId, "ra_act", contentArgs);
        if (response?.error) throw new Error(response.error);
        navigated = await settle(tabId, watch, kind.may_navigate ? 1500 : 300, 150, 2000);
        result = response;
      } else {
        check();
        const response = await send(tabId, "ra_act", contentArgs);
        if (response?.error) throw new Error(response.error);
        if (args.secret !== undefined) await spendSecret(String(args.secret));
        const quietLimit = action === "scroll" ? 600 : action === "press" ? 1200 : 400;
        navigated = await settle(tabId, watch, action === "press" ? 300 : 0, 60, quietLimit);
        result = response;
      }
    }
    const now = await chrome.tabs.get(tabId).catch(() => null);
    const out = {
      ...result,
      tabId,
      url: now?.url || result?.url,
      title: now?.title || "",
      navigated,
    };
    if (effect) out.effect = effect;
    await noteStep(tabId, stepOf(args, out));
    if (action === "upload") await clearHelp(tabId);
    if (args.snapshot) out.snapshot = await snapshotOf(tabId);
    // Nothing read from the page goes back once the user has stopped it.
    assertNotHeldNow(tabId);
    return out;
  } finally {
    watch.stop();
  }
}

async function executeTool(tool, args, policy = {}, assertLive = () => {}) {
  // Policy comes from the authenticated Relay envelope, never tool arguments.
  args = { ...args, _auth: policy.browserAuth || {} };
  if (tool === "secret_prepare") return prepareSecret(args);
  if (tool === "secret_deliver") return deliverSecret(args);
  await assertNotHeld();
  if (tool === "browser_list_tabs") return listSharedTabs();
  // Which AI connection asks, for the Allow page; a label from the same envelope.
  const caller = policy.caller;
  if (tool === "browser_open_tab") return openTab(args, assertLive, caller);
  if (tool === "browser_act") return act(args, assertLive, caller);
  if (tool === "browser_fill") return act({ ...args, action: "fill" }, assertLive, caller);
  if (tool === "browser_click") return act({ ...args, action: "click" }, assertLive, caller);

  const { tab, grant } = await resolveSharedTab(args.tab_id, caller);

  if (tool === "browser_get_current_tab") {
    return {
      tabId: tab.id,
      url: tab.url,
      title: tab.title,
      permissions: grant.permissions || ["read"],
    };
  }

  if (!TOOLS.includes(tool)) throw new Error("Unsupported browser tool: " + tool);
  if (INTERACT_TOOLS.includes(tool) && !grant.permissions?.includes("interact")) {
    throw new Error(
      "Click & fill is not enabled for this tab. Ask the user to enable it in the RemoteArc Browser popup, or to allow the site.",
    );
  }

  await ensureInjected(tab.id);
  assertLive();
  const response = await send(tab.id, tool, args);

  if (response?.error) throw new Error(response.error);
  assertNotHeldNow(tab.id);
  await noteStep(tab.id, stepOf({ action: "read" }, tab));
  if (tool === "browser_read_page") {
    const auth = policy.browserAuth || {};
    response.authentication = {
      otp:
        auth.otp === true &&
        Array.isArray(auth.origins) &&
        auth.origins.includes(originOf(tab.url || "")) &&
        (await allowCodes()),
      captcha: false,
      mailbox: auth.mailbox || "",
      approval_location: "user takeover",
    };
  }
  return response;
}

// ---- Popup ------------------------------------------------------------------

const grantCurrentTab = async () => grantTab(await activeTab());

// Shares a tab: with the AI's site access if the user allowed its site, read only otherwise.
async function grantTab(tab) {
  if (!tab?.id || !tab.url) throw new Error("No active browser tab.");

  const url = new URL(tab.url);
  if (!["http:", "https:"].includes(url.protocol)) {
    throw new Error("Remote Arc only supports normal web pages.");
  }

  await chrome.scripting.executeScript({
    target: { tabId: tab.id },
    files: PAGE_SCRIPTS,
  });

  const allowed = await siteAllowed(url.origin);
  const grant = {
    tabId: tab.id,
    title: tab.title || "",
    url: tab.url,
    origin: url.origin,
    mode: allowed ? "site" : "tab",
    grantedAt: new Date().toISOString(),
    permissions: allowed ? ["read", "interact"] : ["read"],
  };

  grants.set(tab.id, grant);
  await persistGrants();
  await unendTab(tab.id);
  await showBadge(grant);
  return grant;
}

// ---- Share all tabs in a window (window-share.js) ----------------------------

async function windowShareTargets(windowId) {
  await restored;
  return windowSiteTargets(windowId, grants);
}

async function shareWindowTabs(windowId) {
  await restored;
  const result = await shareTabsIn(windowId, grants, async (grant) => {
    grants.set(grant.tabId, grant);
    await unendTab(grant.tabId);
    await showBadge(grant);
  });
  await persistGrants();
  return result;
}

// The badge on the toolbar button and the ball on the page, after a tab is
// shared and after each page load in it.
async function showBadge(grant, url = grant.url) {
  await chrome.action
    .setBadgeText({
      tabId: grant.tabId,
      text: grant.permissions?.includes("interact") ? "AI+" : "AI",
    })
    .catch(() => undefined);
  await chrome.action
    .setBadgeBackgroundColor({ tabId: grant.tabId, color: "#0369a1" })
    .catch(() => undefined);
  await showBall(grant, url, ensureInjected).catch(() => undefined);
}

async function setTabInteract(tabId, enabled) {
  const id = Number(tabId);
  const grant = grants.get(id);
  if (!grant) throw new Error("Share this tab before enabling Browser Interact.");

  const permissions = new Set(grant.permissions || ["read"]);
  if (enabled) permissions.add("interact");
  else permissions.delete("interact");
  permissions.add("read");

  const updated = { ...grant, permissions: Array.from(permissions) };
  grants.set(id, updated);
  await persistGrants();
  await chrome.action
    .setBadgeText({ tabId: id, text: enabled ? "AI+" : "AI" })
    .catch(() => undefined);
  return updated;
}

// The popup's Off / Read / Click & fill for the tab in front.
async function setTabAccess(level) {
  const tab = await activeTab();
  if (level === "off") {
    if (tab?.id) await endSharing(tab.id);
    return { ok: true };
  }
  const grant = grants.get(tab?.id) || (await grantCurrentTab());
  return setTabInteract(grant.tabId, level === "act");
}

async function revokeGrant(tabId) {
  const id = Number(tabId);
  if (!grants.has(id)) return;
  grants.delete(id);
  await chrome.action.setBadgeText({ tabId: id, text: "" }).catch(() => undefined);
  await persistGrants();
  await forgetTab(id);
  await clearHelp(id);
}

// The user ended this tab's sharing: the AI is told not to reopen it.
async function endSharing(tabId) {
  if (!grants.has(Number(tabId))) return;
  await endTab(tabId);
  await revokeGrant(tabId);
}

async function pauseShared(tabId) {
  if (!grants.has(Number(tabId))) return { ok: false };
  return pauseTab(tabId);
}

// Stop all access: the AI is held in the whole browser and every tab ends.
async function stopEverything() {
  await stopAll();
  await revokeAllGrants();
  return { ok: true };
}

async function revokeAllGrants() {
  for (const tabId of Array.from(grants.keys())) {
    await revokeGrant(tabId);
  }
}

async function removeSite(origin) {
  await forgetSite(origin);
  for (const grant of Array.from(grants.values())) {
    if (siteKey(grant.origin) === siteKey(origin) && grant.mode === "site")
      await revokeGrant(grant.tabId);
  }
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  // The bar this extension puts on a page can only take access away: pause
  // its own tab, or stop the AI in the whole browser.
  if (sender?.id === chrome.runtime.id && sender.tab?.id !== undefined && isPageRequest(message)) {
    pageRequest(message, sender.tab.id, {
      shared: (tabId) => grants.has(Number(tabId)),
      stopEverything,
    }).then(sendResponse, () => sendResponse({}));
    return true;
  }
  // The ball on a page: open the timeline, hide it on this site, or move it.
  if (sender?.id === chrome.runtime.id && sender.tab?.id !== undefined && isBallRequest(message)) {
    ballRequest(message, sender.tab).then(sendResponse, () => sendResponse({}));
    return true;
  }
  // Done, Allow or Don't allow on the bar of a page where the AI asked for a step.
  const pageAnswer =
    sender?.id === chrome.runtime.id && sender.tab?.id !== undefined && pageHelpAnswer(message);
  if (pageAnswer) {
    pageAnswer(sender.tab.id).then(sendResponse, () => sendResponse({}));
    return true;
  }
  // Only the extension's own pages (popup, approval page) send these; a
  // message from a script running inside a website is ignored.
  const fromExtensionPage =
    !sender?.tab || String(sender?.url || "").startsWith(chrome.runtime.getURL(""));
  if (sender?.id !== chrome.runtime.id || !fromExtensionPage) return false;
  (async () => {
    if (message?.type === "browser-state") return currentState(message.windowId);
    if (message?.type === "start-pairing") return startPairing(connectSocket);
    if (message?.type === "grant-current-tab") return grantCurrentTab();
    if (message?.type === "share-window-tabs") return shareWindowTabs(message.windowId);
    if (message?.type === "set-tab-interact")
      return setTabInteract(message.tabId, Boolean(message.enabled));
    if (message?.type === "set-tab-access") return setTabAccess(String(message.level));
    if (message?.type === "pause-tab") return pauseShared(message.tabId);
    if (message?.type === "resume-tab") return resumeTab(message.tabId);
    if (message?.type === "resume-all") return resumeAll();
    if (message?.type === "help-done") return helpDone(message.tabId);
    if (message?.type === "help-deny") return helpDeclined(message.tabId);
    if (message?.type === "upload-settings") return changeUploads(message);
    if (message?.type === "ball-settings")
      return changeBall(message, Array.from(grants.values()), ensureInjected);
    if (message?.type === "review-request") return reviewRequest(String(message.origin || ""));
    if (message?.type === "dismiss-request") {
      await clearRequest(String(message.origin || ""));
      return { ok: true };
    }
    if (message?.type === "site-allowed") {
      const origin = originOf(String(message.origin || ""));
      if (origin && (await chrome.permissions.contains({ origins: [patternOf(origin)] }))) {
        // The approval page sends how long; the popup's switch has no end.
        await rememberSite(origin, untilFor(message.duration));
        if (message.duration) await storageSet({ raSiteDuration: String(message.duration) });
        await clearRequest(origin);
      }
      return { ok: true, allowed: await siteAllowed(origin) };
    }
    if (message?.type === "extend-site")
      return { ok: true, until: await extendSite(String(message.origin || "")) };
    if (message?.type === "remove-site") {
      await removeSite(String(message.origin || ""));
      return { ok: true };
    }
    if (message?.type === "set-allow-codes") {
      await storageSet({ raAllowCodes: Boolean(message.enabled) });
      return { ok: true };
    }
    if (message?.type === "revoke-tab-id") {
      await endSharing(message.tabId);
      return { ok: true };
    }
    if (message?.type === "revoke-tab") {
      const tab = await activeTab();
      if (tab?.id) await endSharing(tab.id);
      return { ok: true };
    }
    if (message?.type === "revoke-all-tabs") {
      await revokeAllGrants();
      return { ok: true };
    }
    if (message?.type === "stop-all") return stopEverything();
    if (message?.type === "disconnect-browser") {
      relay.disconnect();
      await revokeAllGrants();
      await chrome.storage.local.remove(["deviceId", "deviceToken", "relayUrl", "deviceName"]);
      return { ok: true };
    }
    return { error: "unknown message" };
  })()
    .then(sendResponse)
    .catch((error) =>
      sendResponse({
        error: error instanceof Error ? error.message : String(error),
      }),
    );

  return true;
});

chrome.tabs.onUpdated.addListener((tabId, changeInfo, tab) => {
  const grant = grants.get(tabId);
  if (!grant) return;
  // Chrome clears a tab's badge when a new page loads. A tab on a site Remote
  // Arc cannot reach has no address here and keeps no badge.
  if (changeInfo.status === "complete" && tab?.url) showBadge(grant, tab.url);
  if (changeInfo.status === "complete") showHelpAgain(tabId, ensureInjected);
  if (grant.mode === "site" || !(changeInfo.status || changeInfo.url)) return;
  const url = changeInfo.url || tab?.url;
  if (url !== grant.url) followTab(grant, url, tab?.title);
});

chrome.tabs.onRemoved.addListener((tabId) => {
  if (grants.has(tabId)) revokeGrant(tabId);
  unendTab(tabId);
  forgetTimeline(tabId);
});

// Pairing stores the credentials; connect as soon as they change.
chrome.storage.onChanged.addListener((changes, area) => {
  if (area !== "local" || !changes.deviceToken) return;
  relay.disconnect();
  if (changes.deviceToken.newValue) connectSocket().catch(() => undefined);
});

// A time-limited site ends like one the user removed.
watchSiteTimes(removeSite).catch(() => undefined);
chrome.runtime.onStartup.addListener(() => connectSocket().catch(() => undefined));
chrome.runtime.onInstalled.addListener(() => {
  connectSocket().catch(() => undefined);
  setUpMenus().catch(() => undefined);
});
chrome.contextMenus.onClicked.addListener((info, tab) => {
  menuClicked(info, tab, {
    deviceId: async () => {
      const creds = await credentials();
      return (creds.deviceToken && creds.deviceId) || "";
    },
    pair: () => startPairing(connectSocket),
    share: async (target) => {
      await restored;
      return grants.get(target.id) || grantTab(target);
    },
    grant: grantTab,
  }).catch(() => undefined);
});
connectSocket().catch(() => undefined);
