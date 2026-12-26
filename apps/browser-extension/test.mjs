import assert from "node:assert/strict";
import fs from "node:fs";
import vm from "node:vm";

class HTMLElement {
  constructor(tagName, attrs = {}) {
    this.tagName = tagName.toUpperCase();
    this.attrs = { ...attrs };
    this.disabled = false;
    this.isConnected = true;
    this.isContentEditable = false;
    this.innerText = attrs.text || "";
    this.textContent = attrs.text || "";
    this.events = [];
    this.clickCount = 0;
  }
  getAttribute(name) {
    return this.attrs[name] ?? null;
  }
  getBoundingClientRect() {
    return { width: 120, height: 24 };
  }
  focus() {
    this.focused = true;
  }
  dispatchEvent(event) {
    this.events.push(event.type);
    if (event.type === "click") this.clickCount += 1;
    return true;
  }
}

class SVGAElement {}

class HTMLInputElement extends HTMLElement {
  constructor(attrs = {}) {
    super("input", attrs);
    this.type = attrs.type || "text";
    this.autocomplete = attrs.autocomplete || "";
    this._value = "";
  }
  get value() {
    return this._value;
  }
  set value(value) {
    this._value = String(value);
  }
}

class HTMLTextAreaElement extends HTMLElement {
  constructor(attrs = {}) {
    super("textarea", attrs);
    this._value = "";
  }
  get value() {
    return this._value;
  }
  set value(value) {
    this._value = String(value);
  }
}

class HTMLSelectElement extends HTMLElement {
  constructor(attrs = {}) {
    super("select", attrs);
    this.options = [];
    this._value = "";
  }
  get value() {
    return this._value;
  }
  set value(value) {
    this._value = String(value);
  }
}

class Event {
  constructor(type, options = {}) {
    this.type = type;
    this.bubbles = Boolean(options.bubbles);
    this.composed = Boolean(options.composed);
  }
}

const textInput = new HTMLInputElement({ placeholder: "Email" });
const passwordInput = new HTMLInputElement({ type: "password", placeholder: "Password" });
const button = new HTMLElement("button", { text: "Continue" });

const document = {
  body: { innerText: "Example page" },
  querySelectorAll(selector) {
    if (selector === "h1,h2,h3") return [];
    if (selector === "a[href],svg a") return [];
    if (selector === "table") return [];
    return [textInput, passwordInput, button];
  },
};

let listener = null;
const chrome = {
  runtime: {
    onMessage: {
      addListener(fn) {
        listener = fn;
      },
    },
  },
};

const context = vm.createContext({
  console,
  chrome,
  document,
  location: { href: "https://example.com/form", origin: "https://example.com" },
  getComputedStyle: () => ({ visibility: "visible", display: "block" }),
  getSelection: () => ({ toString: () => "selected" }),
  HTMLElement,
  HTMLInputElement,
  HTMLTextAreaElement,
  HTMLSelectElement,
  SVGAElement,
  Event,
  // The page is not laid out here, so a click goes straight to its element;
  // where it lands on a real page is in click-test.mjs.
  Element: HTMLElement,
  MouseEvent: Event,
  PointerEvent: Event,
  innerWidth: 0,
  innerHeight: 0,
  screenLeft: 0,
  screenTop: 0,
  setTimeout,
  clearTimeout,
  Date,
  Map,
  Set,
  Array,
  String,
  Number,
  Boolean,
  Object,
  Error,
});

// The page scripts the AI acts through, in the order the worker injects them (PAGE_SCRIPTS).
const pageScripts = ["page-click.js", "page-keys.js", "page-files.js", "content-script.js"].map(
  (file) => ({
    file,
    source: fs.readFileSync(new URL("./" + file, import.meta.url), "utf8"),
  }),
);
const loadPageScripts = (into) => {
  for (const { file, source } of pageScripts) vm.runInContext(source, into, { filename: file });
};
loadPageScripts(context);
assert.equal(typeof listener, "function", "content script should register a message listener");

const call = (tool, args = {}) =>
  new Promise((resolve) => {
    let settled = false;
    const finish = (value) => {
      if (!settled) {
        settled = true;
        resolve(value);
      }
    };
    listener({ source: "remote-arc-browser", tool, arguments: args }, {}, finish);
    setTimeout(() => finish(undefined), 20);
  });

const snapshot = await call("browser_read_page");
assert.match(snapshot.snapshotId, /^s/);
assert.equal(snapshot.interactiveElements.length, 3);
assert.equal(
  JSON.stringify(
    snapshot.interactiveElements.map(({ ref, canFill, sensitive }) => ({
      ref,
      canFill,
      sensitive,
    })),
  ),
  JSON.stringify([
    { ref: "e1", canFill: true, sensitive: false },
    { ref: "e2", canFill: false, sensitive: true },
    { ref: "e3", canFill: false, sensitive: false },
  ]),
);

const fill = await call("browser_fill", {
  snapshot_id: snapshot.snapshotId,
  ref: "e1",
  value: "sam@example.com",
});
assert.equal(fill.ok, true);
assert.equal(textInput.value, "sam@example.com");
assert.deepEqual(textInput.events, ["input", "change"]);

const sensitiveFill = await call("browser_fill", {
  snapshot_id: snapshot.snapshotId,
  ref: "e2",
  value: "secret",
});
assert.match(sensitiveFill.error, /blocks filling password/);
assert.equal(passwordInput.value, "");

const click = await call("browser_click", {
  snapshot_id: snapshot.snapshotId,
  ref: "e3",
});
assert.equal(click.ok, true);
await new Promise((resolve) => setTimeout(resolve, 5));
assert.equal(button.clickCount, 1);

const staleClick = await call("browser_click", {
  snapshot_id: snapshot.snapshotId,
  ref: "e3",
});
assert.match(staleClick.error, /Snapshot is stale/);

// A long site sidebar comes before the page's own controls in the document,
// as on the Cloudflare dashboard. The snapshot lists an open dialog first,
// then the page content, then navigation, and says what it left out.
{
  const placed = (tag, attrs, region) =>
    Object.assign(new HTMLElement(tag, attrs), {
      closest(selector) {
        return region &&
          selector
            .split(",")
            .map((s) => s.trim())
            .includes(region)
          ? { closest: () => null }
          : null;
      },
    });
  const sidebar = Array.from({ length: 300 }, (_, i) =>
    placed("a", { href: "/nav/" + i, text: "Nav " + i }, "nav"),
  );
  const pageHeader = placed("button", { text: "Account menu" }, "header");
  const editButtons = [
    placed("button", { text: "Edit SPF" }),
    placed("button", { text: "Edit DKIM" }),
  ];
  const dialogButton = placed("button", { text: "Copy DKIM" }, "[role='dialog']");
  let listen = null;
  const pageContext = vm.createContext({
    ...Object.fromEntries(
      [
        "console",
        "HTMLElement",
        "HTMLInputElement",
        "HTMLTextAreaElement",
        "HTMLSelectElement",
        "SVGAElement",
        "Event",
        "Element",
        "MouseEvent",
        "PointerEvent",
        "innerWidth",
        "innerHeight",
        "screenLeft",
        "screenTop",
        "setTimeout",
        "clearTimeout",
        "Date",
        "Map",
        "Set",
        "Array",
        "String",
        "Number",
        "Boolean",
        "Object",
        "Error",
        "getComputedStyle",
        "getSelection",
        "location",
      ].map((k) => [k, context[k]]),
    ),
    chrome: {
      runtime: {
        onMessage: {
          addListener(fn) {
            listen = fn;
          },
        },
      },
    },
    document: {
      body: { innerText: "DNS records" },
      querySelectorAll(selector) {
        if (selector === "h1,h2,h3") return [];
        return [pageHeader, ...sidebar, ...editButtons, dialogButton];
      },
    },
  });
  loadPageScripts(pageContext);
  const page = await new Promise((resolve) =>
    listen({ source: "remote-arc-browser", tool: "browser_read_page", arguments: {} }, {}, resolve),
  );
  const names = page.interactiveElements.map((e) => e.name);
  assert.equal(page.interactiveElements.length, 250, "the element cap still holds");
  assert.deepEqual(
    [...names.slice(0, 3)],
    ["Copy DKIM", "Edit SPF", "Edit DKIM"],
    "a dialog, then the page's own controls, come before the sidebar",
  );
  assert.equal(page.interactiveElements[0].region, "dialog");
  assert.equal(page.interactiveElements[1].region, undefined);
  assert.equal(page.interactiveElements[3].region, "navigation");
  assert.deepEqual(
    [...page.interactiveElements.slice(0, 4).map((e) => e.ref)],
    ["e1", "e2", "e3", "e4"],
  );
  assert.equal(page.omittedElements, 54, "the snapshot says how many controls it left out");
  assert.equal(
    names[3],
    "Account menu",
    "a site header is ranked with navigation, after the page content",
  );
  assert.equal(names.includes("Nav 299"), false, "the end of the sidebar is what is left out");
  const clickEdit = await new Promise((resolve) =>
    listen(
      {
        source: "remote-arc-browser",
        tool: "browser_click",
        arguments: { snapshot_id: page.snapshotId, ref: "e3" },
      },
      {},
      resolve,
    ),
  );
  assert.equal(clickEdit.ok, true);
  await new Promise((resolve) => setTimeout(resolve, 5));
  assert.equal(editButtons[1].clickCount, 1, "a ref clicks the control it was listed for");
}

const workerSource = fs.readFileSync(new URL("./service-worker.js", import.meta.url), "utf8");
assert.match(workerSource, /"browser_click"/);
assert.match(workerSource, /"browser_fill"/);
assert.match(workerSource, /permissions\?\.includes\("interact"\)/);
assert.match(workerSource, /const grants = new Map\(\)/);
assert.doesNotMatch(workerSource, /MAX_SHARED_TABS|sharedTabsLimit|grantLimit/);

const manifest = JSON.parse(fs.readFileSync(new URL("./manifest.json", import.meta.url), "utf8"));
assert.equal(manifest.version, "0.5.1");
// tabs lets Share all tabs see which sites a window's tabs are on, so Chrome
// can be asked for them in one prompt. The AI still sees only shared tabs.
// alarms ends a site allowed for a limited time, even while the worker sleeps.
// sidePanel shows the timeline of what the AI did, and contextMenus puts
// RemoteArc on a page's right-click menu (neither shows an install warning).
assert.deepEqual(
  manifest.permissions.sort(),
  [
    "activeTab",
    "alarms",
    "contextMenus",
    "scripting",
    "sidePanel",
    "storage",
    "tabGroups",
    "tabs",
  ].sort(),
);
assert.deepEqual(manifest.side_panel, { default_path: "side-panel.html" });
// Sites are granted one at a time through Chrome's own prompt; nothing is
// granted up front except the Remote Arc relay.
assert.deepEqual(manifest.host_permissions, ["https://mcp.remotearc.app/*"]);
// The Remote Arc logo, at every size Chrome and the Web Store use.
for (const [size, file] of Object.entries({ ...manifest.icons, ...manifest.action.default_icon })) {
  const png = fs.readFileSync(new URL("./" + file, import.meta.url));
  assert.equal(png.readUInt32BE(16), Number(size), file + " width");
  assert.equal(png.readUInt32BE(20), Number(size), file + " height");
}
assert.deepEqual(Object.keys(manifest.icons), ["16", "32", "48", "128"]);
assert.deepEqual(manifest.optional_host_permissions.sort(), ["http://*/*", "https://*/*"]);
assert.equal(
  manifest.permissions.includes("debugger") ||
    manifest.permissions.includes("cookies") ||
    manifest.permissions.includes("history"),
  false,
);
assert.match(workerSource, /SITE_NOT_ALLOWED/);

// Exercise the worker against asynchronous Chrome-like storage. Calls may
// overlap across different tabs, and storage reads return independent copies.
const disk = {};
const event = () => ({
  listeners: [],
  addListener(listener) {
    this.listeners.push(listener);
  },
  removeListener(listener) {
    this.listeners = this.listeners.filter((l) => l !== listener);
  },
});
const sentToPage = [];
let pageAnswer = null;
const fakeTabs = new Map();
const injected = new Set();
const badges = new Map();
const tabUpdated = event();
const deniedPatterns = new Set();
const removedPatterns = [];
const alarms = new Map();
const sessionDisk = {};
const menuItems = [];
const workerContext = vm.createContext({
  console,
  URL,
  setTimeout,
  clearTimeout,
  setInterval,
  clearInterval,
  crypto: globalThis.crypto,
  TextEncoder,
  TextDecoder,
  atob,
  btoa,
  chrome: {
    runtime: {
      id: "fixture",
      getManifest: () => ({ version: "0.4.0" }),
      getURL: (part) => "chrome-extension://fixture/" + part,
      onMessage: event(),
      onStartup: event(),
      onInstalled: event(),
    },
    storage: {
      local: {
        async get() {
          await Promise.resolve();
          return structuredClone(disk);
        },
        async set(values) {
          await Promise.resolve();
          Object.assign(disk, structuredClone(values));
        },
      },
      session: {
        async get(key) {
          return key in sessionDisk ? { [key]: structuredClone(sessionDisk[key]) } : {};
        },
        async set(values) {
          Object.assign(sessionDisk, structuredClone(values));
        },
      },
      onChanged: event(),
    },
    permissions: {
      onAdded: event(),
      onRemoved: event(),
      async contains({ origins }) {
        return !deniedPatterns.has(origins?.[0]);
      },
      async remove({ origins }) {
        removedPatterns.push(...origins);
        return true;
      },
    },
    contextMenus: {
      onClicked: event(),
      create(item) {
        menuItems.push(item);
      },
      async removeAll() {
        menuItems.length = 0;
      },
    },
    alarms: {
      onAlarm: event(),
      async create(name, { when }) {
        alarms.set(name, when);
      },
      async clear(name) {
        return alarms.delete(name);
      },
    },
    action: {
      async setBadgeText({ tabId, text }) {
        badges.set(tabId, text);
      },
      async setBadgeBackgroundColor() {},
    },
    scripting: {
      async executeScript({ target }) {
        injected.add(target.tabId);
      },
    },
    tabs: {
      onUpdated: tabUpdated,
      onRemoved: event(),
      async get(tabId) {
        return fakeTabs.get(tabId) || null;
      },
      async query({ windowId }) {
        return [...fakeTabs.values()].filter((tab) => tab.windowId === windowId);
      },
      async sendMessage(tabId, message) {
        if (!injected.has(tabId)) throw new Error("Could not establish connection.");
        sentToPage.push(message);
        if (message.tool === "ra_act" && pageAnswer) return pageAnswer(message);
        return message.tool === "ra_ping"
          ? { ok: true }
          : message.tool === "ra_act"
            ? { ok: true, action: "fill", length: String(message.arguments.value ?? "").length }
            : { text: "page text" };
      },
    },
  },
});
// The worker's modules, loaded in import order. Each runs in its own scope,
// as an ES module does, and puts what it exports where the worker finds it.
const IMPORTS = /^import\s[^;]*?from\s+"\.\/[^"]+";\s*$/gm;
function loadModule(file, context) {
  const source = fs.readFileSync(new URL("./" + file, import.meta.url), "utf8");
  const names = [
    ...source.matchAll(/^export (?:async function|function|const|let|class) (\w+)/gm),
  ].map((match) => match[1]);
  const body = source
    .replace(IMPORTS, "")
    .replace(/^export (?=async |function |const |let |class )/gm, "");
  vm.runInContext(
    `Object.assign(globalThis, (() => {\n${body}\nreturn { ${names.join(", ")} };\n})());`,
    context,
    { filename: file },
  );
}
for (const file of [
  "origins.js",
  "strings.js",
  "one-time-secrets.js",
  "ai-activity.js",
  "site-requests.js",
  "site-access.js",
  "browser-device.js",
  "pairing.js",
  "window-share.js",
  "submit-ledger.js",
  "tab-timeline.js",
  "side-ball.js",
  "page-menu.js",
  "tab-help.js",
  "file-uploads.js",
  "page-loads.js",
  "relay-connection.js",
])
  loadModule(file, workerContext);
vm.runInContext(workerSource.replace(IMPORTS, ""), workerContext, {
  filename: "service-worker.js",
});
const tabForSubmit = { url: "https://example.com/shop" },
  effect = { kind: "final", target: "order-form", label: "Place order" };
const submitArgs = (key) => ({ effect: "submit", idempotency_key: key });
const parallel = await Promise.allSettled([
  workerContext.guardFinal(submitArgs("one-key"), effect, tabForSubmit),
  workerContext.guardFinal(submitArgs("one-key"), effect, tabForSubmit),
]);
assert.equal(parallel.filter((result) => result.status === "fulfilled").length, 1);
assert.match(
  parallel.find((result) => result.status === "rejected").reason.message,
  /SUBMIT_KEY_USED/,
);
await workerContext.confirmSubmit({ idempotency_key: "one-key", outcome: "succeeded" });
// A final submit without effect=submit and a key is refused before anything is recorded.
for (const args of [{}, { effect: "submit" }, { idempotency_key: "no-effect" }]) {
  await assert.rejects(
    workerContext.guardFinal(args, effect, tabForSubmit),
    /SUBMIT_EFFECT_REQUIRED/,
  );
}
assert.equal(disk.raSubmits["no-effect"], undefined);
assert.equal(await workerContext.guardFinal({}, { kind: "safe" }, tabForSubmit), null);
const sameTarget = await Promise.allSettled([
  workerContext.guardFinal(submitArgs("target-a"), effect, tabForSubmit),
  workerContext.guardFinal(submitArgs("target-b"), effect, tabForSubmit),
]);
assert.equal(sameTarget.filter((result) => result.status === "fulfilled").length, 1);
assert.match(
  sameTarget.find((result) => result.status === "rejected").reason.message,
  /SUBMIT_ALREADY_RECORDED/,
);
const unrelated = await Promise.all([
  workerContext.guardFinal(
    submitArgs("independent-a"),
    { ...effect, target: "form-a" },
    tabForSubmit,
  ),
  workerContext.guardFinal(
    submitArgs("independent-b"),
    { ...effect, target: "form-b" },
    tabForSubmit,
  ),
]);
assert.equal(unrelated.length, 2);
assert(
  disk.raSubmits["independent-a"] && disk.raSubmits["independent-b"],
  "independent reservations do not overwrite one another",
);
const old = Date.now() - 8 * 24 * 3600 * 1000;
await workerContext.saveLedger({
  settled: { at: old, status: "succeeded", target: "old-form", url: tabForSubmit.url },
  unresolved: {
    at: old,
    status: "unverified",
    target: "old-pending",
    origin: "https://example.com",
  },
});
assert.deepEqual(disk.raSubmits.settled, { at: old, status: "succeeded" });
assert.equal(disk.raSubmits.unresolved.target, "old-pending");
await assert.rejects(
  workerContext.guardFinal(submitArgs("settled"), effect, tabForSubmit),
  /SUBMIT_KEY_USED/,
);
await assert.rejects(
  workerContext.guardFinal(
    submitArgs("new-old-target"),
    { ...effect, target: "old-pending" },
    tabForSubmit,
  ),
  /SUBMIT_ALREADY_RECORDED/,
);

// A shared tab follows its site, ends on another one, and tells the AI to ask
// the user rather than fall back to remote debugging.
const grants = vm.runInContext("grants", workerContext);
const flush = () => new Promise((resolve) => setTimeout(resolve, 0));
const share = (tabId, url, permissions = ["read"]) => {
  grants.set(tabId, {
    tabId,
    title: "Inbox",
    url,
    origin: new URL(url).origin,
    mode: "tab",
    permissions,
  });
  fakeTabs.set(tabId, { id: tabId, url, title: "Inbox", status: "complete" });
};
// Chrome reports a tab's address only while the extension may access that page.
const moveTab = async (tabId, url, status = "loading") => {
  const tab = { id: tabId, url, title: url ? "Next" : undefined, status };
  fakeTabs.set(tabId, tab);
  for (const listener of tabUpdated.listeners) listener(tabId, { status }, tab);
  await flush();
};

share(1, "https://mail.example.com/inbox", ["read", "interact"]);
await moveTab(1, "https://mail.example.com/inbox");
assert.equal(grants.get(1).url, "https://mail.example.com/inbox", "a reload keeps the tab shared");
await moveTab(1, "https://mail.example.com/message/42");
assert.deepEqual(
  { ...grants.get(1) },
  {
    tabId: 1,
    title: "Next",
    url: "https://mail.example.com/message/42",
    origin: "https://mail.example.com",
    mode: "tab",
    permissions: ["read", "interact"],
  },
);
await moveTab(1, "https://mail.example.com/message/42", "complete");
assert.equal(badges.get(1), "AI+", "Chrome clears the badge on load, so it is shown again");

share(2, "https://mail.example.com/inbox");
fakeTabs.get(2).url = "https://mail.example.com/search?q=one";
assert.equal(
  (await workerContext.resolveSharedTab(2)).grant.url,
  "https://mail.example.com/search?q=one",
  "a client-side route change is followed without a tab event",
);
assert.equal(grants.get(2).mode, "tab");
assert.deepEqual(
  [...grants.get(2).permissions],
  ["read"],
  "following a page never adds permissions",
);

injected.delete(2);
assert.equal(
  (await workerContext.executeTool("browser_read_page", { tab_id: 2 }, {})).text,
  "page text",
  "the page script returns after a full page load",
);
assert(injected.has(2));

share(3, "https://mail.example.com/inbox", ["read", "interact"]);
await moveTab(3, "https://other.example.org/");
assert.equal(grants.has(3), false, "another site ends access");
assert.equal(badges.get(3), "", "the badge clears with it");
await moveTab(3, "https://mail.example.com/inbox");
assert.equal(grants.has(3), false, "coming back does not restore access");
await assert.rejects(
  workerContext.resolveSharedTab(3),
  /No matching shared tab[^]*choose Read or Click & fill[^]*Do not switch to remote debugging/,
);

share(4, "https://mail.example.com/inbox");
await moveTab(4, undefined, "complete");
assert.equal(
  grants.has(4),
  false,
  "Chrome hid the address, so the tab is on a site Remote Arc cannot reach",
);

share(5, "https://mail.example.com/inbox");
fakeTabs.set(5, { id: 5, title: undefined, url: undefined, status: "complete" });
await assert.rejects(
  workerContext.resolveSharedTab(5),
  /^Error: SITE_NOT_ALLOWED:[^]*Do not switch to remote debugging/,
);
assert.equal(grants.has(5), false);

disk.raSites = { "https://allowed.example.org": {} };
share(6, "https://mail.example.com/inbox");
await moveTab(6, "https://allowed.example.org/start");
assert.equal(grants.get(6).mode, "site", "an allowed site still takes over the tab");
assert.equal(grants.get(6).origin, "https://allowed.example.org");
assert.deepEqual([...grants.get(6).permissions], ["read", "interact"]);

// Share all tabs in this window: Chrome is asked once for the sites of the
// window's web pages, then each of those tabs is shared with read and
// Click & fill and keeps access as it moves around its site.
for (const [id, url] of [
  [20, "https://dash.cloudflare.com/acct/dns"],
  [21, "https://login.sendpulse.com/settings"],
  [22, "chrome://extensions/"],
  [23, "https://blocked.example.net/"],
  [25, "https://dash.cloudflare.com/acct/email"],
]) {
  fakeTabs.set(id, { id, url, title: "Tab " + id, status: "complete", windowId: 7 });
}
fakeTabs.set(26, {
  id: 26,
  url: "https://elsewhere.example.com/",
  title: "Other window",
  status: "complete",
  windowId: 8,
});
share(24, "https://login.sendpulse.com/domains");
fakeTabs.get(24).windowId = 7;
const targets = await workerContext.windowShareTargets(7);
assert.deepEqual(
  [...targets.sites].sort(),
  [
    "https://blocked.example.net/*",
    "https://dash.cloudflare.com/*",
    "https://login.sendpulse.com/*",
  ],
  "the popup asks Chrome once for every site in this window",
);
assert.equal(
  targets.tabs,
  5,
  "only web pages in this window that are not already fully shared are counted",
);
deniedPatterns.add("https://blocked.example.net/*");
const sharedAll = await workerContext.shareWindowTabs(7);
assert.equal(sharedAll.shared, 4);
assert.deepEqual(
  [...sharedAll.skipped],
  ["https://blocked.example.net"],
  "a site Chrome did not allow is left out and reported",
);
for (const id of [20, 21, 24, 25]) {
  assert.equal(grants.get(id).mode, "site");
  assert.deepEqual([...grants.get(id).permissions], ["read", "interact"]);
  assert.equal(badges.get(id), "AI+");
}
assert.equal(grants.has(22), false, "browser pages are never shared");
assert.equal(grants.has(23), false);
assert.equal(grants.has(26), false, "tabs in other windows are left alone");
assert.ok(
  disk.raSites["https://dash.cloudflare.com"] && disk.raSites["https://login.sendpulse.com"],
  "the sites appear under Allowed sites, where the user can remove them",
);
fakeTabs.get(20).url = "https://dash.cloudflare.com/acct/dns/records";
assert.equal(
  (await workerContext.resolveSharedTab(20)).grant.url,
  "https://dash.cloudflare.com/acct/dns/records",
);
assert.equal(
  (await workerContext.windowShareTargets(7)).tabs,
  1,
  "once shared, only the blocked tab is left",
);

// One-time secrets: the Relay prepares a key here, the user's browser encrypts
// to it, and a fill spends the value once, only on its own site.
{
  const subtle = globalThis.crypto.subtle;
  const b64 = (bytes) => Buffer.from(bytes).toString("base64url");
  const info = (h) => new TextEncoder().encode("remote-arc one-time secret v1 " + h);
  const seal = async (publicKey, h, value) => {
    const device = await subtle.importKey(
      "raw",
      Buffer.from(publicKey, "base64url"),
      { name: "ECDH", namedCurve: "P-256" },
      false,
      [],
    );
    const eph = await subtle.generateKey({ name: "ECDH", namedCurve: "P-256" }, true, [
      "deriveBits",
    ]);
    const bits = await subtle.deriveBits({ name: "ECDH", public: device }, eph.privateKey, 256);
    const ikm = await subtle.importKey("raw", bits, "HKDF", false, ["deriveKey"]);
    const key = await subtle.deriveKey(
      { name: "HKDF", hash: "SHA-256", salt: new Uint8Array(), info: info(h) },
      ikm,
      { name: "AES-GCM", length: 256 },
      false,
      ["encrypt"],
    );
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const ciphertext = await subtle.encrypt(
      { name: "AES-GCM", iv, additionalData: new TextEncoder().encode(h) },
      key,
      new TextEncoder().encode(value),
    );
    return {
      epk: b64(await subtle.exportKey("raw", eph.publicKey)),
      iv: b64(iv),
      ciphertext: b64(new Uint8Array(ciphertext)),
    };
  };
  const run = (tool, args) => workerContext.executeTool(tool, args, {});
  const handle = "sec_abcdefghijklmnopqrstuvwx";
  await assert.rejects(run("secret_prepare", { handle }), /needs a handle and the site/);
  const { public_key } = await run("secret_prepare", {
    handle,
    site: "https://dash.cloudflare.com/profile",
  });
  await assert.rejects(
    run("secret_prepare", { handle, site: "https://dash.cloudflare.com" }),
    /SECRET_EXISTS/,
  );
  assert.equal(JSON.stringify(sessionDisk).includes("sk-cf"), false);
  await run("secret_deliver", { handle, ...(await seal(public_key, handle, "sk-cf-123456")) });
  await assert.rejects(
    run("secret_deliver", { handle, ...(await seal(public_key, handle, "again")) }),
    /SECRET_NOT_FOUND/,
    "a request is delivered once",
  );

  share(30, "https://dash.cloudflare.com/acct/workers", ["read", "interact"]);
  share(31, "https://evil.example.net/login", ["read", "interact"]);
  injected.add(30);
  injected.add(31);
  await assert.rejects(
    run("browser_fill", { tab_id: 31, snapshot_id: "s", ref: "e1", secret: handle }),
    /SECRET_WRONG_SITE[^]*dash\.cloudflare\.com/,
  );
  await assert.rejects(
    run("browser_act", {
      tab_id: 30,
      action: "fill",
      snapshot_id: "s",
      ref: "e1",
      value: "x",
      secret: handle,
    }),
    /in place of value/,
  );
  await assert.rejects(
    run("browser_act", {
      tab_id: 30,
      action: "click",
      snapshot_id: "s",
      ref: "e1",
      secret: handle,
    }),
    /only with action=fill/,
  );

  // A fill the page refuses (a stale ref) keeps the value for a retry.
  pageAnswer = () => ({ error: "Snapshot is stale" });
  await assert.rejects(
    run("browser_fill", { tab_id: 30, snapshot_id: "s", ref: "e1", secret: handle }),
    /stale/,
  );
  pageAnswer = null;
  sentToPage.length = 0;
  const filled = await run("browser_fill", {
    tab_id: 30,
    snapshot_id: "s",
    ref: "e1",
    secret: handle,
  });
  const act = sentToPage.find((m) => m.tool === "ra_act").arguments;
  assert.equal(act.value, "sk-cf-123456", "the page receives the value");
  assert.equal(act.secret, undefined);
  assert.equal(
    JSON.stringify(filled).includes("sk-cf"),
    false,
    "the result returned to the AI holds no value",
  );
  await assert.rejects(
    run("browser_fill", { tab_id: 30, snapshot_id: "s", ref: "e1", secret: handle }),
    /SECRET_NOT_FOUND/,
    "a secret is filled once",
  );

  // Tampered ciphertext is refused, and an unused secret expires.
  const other = "sec_bbbbbbbbbbbbbbbbbbbbbbbb";
  const prepared = await run("secret_prepare", {
    handle: other,
    site: "https://dash.cloudflare.com",
  });
  const sealed = await seal(prepared.public_key, other, "value");
  // The first character becomes a different one, so this is never the real text.
  const tampered = (sealed.ciphertext[0] === "A" ? "B" : "A") + sealed.ciphertext.slice(1);
  assert.notEqual(tampered, sealed.ciphertext);
  await assert.rejects(
    run("secret_deliver", { handle: other, ...sealed, ciphertext: tampered }),
    /SECRET_UNREADABLE/,
  );
  await assert.rejects(
    run("secret_deliver", { handle: other, ...sealed }),
    /SECRET_NOT_FOUND/,
    "a failed delivery cannot be retried with the same key",
  );
  const third = "sec_cccccccccccccccccccccccc";
  const thirdKey = await run("secret_prepare", {
    handle: third,
    site: "https://dash.cloudflare.com",
  });
  await run("secret_deliver", {
    handle: third,
    ...(await seal(thirdKey.public_key, third, "value")),
  });
  sessionDisk.raSecrets[third].expires = Date.now() - 1;
  await assert.rejects(
    run("browser_fill", { tab_id: 30, snapshot_id: "s", ref: "e1", secret: third }),
    /SECRET_NOT_FOUND/,
  );
  assert.equal(sessionDisk.raSecrets[third], undefined, "expired secrets are removed");
}

// Pause, Stop all access, what the AI is doing and the sites it asked for.
// The user's controls hold the AI back until the user lets it go on.
{
  const chrome = workerContext.chrome;
  const run = (tool, args = {}) => workerContext.executeTool(tool, args, {});
  const [onMessage] = chrome.runtime.onMessage.listeners;
  const deliver = (message, sender) =>
    new Promise((resolve) => {
      if (!onMessage(message, sender, resolve)) resolve("ignored");
    });
  const popup = { id: "fixture", url: "chrome-extension://fixture/popup.html" };
  const page = (tabId) => ({ id: "fixture", tab: { id: tabId }, url: "https://mail.example.com/" });
  const indicator = () => sentToPage.filter((message) => message.tool === "ra_indicator");
  const created = [];
  chrome.tabs.create = async ({ url }) => {
    created.push(url);
    return { id: 900 + created.length, url };
  };
  chrome.tabs.update = async () => ({});

  share(40, "https://mail.example.com/inbox", ["read", "interact"]);
  share(41, "https://mail.example.com/sent", ["read", "interact"]);
  injected.add(40);
  injected.add(41);
  sentToPage.length = 0;
  await run("browser_read_page", { tab_id: 40 });
  await flush();
  assert.deepEqual(
    { ...indicator()[0].arguments, words: undefined },
    { state: "working", kind: "read", words: undefined },
    "the page shows that the AI is reading it",
  );
  assert.equal(indicator()[0].arguments.words.pause, "Pause");
  assert.equal((await workerContext.recentActivity())[40].kind, "read");
  assert.equal(
    (await workerContext.recentActivity(Date.now() + 60_000))[40],
    undefined,
    "a step fades from the popup after a few seconds",
  );

  // The bar on the page pauses its own tab; the AI is told to ask the user,
  // and may not carry on on that site in another tab.
  assert.equal((await deliver({ type: "ra-page-pause" }, page(40))).ok, true);
  await assert.rejects(run("browser_read_page", { tab_id: 40 }), /^Error: TAB_PAUSED: /);
  assert.equal((await run("browser_read_page", { tab_id: 41 })).text, "page text");
  disk.raSites["https://mail.example.com"] = {};
  await assert.rejects(
    run("browser_open_tab", { url: "https://mail.example.com/new" }),
    /^Error: TAB_PAUSED: /,
  );
  share(43, "https://news.example.org/today", ["read", "interact"]);
  await assert.rejects(
    run("browser_act", { tab_id: 43, action: "navigate", url: "https://mail.example.com/x" }),
    /^Error: TAB_PAUSED: /,
  );
  assert.equal(created.length, 0);
  const listed = (await run("browser_list_tabs")).tabs;
  assert.equal(listed.find((tab) => tab.tabId === 40).paused, true);
  assert.equal(listed.find((tab) => tab.tabId === 41).paused, false);
  assert.equal((await deliver({ type: "resume-tab", tabId: 40 }, popup)).ok, true);
  assert.equal((await run("browser_read_page", { tab_id: 40 })).text, "page text");

  // A page can only take access away, never ask for more, and Pause on a
  // page whose tab is not shared holds nothing.
  assert.equal(await deliver({ type: "stop-all" }, page(40)), "ignored");
  assert.equal(await deliver({ type: "resume-all" }, page(40)), "ignored");
  assert.equal(
    await deliver({ type: "ra-page-stop" }, { ...page(40), id: "another-extension" }),
    "ignored",
  );
  assert.equal(grants.has(40), true);
  assert.equal((await deliver({ type: "ra-page-pause" }, page(77))).ok, false);
  assert.deepEqual([...(await workerContext.holdState()).tabs], []);

  // A stop while a step is under way ends the call there: nothing more is
  // done on the page, and nothing read from it goes back.
  pageAnswer = async () => {
    await deliver({ type: "stop-all" }, popup);
    return { ok: true, action: "fill" };
  };
  sentToPage.length = 0;
  await assert.rejects(
    run("browser_act", { tab_id: 40, action: "fill", ref: "e1", value: "x", snapshot: true }),
    /^Error: AI_STOPPED: /,
  );
  pageAnswer = null;
  assert.equal(
    sentToPage.some((message) => message.tool === "browser_read_page"),
    false,
    "the page is not read after the stop",
  );
  assert.equal(
    indicator().at(-1).arguments.state,
    "ended",
    "the bar on the page is not shown again",
  );
  await deliver({ type: "resume-all" }, popup);

  // A tab that finishes loading after Stop all access is not shared.
  const createTab = chrome.tabs.create;
  chrome.tabs.create = async ({ url }) => {
    const tab = { id: 950, url, title: "Mail", status: "loading", windowId: 9 };
    fakeTabs.set(950, tab);
    return tab;
  };
  const opening = run("browser_open_tab", { url: "https://mail.example.com/new" });
  while (!fakeTabs.has(950)) await flush();
  await deliver({ type: "stop-all" }, popup);
  fakeTabs.get(950).status = "complete";
  await assert.rejects(opening, /^Error: AI_STOPPED: /);
  assert.equal(grants.has(950), false);
  chrome.tabs.create = createTab;
  await deliver({ type: "resume-all" }, popup);

  // Stop on the page stops the AI in the whole browser, as Stop all access
  // does, so it cannot carry on in another tab or open the site again.
  share(40, "https://mail.example.com/inbox", ["read", "interact"]);
  share(41, "https://mail.example.com/sent", ["read", "interact"]);
  sentToPage.length = 0;
  await deliver({ type: "ra-page-stop" }, page(40));
  assert.equal(grants.size, 0, "Stop on the page ends access on every tab");
  assert.equal(indicator().at(-1).arguments.state, "ended");
  await assert.rejects(
    run("browser_open_tab", { url: "https://mail.example.com/new" }),
    /^Error: AI_STOPPED: /,
  );
  await deliver({ type: "resume-all" }, popup);

  // Stop all access ends every tab and holds the AI until Resume, so it
  // cannot open a new tab on an allowed site in place of the shared ones.
  share(40, "https://mail.example.com/inbox", ["read", "interact"]);
  disk.raSites["https://allowed.example.org"] = {};
  assert.equal((await deliver({ type: "stop-all" }, popup)).ok, true);
  assert.equal(grants.size, 0);
  await assert.rejects(run("browser_list_tabs"), /^Error: AI_STOPPED: /);
  await assert.rejects(
    run("browser_open_tab", { url: "https://allowed.example.org/" }),
    /^Error: AI_STOPPED: /,
  );
  assert.equal(created.length, 0);
  const stoppedState = await workerContext.currentState();
  assert.equal(stoppedState.hold.all, true);

  // The stop holds after Chrome restarts or the extension updates: a worker
  // that starts again with empty session storage still sees it.
  const restarted = vm.createContext({
    console,
    chrome: {
      storage: {
        local: { get: async () => structuredClone(disk), set: async () => undefined },
        session: { get: async () => ({}), set: async () => undefined },
      },
      tabs: { sendMessage: async () => undefined },
    },
  });
  for (const file of ["strings.js", "ai-activity.js"]) loadModule(file, restarted);
  assert.equal((await restarted.holdState()).all, true);
  await assert.rejects(restarted.assertNotHeld(), /^Error: AI_STOPPED: /);

  const kept = await run("secret_prepare", {
    handle: "sec_stopstopstopstopstopstop",
    site: "https://mail.example.com",
  });
  assert.equal(
    kept.handle,
    "sec_stopstopstopstopstopstop",
    "a secret the user sends still arrives",
  );
  await deliver({ type: "resume-all" }, popup);
  assert.equal(disk.raStopped, false);
  assert.deepEqual([...(await run("browser_list_tabs")).tabs], []);

  // Off, Read and Click & fill in the popup set the tab in front.
  const query = chrome.tabs.query;
  chrome.tabs.query = async (filter) =>
    filter.active ? [fakeTabs.get(42)] : query.call(chrome.tabs, filter);
  fakeTabs.set(42, { id: 42, url: "https://mail.example.com/drafts", title: "Drafts" });
  await deliver({ type: "set-tab-access", level: "read" }, popup);
  assert.deepEqual([...grants.get(42).permissions], ["read"]);
  await deliver({ type: "set-tab-access", level: "act" }, popup);
  assert.deepEqual([...grants.get(42).permissions].sort(), ["interact", "read"]);
  await deliver({ type: "set-tab-access", level: "read" }, popup);
  assert.deepEqual([...grants.get(42).permissions], ["read"]);
  await deliver({ type: "pause-tab", tabId: 42 }, popup);
  await deliver({ type: "set-tab-access", level: "off" }, popup);
  assert.equal(grants.has(42), false);
  assert.deepEqual(
    [...(await workerContext.holdState()).tabs],
    [],
    "a tab that is no longer shared forgets its pause",
  );
  // The AI is told the user ended it, and not to open it again on its own.
  await assert.rejects(run("browser_read_page", { tab_id: 42 }), /^Error: TAB_STOPPED: /);
  await assert.rejects(run("browser_read_page"), /^Error: TAB_STOPPED: /);
  await deliver({ type: "set-tab-access", level: "read" }, popup);
  injected.add(42);
  assert.equal((await run("browser_read_page", { tab_id: 42 })).text, "page text");
  share(41, "https://mail.example.com/sent", ["read"]);
  await deliver({ type: "revoke-tab-id", tabId: 41 }, popup);
  await assert.rejects(run("browser_read_page", { tab_id: 41 }), /^Error: TAB_STOPPED: /);
  for (const listener of chrome.tabs.onRemoved.listeners) listener(41);
  await flush();
  await assert.rejects(
    run("browser_read_page", { tab_id: 41 }),
    /^Error: No matching shared tab\./,
    "a closed tab is forgotten",
  );
  await deliver({ type: "set-tab-access", level: "off" }, popup);
  chrome.tabs.query = query;

  // A site the AI asks for waits in the popup until the user answers.
  await assert.rejects(
    run("browser_open_tab", { url: "https://shop.example.net/cart" }),
    /SITE_NOT_ALLOWED/,
  );
  await assert.rejects(
    run("browser_open_tab", { url: "https://shop.example.net/orders" }),
    /SITE_NOT_ALLOWED/,
  );
  assert.deepEqual(created, [
    "chrome-extension://fixture/approve.html?origin=https%3A%2F%2Fshop.example.net",
  ]);
  assert.deepEqual(
    [...(await workerContext.currentState()).requests.map((item) => item.origin)],
    ["https://shop.example.net"],
  );
  // The request remembers which AI connection asked and what it was doing,
  // for the Allow page; Relay's label is checked, never trusted as it comes.
  const caller = { name: "  Work laptop Claude ", code: "7F3K" };
  await assert.rejects(
    workerContext.executeTool("browser_open_tab", { url: "https://shop.example.net/" }, { caller }),
    /SITE_NOT_ALLOWED/,
  );
  let asked = await workerContext.requestFor("https://shop.example.net");
  assert.equal(asked.purpose, "open");
  assert.deepEqual({ ...asked.caller }, { name: "Work laptop Claude", code: "7F3K" });
  await assert.rejects(
    workerContext.executeTool(
      "browser_open_tab",
      { url: "https://shop.example.net/" },
      { caller: { name: "<b>x</b>", code: "0OIL" } },
    ),
    /SITE_NOT_ALLOWED/,
  );
  asked = await workerContext.requestFor("https://shop.example.net");
  assert.equal(asked.caller, null, "a code outside the Dashboard's alphabet is dropped");
  assert.equal(await workerContext.requestFor("https://elsewhere.example.net"), null);
  for (const [value, expected] of [
    [null, null],
    [{ code: "7F3K" }, { name: null, code: "7F3K" }],
    [
      { code: "7F3K", name: 42 },
      { name: null, code: "7F3K" },
    ],
    [
      { code: "7F3K", name: "n".repeat(90) },
      { name: "n".repeat(80), code: "7F3K" },
    ],
    [{ code: "7f3k", name: "x" }, null],
    [{ code: "7F3KX", name: "x" }, null],
  ])
    assert.deepEqual(
      JSON.parse(JSON.stringify(workerContext.cleanCaller(value))),
      expected,
      JSON.stringify(value),
    );
  assert.match(
    (await deliver({ type: "review-request", origin: "javascript:alert(1)" }, popup)).error,
    /not valid/,
  );
  for (const listener of chrome.permissions.onAdded.listeners)
    await listener({ origins: ["https://shop.example.net/*"] });
  assert.deepEqual([...(await workerContext.openRequests())], [], "allowing the site answers it");
  await assert.rejects(run("browser_open_tab", { url: "https://other.example.net/" }));
  await deliver({ type: "dismiss-request", origin: "https://other.example.net" }, popup);
  assert.deepEqual([...(await workerContext.openRequests())], [], "Not now answers it too");
  await assert.rejects(run("browser_open_tab", { url: "https://tickets.example.net/" }));
  await deliver({ type: "site-allowed", origin: "https://tickets.example.net" }, popup);
  assert.deepEqual([...(await workerContext.openRequests())], [], "and so does Allow");
}

// A site allowed for a limited time: the approval page's choice is kept, the
// site ends on time like one the user removed, and Add 1 hour moves the end.
{
  const chrome = workerContext.chrome;
  const run = (tool, args = {}) => workerContext.executeTool(tool, args, {});
  const [onMessage] = chrome.runtime.onMessage.listeners;
  const deliver = (message, sender) =>
    new Promise((resolve) => {
      if (!onMessage(message, sender, resolve)) resolve("ignored");
    });
  const approvePage = { id: "fixture", url: "chrome-extension://fixture/approve.html" };
  const fire = async (name) => {
    for (const listener of chrome.alarms.onAlarm.listeners) await listener({ name });
  };
  const HOUR = 3600000;

  const midnight = new Date(2026, 11, 19, 23, 30).getTime();
  assert.equal(workerContext.untilFor("today", midnight), new Date(2026, 11, 20).getTime());
  assert.equal(workerContext.untilFor("hour", 1000), 1000 + HOUR);
  assert.equal(workerContext.untilFor("always"), null);
  assert.equal(workerContext.untilFor(undefined), null);

  // Chrome reports the grant itself, with no time, before or after the page's
  // message; either way the site keeps the time the user chose.
  for (const listener of chrome.permissions.onAdded.listeners)
    await listener({ origins: ["https://crm.example.org/*"] });
  const before = Date.now();
  await deliver(
    { type: "site-allowed", origin: "https://crm.example.org", duration: "hour" },
    approvePage,
  );
  for (const listener of chrome.permissions.onAdded.listeners)
    await listener({ origins: ["https://crm.example.org/*"] });
  const until = disk.raSites["https://crm.example.org"].until;
  assert(until >= before + HOUR && until <= Date.now() + HOUR, "allowed for one hour");
  assert.equal(alarms.get("ra-site-end:https://crm.example.org"), until);
  assert.equal(disk.raSiteDuration, "hour", "the approval page starts on this choice next time");
  let state = await workerContext.currentState();
  assert.equal(state.siteUntil["https://crm.example.org"], until);

  // The popup's switch allows a site with no end and leaves the choice alone.
  await deliver({ type: "site-allowed", origin: "https://notes.example.org" }, approvePage);
  assert.equal(disk.raSites["https://notes.example.org"].until, undefined);
  assert.equal(disk.raSiteDuration, "hour");
  assert.equal(alarms.has("ra-site-end:https://notes.example.org"), false);

  // Add 1 hour counts from the current end; a site with no end has none.
  const extended = await deliver(
    { type: "extend-site", origin: "https://crm.example.org" },
    approvePage,
  );
  assert.equal(extended.until, until + HOUR);
  assert.equal(alarms.get("ra-site-end:https://crm.example.org"), until + HOUR);
  assert.equal(
    (await deliver({ type: "extend-site", origin: "https://notes.example.org" }, approvePage))
      .until,
    null,
  );

  // An alarm that comes early ends nothing.
  await fire("ra-site-end:https://crm.example.org");
  assert(disk.raSites["https://crm.example.org"], "the site stays until its time");

  // Once the time is up the AI may not use the site, even before the alarm,
  // and is not told about it.
  share(60, "https://crm.example.org/deals", ["read"]);
  grants.get(60).mode = "site";
  injected.add(60);
  disk.raSites["https://crm.example.org"].until = Date.now() - 1;
  assert.equal(await workerContext.siteAllowed("https://crm.example.org"), false);
  assert.equal(
    (await run("browser_list_tabs")).allowed_sites.includes("https://crm.example.org"),
    false,
  );
  await assert.rejects(
    run("browser_open_tab", { url: "https://crm.example.org/new" }),
    /SITE_NOT_ALLOWED/,
  );
  // The alarm removes it like the user would: Chrome's permission is given
  // back and the tabs the AI opened there are no longer shared.
  removedPatterns.length = 0;
  await fire("ra-site-end:https://crm.example.org");
  assert.equal(disk.raSites["https://crm.example.org"], undefined);
  assert.deepEqual(removedPatterns, ["https://crm.example.org/*"]);
  assert.equal(grants.has(60), false);
  assert.equal(alarms.has("ra-site-end:https://crm.example.org"), false);
  await fire("unrelated-alarm");

  // Chrome may drop alarms when it restarts: a start removes sites whose time
  // ran out meanwhile and sets the others' alarms again.
  disk.raSites["https://old.example.org"] = { grantedAt: "x", until: Date.now() - 5 };
  disk.raSites["https://soon.example.org"] = { grantedAt: "x", until: Date.now() + HOUR };
  alarms.clear();
  const ended = [];
  await workerContext.watchSiteTimes(async (origin) => ended.push(origin));
  assert.deepEqual(ended, ["https://old.example.org/"]);
  assert.equal(
    alarms.get("ra-site-end:https://soon.example.org"),
    disk.raSites["https://soon.example.org"].until,
  );
  assert.equal(alarms.has("ra-site-end:https://notes.example.org"), false);
  state = await workerContext.currentState();
  assert.equal(state.siteUntil["https://notes.example.org"], null);
}

// A step only the user can do (ask_help): the page and the popup show it
// until the user presses Done, the owner answers in the app, the AI acts on
// the tab again, or the tab is no longer shared.
{
  const chrome = workerContext.chrome;
  const run = (tool, args = {}) => workerContext.executeTool(tool, args, {});
  const [onMessage] = chrome.runtime.onMessage.listeners;
  const deliver = (message, sender) =>
    new Promise((resolve) => {
      if (!onMessage(message, sender, resolve)) resolve("ignored");
    });
  const popup = { id: "fixture", url: "chrome-extension://fixture/popup.html" };
  const page = (tabId) => ({ id: "fixture", tab: { id: tabId }, url: "https://mail.example.com/" });
  const bar = () => sentToPage.filter((message) => message.tool === "ra_indicator").at(-1);
  const ask = (tabId, extra = {}) =>
    run("browser_act", {
      tab_id: tabId,
      action: "ask_help",
      help: "Sign in  to Northwind",
      ...extra,
    });
  const pending = async () => Object.keys(await workerContext.pendingHelp()).map(Number);

  // Read access is enough: the AI only shows the step.
  share(60, "https://mail.example.com/login", ["read"]);
  injected.delete(60);
  sentToPage.length = 0;
  assert.deepEqual(
    { ...(await ask(60)) },
    {
      ok: true,
      action: "ask_help",
      origin: "https://mail.example.com",
      tab_id: 60,
      help: "waiting",
    },
  );
  assert.equal(injected.has(60), true, "the bar is put on the page");
  assert.equal(bar().arguments.state, "needs");
  assert.equal(bar().arguments.words.needs, "Your AI needs you: Sign in to Northwind");
  assert.equal(bar().arguments.words.done, "Done, continue");
  assert.equal((await workerContext.currentState()).help[60].help, "Sign in to Northwind");
  await assert.rejects(ask(60, { help: "  " }), /help must say what the user should do/);

  // Reading the page to see whether it is done leaves the step there, and
  // asking again does not end it.
  await run("browser_read_page", { tab_id: 60 });
  assert.equal((await ask(60)).help, "waiting");
  assert.deepEqual(await pending(), [60]);

  // Done counts only from the bar of that tab, or from the popup.
  assert.equal((await deliver({ type: "ra-page-help-done" }, page(61))).ok, false);
  assert.equal(
    await deliver({ type: "ra-page-help-done" }, { ...page(60), id: "another-extension" }),
    "ignored",
  );
  assert.deepEqual(await pending(), [60]);
  assert.equal((await deliver({ type: "ra-page-help-done" }, page(60))).ok, true);
  assert.equal(bar().arguments.state, "helped");
  assert.deepEqual(await pending(), [], "the popup stops showing it");
  assert.equal((await ask(60)).help, "done", "the AI hears it the next time it checks");
  assert.equal((await ask(60)).help, "waiting", "a later ask is a new step");
  assert.equal((await deliver({ type: "help-done", tabId: 60 }, popup)).ok, true);
  assert.equal((await ask(60)).help, "done");

  // The owner answered on their phone or in the Dashboard.
  await ask(60);
  assert.equal((await ask(60, { answered: true })).help, "cleared");
  assert.deepEqual(await pending(), []);
  assert.equal(bar().arguments.state, "helped");

  // The AI acts on the tab again: the step is over.
  share(61, "https://mail.example.com/inbox", ["read", "interact"]);
  injected.add(61);
  await ask(61);
  await run("browser_act", { tab_id: 61, action: "fill", ref: "e1", value: "x" });
  assert.deepEqual(await pending(), []);

  // A page load takes the bar away; the step is shown again on the new page.
  await ask(61);
  injected.delete(61);
  sentToPage.length = 0;
  for (const listener of tabUpdated.listeners)
    listener(61, { status: "complete" }, fakeTabs.get(61));
  await flush();
  await flush();
  assert.equal(injected.has(61), true);
  assert.equal(bar().arguments.state, "needs");

  // A paused tab holds the ask too, and a tab no longer shared forgets it.
  await deliver({ type: "pause-tab", tabId: 61 }, popup);
  await assert.rejects(ask(61), /^Error: TAB_PAUSED: /);
  await deliver({ type: "resume-tab", tabId: 61 }, popup);
  await deliver({ type: "revoke-tab-id", tabId: 61 }, popup);
  assert.deepEqual(await pending(), []);
  await deliver({ type: "revoke-tab-id", tabId: 60 }, popup);
}

// An upload: one file from the user's computer into a file field
// (shared_tab_act upload). Only with Click & fill, only from a RemoteArc file
// link on the paired server and never more than the Relay said; the page gets
// the file, never the link. The user can turn uploads off, or approve each
// one on the page's bar, in the popup or in the app.
{
  const chrome = workerContext.chrome;
  const run = (tool, args = {}) => workerContext.executeTool(tool, args, {});
  const [onMessage] = chrome.runtime.onMessage.listeners;
  const deliver = (message, sender) =>
    new Promise((resolve) => {
      if (!onMessage(message, sender, resolve)) resolve("ignored");
    });
  const popup = { id: "fixture", url: "chrome-extension://fixture/popup.html" };
  const page = (tabId) => ({ id: "fixture", tab: { id: tabId }, url: "https://jobs.example.com/" });
  const bar = () => sentToPage.filter((message) => message.tool === "ra_indicator").at(-1);
  const toPage = () => sentToPage.filter((message) => message.tool === "ra_act").at(-1).arguments;
  const pending = async () => Object.keys(await workerContext.pendingHelp()).map(Number);
  const RELAY = "https://relay.example";
  const savedRelay = disk.relayUrl;
  disk.relayUrl = RELAY;
  const bytes = new TextEncoder().encode("%PDF-1.7 resume");
  let served = bytes;
  const fetched = [];
  workerContext.fetch = async (url, init) => {
    fetched.push({ url, init });
    return new Response(served, { status: 200 });
  };
  const link = RELAY + "/file-resource/tok_ABC-123";
  const file = { url: link, name: "Resume 2026.pdf", size: bytes.length, type: "application/pdf" };
  const upload = (tabId, extra = {}) =>
    run("browser_act", {
      tab_id: tabId,
      action: "upload",
      snapshot_id: "s1",
      ref: "e4",
      file,
      ...extra,
    });
  // As page-files.js answers: without data it only checks the field.
  let fieldError = "";
  pageAnswer = ({ arguments: args }) => {
    if (args.action !== "upload") return { ok: true, action: args.action };
    if (fieldError) return { error: fieldError };
    const { name, type, data } = args.file;
    if (data === undefined) return { ok: true, action: "upload", name, type };
    return {
      ok: true,
      action: "upload",
      name: "Resume",
      uploaded: { name, size: atob(data).length },
    };
  };

  // Read access is not enough.
  share(65, "https://jobs.example.com/apply", ["read"]);
  injected.add(65);
  await assert.rejects(upload(65), /Click & fill is not enabled/);
  assert.equal(fetched.length, 0);

  // The page gets the file's bytes, never the link; the timeline keeps its name.
  share(66, "https://jobs.example.com/apply", ["read", "interact"]);
  injected.add(66);
  sentToPage.length = 0;
  const done = await upload(66);
  assert.equal(done.ok, true);
  assert.deepEqual({ ...done.uploaded }, { name: "Resume 2026.pdf", size: bytes.length });
  assert.deepEqual(
    fetched.map((item) => ({ url: item.url, ...item.init })),
    [{ url: link, credentials: "omit", cache: "no-store", redirect: "error" }],
  );
  assert.deepEqual(
    { ...toPage().file },
    { name: "Resume 2026.pdf", type: "application/pdf", data: btoa("%PDF-1.7 resume") },
  );
  assert.ok(!JSON.stringify(sentToPage).includes("file-resource"), "the page never sees the link");
  const working = sentToPage.find((message) => message.tool === "ra_indicator");
  assert.deepEqual(
    { kind: working.arguments.kind, tag: working.arguments.words.tag },
    { kind: "upload", tag: "Your AI added this file" },
  );
  const steps = await workerContext.timelineOf(66);
  assert.deepEqual(
    { kind: steps.at(-1).kind, name: steps.at(-1).name, file: steps.at(-1).file },
    { kind: "upload", name: "Resume", file: "Resume 2026.pdf" },
  );
  assert.ok(!JSON.stringify(steps).includes("file-resource"));

  // Only a RemoteArc file link on the paired server, and never more than it said.
  fetched.length = 0;
  for (const url of [
    "https://evil.example/file-resource/tok",
    RELAY + "/download/tok",
    RELAY + "/file-resource/tok?next=1",
    "http://relay.example/file-resource/tok",
    "https://user:pw@relay.example/file-resource/tok",
  ])
    await assert.rejects(
      upload(66, { file: { ...file, url } }),
      /^Error: UPLOAD_FAILED: the file link is not from RemoteArc/,
    );
  await assert.rejects(
    upload(66, { file: { ...file, size: 25 * 1024 * 1024 + 1 } }),
    /^Error: UPLOAD_SIZE_LIMIT: /,
  );
  assert.equal(fetched.length, 0, "nothing is fetched for a link it refuses");
  served = new Uint8Array(bytes.length + 1);
  await assert.rejects(upload(66), /UPLOAD_FAILED: the file changed while it was read/);
  served = bytes.slice(0, 3);
  await assert.rejects(upload(66), /UPLOAD_FAILED: the file changed while it was read/);
  served = bytes;
  const fetchFile = workerContext.fetch;
  workerContext.fetch = async () => new Response("gone", { status: 404 });
  await assert.rejects(
    upload(66),
    /UPLOAD_FAILED: the file could not be read from the computer \(404\)/,
  );
  workerContext.fetch = fetchFile;

  // Turned off: nothing is read. Only the popup changes it, not a page.
  assert.deepEqual(
    { ...(await deliver({ type: "upload-settings", on: false }, popup)).uploads },
    { on: false, ask: false },
  );
  fetched.length = 0;
  await assert.rejects(upload(66), /^Error: UPLOADS_OFF: /);
  assert.equal(fetched.length, 0);
  assert.equal((await workerContext.currentState()).uploads.on, false);
  await deliver({ type: "upload-settings", on: true }, popup);
  assert.equal(await deliver({ type: "upload-settings", on: false }, page(66)), "ignored");
  assert.equal((await workerContext.currentState()).uploads.on, true);

  // Asking first: the bar and the popup show the file; nothing is read until allowed.
  await deliver({ type: "upload-settings", ask: true }, popup);
  sentToPage.length = 0;
  fetched.length = 0;
  assert.deepEqual(
    { ...(await upload(66)) },
    { ok: true, action: "upload", origin: "https://jobs.example.com", tab_id: 66, upload: "ask" },
  );
  assert.equal(fetched.length, 0);
  assert.equal(bar().arguments.state, "needs");
  assert.deepEqual(
    {
      needs: bar().arguments.words.needs,
      done: bar().arguments.words.done,
      deny: bar().arguments.words.deny,
    },
    { needs: "Your AI wants to upload “Resume 2026.pdf” here", done: "Allow", deny: "Don't allow" },
  );
  assert.equal((await workerContext.currentState()).help[66].upload, "Resume 2026.pdf");
  assert.equal((await upload(66)).upload, "ask", "checking again still asks");
  assert.equal(
    (await workerContext.timelineOf(66)).filter((step) => step.kind === "uploadAsk").length,
    1,
    "the timeline notes the ask once",
  );

  // Allow on the bar of that tab: the next check uploads it, once.
  assert.equal((await deliver({ type: "ra-page-help-done" }, page(67))).ok, false);
  assert.equal((await deliver({ type: "ra-page-help-done" }, page(66))).ok, true);
  assert.deepEqual(await pending(), [], "the popup stops showing it");
  assert.equal((await upload(66)).ok, true);
  assert.equal(fetched.length, 1);
  assert.equal((await upload(66)).upload, "ask", "an allow counts once");
  // Allowed for another file does not count for this one.
  await deliver({ type: "ra-page-help-done" }, page(66));
  assert.equal((await upload(66, { file: { ...file, name: "Other.pdf" } })).upload, "ask");

  // Don't allow on the bar.
  assert.equal((await deliver({ type: "ra-page-help-deny" }, page(66))).ok, true);
  assert.equal(bar().arguments.state, "ended");
  assert.deepEqual(await pending(), []);
  assert.equal((await upload(66, { file: { ...file, name: "Other.pdf" } })).upload, "declined");

  // Allowed or declined in the app: only the Relay says so.
  fetched.length = 0;
  assert.equal((await upload(66)).upload, "ask");
  assert.equal((await upload(66, { approved: true })).ok, true);
  assert.equal(fetched.length, 1);
  assert.deepEqual(await pending(), [], "the upload ends the ask");
  await upload(66);
  assert.equal((await upload(66, { answered: true })).upload, "cleared");
  assert.deepEqual(await pending(), []);

  // In the popup.
  await upload(66);
  assert.equal((await deliver({ type: "help-deny", tabId: 66 }, popup)).ok, true);
  assert.equal((await upload(66)).upload, "declined");
  await upload(66);
  assert.equal((await deliver({ type: "help-done", tabId: 66 }, popup)).ok, true);
  assert.equal((await upload(66)).ok, true);

  // A field that is gone fails before the owner is asked or the file is read.
  fetched.length = 0;
  sentToPage.length = 0;
  fieldError = "Element ref is stale. Call browser_read_page again.";
  const cover = { ...file, name: "Cover.pdf", key: "k-cover" };
  await assert.rejects(upload(66, { file: cover }), /Element ref is stale/);
  assert.equal(fetched.length, 0);
  assert.equal((await workerContext.currentState()).help[66], undefined, "nobody is asked");
  assert.ok(!sentToPage.some((message) => message.tool === "ra_indicator"));
  fieldError = "";
  assert.deepEqual(
    { ...toPage().file },
    { name: "Cover.pdf", type: "application/pdf" },
    "the field is checked with the file's name and type alone",
  );

  // The owner's answer waits through the AI's other steps, for that file only.
  const a = { ...file, key: "k-a" };
  assert.equal((await upload(66, { file: a })).upload, "ask");
  await deliver({ type: "ra-page-help-done" }, page(66));
  await run("browser_act", { tab_id: 66, action: "scroll", snapshot_id: "s1", ref: "e2" });
  assert.equal(
    (await upload(66, { file: { ...file, key: "k-b" } })).upload,
    "ask",
    "Allow is for one file from one AI, not every file of that name",
  );
  await deliver({ type: "ra-page-help-done" }, page(66));
  await run("browser_act", { tab_id: 66, action: "scroll", snapshot_id: "s1", ref: "e2" });
  fetched.length = 0;
  assert.equal((await upload(66, { file: { ...file, key: "k-b" } })).ok, true);
  assert.equal(fetched.length, 1);
  assert.equal((await workerContext.currentState()).help[66], undefined, "the upload ends it");
  assert.equal((await upload(66, { file: a })).upload, "ask", "and it counts once");
  await deliver({ type: "ra-page-help-deny" }, page(66));
  await run("browser_act", { tab_id: 66, action: "scroll", snapshot_id: "s1", ref: "e2" });
  assert.equal((await upload(66, { file: a })).upload, "declined", "a refusal waits too");

  // Don't allow is only for uploads; an allowed upload is not a done step.
  await run("browser_act", { tab_id: 66, action: "ask_help", help: "Sign in" });
  assert.equal((await deliver({ type: "ra-page-help-deny" }, page(66))).ok, false);
  await upload(66);
  await deliver({ type: "ra-page-help-done" }, page(66));
  assert.equal(
    (await run("browser_act", { tab_id: 66, action: "ask_help", help: "Sign in" })).help,
    "waiting",
  );

  await deliver({ type: "upload-settings", ask: false }, popup);
  await deliver({ type: "revoke-tab-id", tabId: 65 }, popup);
  await deliver({ type: "revoke-tab-id", tabId: 66 }, popup);
  pageAnswer = null;
  disk.relayUrl = savedRelay;
}

// The timeline of what the AI did on a tab, and the ball on the page: what
// is kept (never a secret or a code), when the ball shows, and what its
// clicks ask for.
{
  const chrome = workerContext.chrome;
  const run = (tool, args = {}, policy = {}) => workerContext.executeTool(tool, args, policy);
  const [onMessage] = chrome.runtime.onMessage.listeners;
  const deliver = (message, sender) =>
    new Promise((resolve) => {
      if (!onMessage(message, sender, resolve)) resolve("ignored");
    });
  const popup = { id: "fixture", url: "chrome-extension://fixture/popup.html" };
  const ballOf = (tabId) => ({
    id: "fixture",
    tab: { id: tabId, windowId: 3, url: fakeTabs.get(tabId)?.url },
    url: fakeTabs.get(tabId)?.url,
  });
  const steps = async (tabId) =>
    [...(await workerContext.timelineOf(tabId))].map(({ at, ...step }) => ({ ...step }));
  const balls = (tabId) =>
    sentToPage.filter((message) => message.tool === "ra_ball" && message.tabId === tabId);
  const load = async (tabId) => {
    for (const listener of tabUpdated.listeners)
      listener(tabId, { status: "complete" }, fakeTabs.get(tabId));
    for (let i = 0; i < 6; i += 1) await flush();
  };
  const sendMessage = chrome.tabs.sendMessage;
  chrome.tabs.sendMessage = async (tabId, message) => {
    if (message.tool === "ra_ball") sentToPage.push({ ...message, tabId });
    return sendMessage(tabId, message);
  };

  share(70, "https://shop.example.com/cart", ["read", "interact"]);
  injected.add(70);
  pageAnswer = ({ arguments: args }) => ({
    ok: true,
    action: args.action,
    name: args.ref === "e2" ? "Place order" : "Supplier",
  });
  await run("browser_act", {
    tab_id: 70,
    action: "fill",
    ref: "e1",
    value: "  Northwind\n office ",
  });
  // Where the AI may fill sign-in codes, no value it types is kept.
  await run(
    "browser_act",
    { tab_id: 70, action: "fill", ref: "e1", value: "492817" },
    { browserAuth: { otp: true, origins: ["https://shop.example.com"] } },
  );
  await run("browser_read_page", { tab_id: 70 });
  await run("browser_read_page", { tab_id: 70 });
  await run("browser_act", { tab_id: 70, action: "scroll" });
  await run("browser_act", { tab_id: 70, action: "click", ref: "e2" });
  pageAnswer = null;
  assert.deepEqual(await steps(70), [
    { kind: "fill", name: "Supplier", value: "Northwind office" },
    { kind: "fill", name: "Supplier", hidden: true },
    { kind: "read", title: "Inbox" },
    { kind: "click", name: "Place order" },
  ]);
  assert.doesNotMatch(JSON.stringify(sessionDisk.raTimeline), /492817/);
  assert.deepEqual(
    { ...balls(70).at(-1).arguments.step },
    { text: "Clicked “Place order”", count: 4 },
  );
  // The ball puts the number in itself, so the words keep the place for it.
  assert.equal(balls(70).at(-1).arguments.words.step, "Step {n}");

  // What the AI asked the user to do, and that they did it.
  await run("browser_act", { tab_id: 70, action: "ask_help", help: "Sign in" });
  await run("browser_act", { tab_id: 70, action: "ask_help", help: "Sign in" });
  await deliver({ type: "help-done", tabId: 70 }, popup);
  assert.deepEqual((await steps(70)).slice(-2), [
    { kind: "help", help: "Sign in" },
    { kind: "helped" },
  ]);

  // The ball comes with each page load of a shared tab, with what the AI did.
  sentToPage.length = 0;
  injected.delete(70);
  await load(70);
  assert.equal(injected.has(70), true);
  const shown = balls(70).at(-1).arguments;
  assert.equal(shown.show, true);
  assert.equal(shown.top, 0.35);
  assert.equal(shown.words.hide, "Hide on this site");
  assert.equal(shown.words.step, "Step {n}");
  assert.deepEqual({ ...shown.step }, { text: "You did the step", count: 6 });

  // Not on a page the tab moved to on a site that is not allowed.
  share(71, "https://notes.example.net/a", ["read"]);
  fakeTabs.set(71, {
    id: 71,
    url: "https://elsewhere.example.net/",
    title: "x",
    status: "complete",
  });
  sentToPage.length = 0;
  await load(71);
  assert.deepEqual(balls(71), []);

  // Clicking the ball opens the side panel in the click's own turn.
  const opened = [];
  chrome.sidePanel = { open: async (where) => opened.push({ ...where }) };
  const answer = new Promise((resolve) => onMessage({ type: "ra-ball-open" }, ballOf(70), resolve));
  assert.deepEqual(opened, [{ windowId: 3 }], "asked before anything is awaited");
  assert.equal((await answer).ok, true);
  assert.equal(
    await deliver({ type: "ra-ball-open" }, { ...ballOf(70), id: "another-extension" }),
    "ignored",
  );

  // Dragging keeps it within the window, on every page from then on.
  await deliver({ type: "ra-ball-move", top: 2 }, ballOf(70));
  assert.equal(disk.raBallTop, 0.85);
  assert.equal((await workerContext.currentState()).ball.top, 0.85);

  // × hides it on this site, on every tab of it, until shown again.
  sentToPage.length = 0;
  await deliver({ type: "ra-ball-hide" }, ballOf(70));
  assert.deepEqual([...disk.raBallHidden], ["https://shop.example.com"]);
  assert.equal(balls(70).at(-1).arguments.show, false);
  sentToPage.length = 0;
  await load(70);
  assert.deepEqual(balls(70), []);
  const again = await deliver({ type: "ball-settings", everywhere: true }, popup);
  assert.equal(again.hidden, 0);
  assert.equal(balls(70).at(-1).arguments.show, true);

  // Off in settings: gone from every page, and not put back on a load.
  sentToPage.length = 0;
  await deliver({ type: "ball-settings", enabled: false }, popup);
  assert.equal(balls(70).at(-1).arguments.show, false);
  sentToPage.length = 0;
  await load(70);
  assert.deepEqual(balls(70), []);
  await deliver({ type: "ball-settings", enabled: true }, popup);
  assert.equal(balls(70).at(-1).arguments.show, true);

  // Closing the tab clears its timeline.
  for (const listener of chrome.tabs.onRemoved.listeners) listener(70);
  for (let i = 0; i < 6; i += 1) await flush();
  assert.deepEqual(await steps(70), []);
  chrome.tabs.sendMessage = sendMessage;
  delete chrome.sidePanel;
  await deliver({ type: "revoke-tab-id", tabId: 71 }, popup);
}

// RemoteArc on a page's right-click menu. Ask Arc shares the tab, keeping the
// access it has, and opens Arc with the tab attached; Share shares it to read;
// an hour asks Chrome for the site during the click itself.
{
  const chrome = workerContext.chrome;
  const created = [];
  const createTab = chrome.tabs.create;
  chrome.tabs.create = async (options) => {
    created.push({ ...options });
    return { id: 950 + created.length, ...options };
  };
  const after = () => new Promise((resolve) => setTimeout(resolve, 20));
  const [clicked] = chrome.contextMenus.onClicked.listeners;
  const click = async (menuItemId, tab) => {
    clicked({ menuItemId }, tab);
    await after();
  };
  const tabAt = (id, url, title = "Your cart") => {
    const tab = { id, index: 4, windowId: 3, url, title, status: "complete" };
    fakeTabs.set(id, tab);
    return tab;
  };

  // Installed or updated: three items, on web pages only.
  for (const listener of chrome.runtime.onInstalled.listeners) listener();
  await after();
  assert.deepEqual(
    menuItems.map((item) => [item.id, item.title]),
    [
      ["ra-ask-arc", "Ask Arc about this page"],
      ["ra-share-tab", "Share this tab with your AI (read only)"],
      ["ra-site-hour", "Let your AI use this site for 1 hour"],
    ],
  );
  for (const item of menuItems)
    assert.deepEqual([...item.documentUrlPatterns], ["https://*/*", "http://*/*"]);

  // Not connected yet: the menu starts connecting and shares nothing.
  const calls = [];
  await workerContext.menuClicked(
    { menuItemId: "ra-ask-arc" },
    tabAt(79, "https://shop.example/cart"),
    {
      deviceId: async () => "",
      pair: async () => calls.push("pair"),
      share: async () => calls.push("share"),
      grant: async () => calls.push("grant"),
    },
  );
  assert.deepEqual(calls, ["pair"]);

  disk.deviceId = "browser-9";
  disk.deviceToken = "fixture-token";
  // Ask Arc: the tab is shared read only (its site is not allowed) and Arc
  // opens next to it with the tab attached, without the address's query.
  await click("ra-ask-arc", tabAt(80, "https://shop.example/cart?session=abc#top"));
  assert.equal(grants.get(80).mode, "tab");
  assert.deepEqual([...grants.get(80).permissions], ["read"]);
  assert.equal(created.length, 1);
  const arc = new URL(created[0].url);
  assert.equal(arc.origin + arc.pathname, "https://agent.remotearc.app/dashboard/agent/chat");
  assert.equal(arc.searchParams.get("page"), "browser-9:80");
  assert.equal(arc.searchParams.get("title"), "Your cart");
  assert.equal(arc.searchParams.get("url"), "https://shop.example/cart");
  assert.equal(created[0].index, 5, "Arc opens next to the page");
  assert.equal(created[0].openerTabId, 80);

  // A tab already shared with Click & fill keeps it.
  share(81, "https://mail.example.com/inbox", ["read", "interact"]);
  await click("ra-ask-arc", { ...fakeTabs.get(81), index: 0 });
  assert.deepEqual([...grants.get(81).permissions], ["read", "interact"]);
  assert.equal(new URL(created[1].url).searchParams.get("page"), "browser-9:81");

  // Share: read only, and nothing opens.
  await click("ra-share-tab", tabAt(82, "https://news.example.org/today"));
  assert.deepEqual([...grants.get(82).permissions], ["read"]);
  assert.equal(created.length, 2);

  // Not a web page, or not one of the items: nothing happens.
  await click("ra-ask-arc", { id: 83, index: 0, url: "chrome://settings/" });
  await click("other-item", tabAt(84, "https://shop.example/"));
  assert.equal(grants.has(83) || grants.has(84), false);
  assert.equal(created.length, 2);

  // An hour: Chrome is asked during the click, before anything else runs.
  const requested = [];
  let answer = async () => true;
  chrome.permissions.request = (what) => {
    requested.push(...what.origins);
    return answer();
  };
  clicked({ menuItemId: "ra-site-hour" }, tabAt(85, "https://crm.example.net/deals"));
  assert.deepEqual(requested, ["https://crm.example.net/*"], "asked within the click");
  await after();
  const until = disk.raSites["https://crm.example.net"].until;
  assert(Math.abs(until - (Date.now() + 3600000)) < 5000, "allowed for one hour");
  assert.equal(grants.get(85).mode, "site");
  assert.deepEqual([...grants.get(85).permissions], ["read", "interact"]);
  // Declined: nothing is kept.
  answer = async () => false;
  await click("ra-site-hour", tabAt(86, "https://bank.example.net/"));
  assert.equal(disk.raSites["https://bank.example.net"], undefined);
  assert.equal(grants.has(86), false);
  // A Chrome that refuses the request outside a page opens the approval page,
  // set to an hour, instead.
  answer = async () => {
    throw new Error("This function must be called during a user gesture");
  };
  await click("ra-site-hour", tabAt(87, "https://wiki.example.net/page"));
  assert.equal(
    created.at(-1).url,
    "chrome-extension://fixture/approve.html?origin=https%3A%2F%2Fwiki.example.net&duration=hour",
  );
  assert.equal(grants.has(87), false);

  delete chrome.permissions.request;
  delete disk.deviceId;
  delete disk.deviceToken;
  for (const tabId of [80, 81, 82, 85]) await workerContext.revokeGrant(tabId);
  delete disk.raSites["https://crm.example.net"];
  chrome.tabs.create = createTab;
}

// Exercise a suspended browser, an old close arriving late, and an action
// whose permission check takes it beyond the deadline.
{
  let now = 100_000;
  let steady = 0;
  const pass = (ms) => {
    now += ms;
    steady += ms;
  };
  const intervals = new Set();
  const timers = new Map();
  const sockets = [];
  class Socket {
    static OPEN = 1;
    static CLOSING = 2;
    listeners = {};
    sent = [];
    readyState = 1;
    constructor() {
      sockets.push(this);
    }
    addEventListener(name, handler) {
      this.listeners[name] = handler;
    }
    close() {
      this.readyState = Socket.CLOSING;
    }
    send(data) {
      this.sent.push(JSON.parse(data));
    }
    receive(message) {
      return this.listeners.message({ data: JSON.stringify(message) });
    }
  }
  const context = vm.createContext({
    WebSocket: Socket,
    URL,
    Date: { now: () => now, parse: Date.parse },
    performance: { now: () => steady },
    setTimeout(fn, delay) {
      timers.set(fn, delay);
      return fn;
    },
    clearTimeout(fn) {
      timers.delete(fn);
    },
    setInterval(fn) {
      intervals.add(fn);
      return fn;
    },
    clearInterval(fn) {
      intervals.delete(fn);
    },
  });
  loadModule("relay-connection.js", context);
  const creds = { deviceId: "browser", deviceToken: "fake", relayUrl: "ws://localhost" };
  let dispatched = 0;
  let finish;
  const link = context.createRelayConnection(
    async () => creds,
    () => ({ type: "hello" }),
    async (tool, args, policy, check) => {
      if (tool === "slow")
        await new Promise((resolve) => {
          finish = resolve;
        });
      check();
      return ++dispatched;
    },
  );
  const call = { type: "call", id: "1", tool: "read", expires_at: new Date(1100).toISOString() };
  await link.connect();
  const first = sockets[0];
  first.listeners.open();
  await first.receive({ type: "clock", now: 1000 });
  await first.receive(call);
  assert.equal(first.sent.at(-1).result, 1);
  await first.receive({ ...call, expires_at: "invalid" });
  assert.match(first.sent.at(-1).error, /DEVICE_CALL_EXPIRED/);
  const slow = first.receive({ ...call, tool: "slow" });
  pass(100);
  finish();
  await slow;
  assert.match(first.sent.at(-1).error, /DEVICE_CALL_EXPIRED/);
  const inFlight = first.receive({ ...call, tool: "slow", expires_at: undefined });
  pass(66_000);
  for (const tick of intervals) tick();
  assert.equal(link.connected(), false);
  assert.equal(intervals.size, 0);
  assert.equal(timers.size, 1);
  const [retry, delay] = timers.entries().next().value;
  assert.ok(delay >= 500 && delay <= 1000);
  timers.delete(retry);
  retry();
  await new Promise((resolve) => setImmediate(resolve));
  const second = sockets[1];
  second.listeners.open();
  first.listeners.close();
  await first.receive({ ...call, expires_at: undefined });
  finish();
  await inFlight;
  assert.equal(dispatched, 1);
  assert.equal(intervals.size, 1);
  assert.equal(second.sent.length, 1);
  await second.receive({ type: "probe", id: "test" });
  assert.equal(second.sent.at(-1).type, "probe_ack");
  for (const tick of intervals) tick();
  assert.equal(second.sent.at(-1).type, "ping");
  await second.receive({ type: "pong" });
  // A small drift keeps the socket. A step in this computer's clock while
  // pongs still arrive starts a new connection, whose hello brings the
  // Relay's clock again, so fresh calls are not refused as expired.
  pass(20_000);
  now += 4_000;
  await second.receive({ type: "pong" });
  assert.equal(link.connected(), true);
  now += 50_000;
  await second.receive({ type: "pong" });
  assert.equal(link.connected(), false);
  const [reconnect] = timers.keys();
  timers.delete(reconnect);
  reconnect();
  await new Promise((resolve) => setImmediate(resolve));
  const third = sockets[2];
  third.listeners.open();
  assert.equal(third.sent[0].type, "hello");
  await third.receive({ type: "clock", now: 5_000 });
  await third.receive({ ...call, expires_at: new Date(50_000).toISOString() });
  assert.equal(third.sent.at(-1).result, 2);
  link.disconnect();
  second.listeners.close();
  third.listeners.close();
  assert.equal(intervals.size + timers.size, 0);
  const pending = link.connect();
  link.disconnect();
  await pending;
  assert.equal(sockets.length, 3);
}

// Every word the extension shows is in English and Chinese, with the same
// {names} in both, and every word on the list is shown somewhere.
{
  const { LANGUAGES, say, wordsFor } = await import("./strings.js");
  assert.deepEqual(LANGUAGES, ["en", "zh"]);
  const en = wordsFor("en");
  const zh = wordsFor("zh");
  assert.deepEqual(Object.keys(zh).sort(), Object.keys(en).sort());
  const names = (text) => [...text.matchAll(/\{(\w+)\}/g)].map((match) => match[1]).sort();
  for (const key of Object.keys(en)) {
    assert.ok(en[key].trim() && zh[key].trim(), key);
    assert.deepEqual(names(zh[key]), names(en[key]), key);
  }
  assert.equal(say("site.allow", { site: "linear.app" }, "zh"), "允许整个 linear.app");
  assert.equal(say("tab.pause", {}, "fr"), "Pause", "another language falls back to English");

  // A browser pairs with a name that says which browser on which system.
  const { browserBrand, defaultDeviceName } = await import("./browser-device.js");
  const brands = (...names) => ({ userAgentData: { brands: names.map((brand) => ({ brand })) } });
  assert.equal(browserBrand(brands("Chromium", "Google Chrome", "Not.A/Brand")), "Chrome");
  assert.equal(browserBrand(brands("Chromium", "Microsoft Edge")), "Edge");
  assert.equal(browserBrand(brands("Brave", "Chromium")), "Brave");
  assert.equal(browserBrand({}), "Chrome");
  const runtime = (os) => ({ getPlatformInfo: async () => ({ os }) });
  assert.equal(await defaultDeviceName(runtime("mac"), brands("Google Chrome")), "Chrome on Mac");
  assert.equal(
    await defaultDeviceName(runtime("win"), brands("Microsoft Edge")),
    "Edge on Windows",
  );
  assert.equal(await defaultDeviceName(runtime("openbsd"), {}), "Chrome");
  assert.equal(
    await defaultDeviceName({ getPlatformInfo: () => Promise.reject(new Error("no")) }, {}),
    "Chrome",
  );
  assert.equal(await defaultDeviceName(undefined, {}), "Chrome");
  assert.equal(
    say("device.nameOn", { browser: "Chrome", system: "Linux" }, "zh"),
    "Linux 上的 Chrome",
  );

  const quoted = new Set();
  for (const file of [
    "popup-view.js",
    "popup.js",
    "approve.js",
    "approve.html",
    "browser-device.js",
    "ai-activity.js",
    "tab-help.js",
    "side-ball.js",
    "side-panel-view.js",
    "tab-timeline.js",
    "page-menu.js",
  ]) {
    const source = fs.readFileSync(new URL("./" + file, import.meta.url), "utf8");
    for (const match of source.matchAll(/"([a-z]+\.[A-Za-z0-9]+)"/g)) quoted.add(match[1]);
    for (const match of source.matchAll(/say\("([^"]+)"[,)]/g))
      assert.ok(match[1] in en, file + " shows a word that is not on the list: " + match[1]);
  }
  for (const level of ["off", "read", "act"])
    quoted.add("level." + level).add(`level.${level}Note`);
  const { activityKind } = await import("./ai-activity.js");
  const kinds = new Set(["navigate", "wait"]);
  for (const tool of ["browser_read_page", "browser_click", "browser_fill"])
    kinds.add(activityKind(tool));
  for (const action of [
    "click",
    "check",
    "uncheck",
    "fill",
    "fill_form",
    "select",
    "press",
    "scroll",
    "upload",
  ])
    kinds.add(activityKind("ra_act", { action }));
  assert.equal(activityKind("ra_ping"), "", "the worker's own checks are not shown");
  for (const kind of kinds) {
    assert.ok(`doing.${kind}` in en, kind);
    quoted.add(`doing.${kind}`);
  }
  // Every step the timeline keeps reads as words in both languages, and
  // a page's address loses its query, which can hold tokens.
  const { describeStep, stepOf } = await import("./tab-timeline.js");
  const page = { name: "Field", selected: "One", url: "https://shop.example/cart?token=x#y" };
  const timelineSteps = [
    stepOf({ action: "open" }, page),
    stepOf({ action: "navigate", url: "https://shop.example/" }, {}),
    stepOf({ action: "back" }),
    stepOf({ action: "reload" }),
    ...["click", "check", "uncheck", "fill", "select"].flatMap((action) => [
      stepOf({ action, value: "v" }, page),
      stepOf({ action }, {}),
    ]),
    stepOf({ action: "fill", secret: "handle" }, page),
    stepOf({ action: "fill_form", fields: [{}, {}] }),
    stepOf({ action: "press", key: "Enter" }),
    stepOf({ action: "read" }, { title: "Cart" }),
    stepOf({ action: "help", help: "Sign in" }),
    stepOf({ action: "helped" }),
    stepOf(
      {
        action: "upload",
        file: { url: "https://relay.example/file-resource/tok", name: "cv.pdf" },
      },
      { name: "Field", uploaded: { name: "cv.pdf", size: 9 } },
    ),
    stepOf({ action: "upload", file: { name: "cv.pdf" } }, {}),
    stepOf({ action: "uploadAsk", file: "cv.pdf" }),
    stepOf({ action: "uploadAllowed" }),
    stepOf({ action: "uploadDeclined" }),
  ];
  // An upload keeps the file's name, never the link it came through.
  assert.deepEqual({ ...timelineSteps.at(-5) }, { kind: "upload", name: "Field", file: "cv.pdf" });
  assert.equal(timelineSteps[0].place, "shop.example/cart");
  assert.equal(timelineSteps[1].place, "shop.example");
  assert.equal(stepOf({ action: "scroll" }), null);
  assert.equal(stepOf({ action: "wait" }), null);
  const values = { name: "Field", count: 2, key: "Enter" };
  for (const lang of LANGUAGES)
    for (const step of timelineSteps) {
      const { title, detail } = describeStep(step, lang);
      assert.ok(title && !/step\.|[{}]/.test(title + detail), lang + " " + JSON.stringify(step));
      for (const key of Object.keys(en))
        if (key.startsWith("step.") && [title, detail].includes(say(key, values, lang)))
          quoted.add(key);
    }
  assert.deepEqual(
    Object.keys(en).filter((key) => !quoted.has(key)),
    [],
    "every word on the list is shown somewhere",
  );
}

// Pairing asks with a name that says which browser on which system, opens
// the page with a hint that it is a browser, and keeps the name the owner gave.
{
  const saved = { chrome: globalThis.chrome, fetch: globalThis.fetch };
  const { setInterval: realInterval, clearInterval: realClear } = globalThis;
  const requests = [];
  const opened = [];
  const stored = {};
  let connected = 0;
  globalThis.chrome = {
    runtime: { getPlatformInfo: async () => ({ os: "win" }) },
    tabs: { create: async ({ url }) => opened.push(url) },
    storage: { local: { set: async (values) => Object.assign(stored, values) } },
  };
  globalThis.fetch = async (url, init) => {
    requests.push({ url, body: JSON.parse(init.body) });
    if (url.endsWith("/api/device/start"))
      return Response.json({
        device_code: "dc",
        device_secret: "ds",
        verification_uri_complete: "https://mcp.remotearc.app/device?code=ABCD-EFGH",
        interval: 2,
      });
    return Response.json({
      device_id: "browser-1",
      device_token: "ds",
      relay_url: "wss://mcp.remotearc.app",
      device_name: "Chrome on the work laptop",
    });
  };
  // Poll at once instead of every two seconds.
  globalThis.setInterval = (poll) => (setTimeout(poll, 0), 1);
  globalThis.clearInterval = () => undefined;
  try {
    const { startPairing } = await import("./pairing.js");
    await startPairing(async () => connected++);
    await new Promise((resolve) => setTimeout(resolve, 20));
    assert.deepEqual(requests[0].body, {
      device_name: "Chrome on Windows",
      platform: "browser",
      arch: "chrome",
      hostname: "chrome-extension",
    });
    const page = new URL(opened[0]);
    assert.equal(page.searchParams.get("code"), "ABCD-EFGH");
    assert.equal(page.searchParams.get("device"), "browser");
    assert.equal(stored.deviceName, "Chrome on the work laptop", "the owner's name is kept");
    assert.equal(stored.deviceId, "browser-1");
    assert.equal(connected, 1);
  } finally {
    Object.assign(globalThis, saved, { setInterval: realInterval, clearInterval: realClear });
  }
}

process.stdout.write(
  "Remote Arc browser connection, deadlines, capability, concurrent submit, durable ledger, shared tab navigation, snapshot order, share-all, one-time secret, pause, stop-all, activity, needs-you, timeline, page ball, upload, site request, pairing name and wording tests passed\n",
);
