// The popup, the approval page and the bar on shared pages, in Chromium with
// Chrome's extension APIs stood in for: what the user sees in each state and
// what each control asks the worker to do.
// Run: node apps/browser-extension/popup-test.mjs
import assert from "node:assert/strict";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";

const here = path.dirname(fileURLToPath(import.meta.url));
const TYPES = {
  ".html": "text/html",
  ".css": "text/css",
  ".js": "text/javascript",
  ".svg": "image/svg+xml",
  ".woff2": "font/woff2",
};
const FORM = `<!doctype html><html><body>
  <label>Title <input id="title"></label>
  <label>Description <textarea id="description"></textarea></label>
</body></html>`;

const server = http.createServer((req, res) => {
  const name = new URL(req.url, "http://x").pathname.slice(1);
  if (name === "form.html") return res.writeHead(200, { "content-type": "text/html" }).end(FORM);
  const file = path.join(here, name);
  if (!file.startsWith(here + path.sep) || !fs.existsSync(file)) return res.writeHead(404).end();
  res.writeHead(200, { "content-type": TYPES[path.extname(file)] || "text/plain" });
  fs.createReadStream(file).pipe(res);
});
await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
const base = `http://127.0.0.1:${server.address().port}/`;

const icon = (colour) =>
  "data:image/svg+xml," +
  encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg"><rect width="16" height="16" fill="${colour}"/></svg>`,
  );
const grant = (tabId, title, url, permissions, favIconUrl = "") => ({
  tabId,
  title,
  url,
  origin: new URL(url).origin,
  mode: "site",
  permissions,
  favIconUrl,
});
const linear = grant(
  41,
  "New issue · Linear",
  "https://linear.app/acme/new",
  ["read", "interact"],
  icon("#5e6ad2"),
);
const WORKING = {
  connected: true,
  deviceName: "Chrome on Personal Mac",
  version: "0.5.1",
  activeTab: { id: 41, title: linear.title, url: linear.url, favIconUrl: linear.favIconUrl },
  activeSite: { origin: "https://linear.app", allowed: true },
  activeGrant: linear,
  sites: ["https://linear.app", "https://github.com"],
  grants: [
    linear,
    grant(
      42,
      "Bug triage",
      "https://docs.google.com/sheet",
      ["read"],
      "https://icons.invalid/x.ico",
    ),
  ],
  allowCodes: false,
  windowShare: { tabs: 2, sites: [] },
  hold: { all: false, tabs: [] },
  activity: { 41: { kind: "fill", at: 1 } },
  requests: [],
};

const browser = await chromium.launch();

// A page with Chrome's APIs stood in for: every message the page sends is
// kept, and the worker answers with `state` (or `answers[type]`).
async function open(
  file,
  {
    state = WORKING,
    language = "en-US",
    granted = true,
    answers = {},
    local = {},
    session,
    clock,
  } = {},
) {
  const page = await browser.newPage({ viewport: { width: 380, height: 600 } });
  // A page whose words depend on the time of day reads a fixed clock; timers keep running.
  if (clock !== undefined) await page.clock.setFixedTime(clock);
  const errors = [];
  page.on("pageerror", (error) => errors.push(error));
  await page.route("https://icons.invalid/**", (route) => route.abort());
  await page.addInitScript(
    ({ state, language, granted, answers, local, session }) => {
      const changed = [];
      globalThis.__sent = [];
      globalThis.__asked = [];
      globalThis.__state = state;
      globalThis.__storageChanged = () => changed.forEach((listener) => listener({}, "session"));
      globalThis.chrome = {
        runtime: {
          async sendMessage(message) {
            globalThis.__sent.push(message);
            if (message.type === "browser-state") return globalThis.__state;
            return answers[message.type] ?? { ok: true };
          },
        },
        tabs: {
          async update(tabId, props) {
            globalThis.__sent.push({ type: "tabs.update", tabId, ...props });
            return { id: tabId, windowId: 7 };
          },
        },
        windows: {
          getCurrent: async () => ({ id: 7 }),
          async update(windowId, props) {
            globalThis.__sent.push({ type: "windows.update", windowId, ...props });
          },
        },
        permissions: {
          async request({ origins }) {
            globalThis.__asked.push({ origins, gesture: navigator.userActivation.isActive });
            return granted;
          },
        },
        storage: {
          local: { get: async (key) => (key in local ? { [key]: local[key] } : {}) },
          ...(session ? { session: { get: async (key) => ({ [key]: session[key] }) } } : {}),
          onChanged: { addListener: (listener) => changed.push(listener) },
        },
        i18n: { getUILanguage: () => language },
      };
    },
    { state, language, granted, answers, local, session },
  );
  await page.goto(base + file);
  page.errors = errors;
  return page;
}

const sent = (page, type) =>
  page.evaluate((type) => globalThis.__sent.filter((message) => message.type === type), type);
// The worker's state changes, and its storage tells the popup.
const update = (page, change) =>
  page.evaluate((change) => {
    globalThis.__state = { ...globalThis.__state, ...change };
    globalThis.__storageChanged();
  }, change);
// Brings forward the redraw that a site icon which failed to load leaves to the
// popup's next refresh, up to three seconds later. A redraw replaces every
// control, and one replaced while it is being measured has no place at all.
const settle = async (page) => {
  const asks = (await sent(page, "browser-state")).length;
  await update(page, {});
  await page.waitForFunction(
    (asks) => globalThis.__sent.filter((m) => m.type === "browser-state").length > asks,
    asks,
  );
  // The answer is drawn before the next timer runs.
  await page.evaluate(() => new Promise((done) => setTimeout(done)));
};
const lastSent = async (page, type) => {
  await page.waitForFunction((type) => globalThis.__sent.some((m) => m.type === type), type);
  return (await sent(page, type)).at(-1);
};

try {
  // The tab in front, with the AI filling in a field there.
  {
    const page = await open("popup.html");
    await page.locator("header img").evaluate((image) => image.decode());
    assert.equal(await page.locator("header b").innerText(), "RemoteArc");
    const levels = page.getByRole("radiogroup", { name: "AI access on this tab" });
    assert.equal(
      await levels.getByRole("radio", { name: "Click & fill" }).getAttribute("aria-checked"),
      "true",
    );
    await page.getByText("Your AI is working here").waitFor();
    await page.getByText("Filling in a field").waitFor();
    await page.getByText("Working now").waitFor();

    await levels.getByRole("radio", { name: "Read" }).click();
    assert.equal((await lastSent(page, "set-tab-access")).level, "read");
    await levels.getByRole("radio", { name: "Click & fill" }).focus();
    await page.keyboard.press("ArrowLeft");
    assert.equal((await sent(page, "set-tab-access")).length, 2, "arrow keys pick the next level");
    assert.equal(
      await page.evaluate(() => document.activeElement.textContent),
      "Read",
      "focus moves with the choice",
    );
    await levels.getByRole("radio", { name: "Click & fill" }).focus();
    await page.keyboard.press("ArrowRight");
    assert.equal((await sent(page, "set-tab-access")).length, 2, "the arrows stop at either end");

    // The icon that does not load becomes the globe.
    await page.waitForFunction(() => document.querySelectorAll("img[data-favicon]").length === 2);
    await settle(page);

    // A step arrives while Pause is held: no redraw, and the click lands.
    const pause = await page.getByRole("button", { name: "Pause" }).boundingBox();
    await page.mouse.move(pause.x + pause.width / 2, pause.y + pause.height / 2);
    await page.mouse.down();
    const asks = await page.evaluate(() => globalThis.__sent.length);
    await update(page, { activity: { 41: { kind: "click", at: 2 } } });
    await page.waitForFunction((asks) => globalThis.__sent.length > asks, asks);
    assert.equal(await page.getByText("Clicking on the page").count(), 0, "no redraw while held");
    await page.mouse.up();
    assert.equal((await lastSent(page, "pause-tab")).tabId, 41);
    await page.getByText("Clicking on the page").waitFor();

    // When the AI stops working, Pause stays where it was.
    await update(page, { activity: {} });
    await page.getByText("Your AI isn't doing anything here").waitFor();
    assert.deepEqual(await page.getByRole("button", { name: "Pause" }).boundingBox(), pause);
    await page.getByRole("button", { name: "Stop sharing Bug triage" }).click();
    assert.equal((await lastSent(page, "revoke-tab-id")).tabId, 42);

    // A site icon that does not load becomes the globe, and is not asked
    // for again when the popup redraws.
    await page.waitForFunction(() => document.querySelectorAll("img[data-favicon]").length === 2);
    const rows = page.locator(".row");
    assert.equal(await rows.nth(1).locator(".tile-blank svg").count(), 1);
    const asked = [];
    page.on("request", (request) => asked.push(request.url()));
    await update(page, { activity: { 41: { kind: "read", at: 3 } } });
    await page.getByText("Reading the page").waitFor();
    assert.deepEqual(asked, []);

    // Switching the allowed site off removes it; nothing is asked of Chrome.
    const site = page.getByRole("switch", { name: "Allow all of linear.app" });
    assert.equal(await site.getAttribute("aria-checked"), "true");
    await site.click();
    assert.equal((await lastSent(page, "remove-site")).origin, "https://linear.app");
    await page.getByRole("status").filter({ hasText: "Removed linear.app." }).waitFor();

    // The AI pauses on its own tab: the popup follows the worker's storage.
    await update(page, { activity: {}, hold: { all: false, tabs: [41] } });
    await page.getByText("It waits until you resume").waitFor();
    await page.getByText("Paused", { exact: true }).first().waitFor();
    await page.getByRole("button", { name: "Resume" }).click();
    assert.equal((await lastSent(page, "resume-tab")).tabId, 41);

    await page.getByRole("button", { name: "Stop all access" }).click();
    await lastSent(page, "stop-all");
    await page.getByRole("status").filter({ hasText: "Stopped all AI access." }).waitFor();
    assert.deepEqual(page.errors, []);
    await page.close();
  }

  // The AI asked the user to do a step: on this tab the row says what, with
  // Done; a step on another tab takes the user there.
  {
    const state = {
      ...WORKING,
      help: {
        41: { help: "Sign in to <b>Linear</b>", origin: "https://linear.app", at: 1 },
        42: { help: "Enter the code sent to your phone", origin: "https://docs.google.com", at: 2 },
      },
    };
    const page = await open("popup.html", { state });
    await page.getByText("Your AI needs you", { exact: true }).waitFor();
    await page.getByText("Sign in to <b>Linear</b>").waitFor();
    assert.equal(await page.getByRole("button", { name: "Pause" }).count(), 0);
    await page.getByRole("button", { name: "Done, continue" }).click();
    assert.equal((await lastSent(page, "help-done")).tabId, 41);

    const elsewhere = page.getByRole("region", { name: "Your AI needs you on docs.google.com" });
    await elsewhere.getByText("Enter the code sent to your phone").waitFor();
    assert.equal(
      await page.evaluate(() =>
        document
          .querySelector('[role="radiogroup"]')
          .compareDocumentPosition(document.querySelector('[data-action="go-to-tab"]')),
      ),
      4,
      "it comes after this tab's card, so it never moves the levels",
    );
    await elsewhere.getByRole("button", { name: "Go to tab" }).click();
    assert.deepEqual(await lastSent(page, "tabs.update"), {
      type: "tabs.update",
      tabId: 42,
      active: true,
    });
    assert.deepEqual(await lastSent(page, "windows.update"), {
      type: "windows.update",
      windowId: 7,
      focused: true,
    });
    assert.equal(await page.locator(".row .held").count(), 2, "both tabs say they need you");
    await page.locator(".row .held").first().filter({ hasText: "Needs you" }).waitFor();

    // When the step is done, the row goes back to what the AI is doing.
    await update(page, { help: {} });
    await page.getByText("Filling in a field").waitFor();
    assert.equal(await elsewhere.count(), 0);
    assert.deepEqual(page.errors, []);
    await page.close();

    const zh = await open("popup.html", { state, language: "zh-CN" });
    await zh.getByRole("button", { name: "好了，继续" }).waitFor();
    await zh.getByText("AI 需要你在 docs.google.com 帮一下").waitFor();
    await zh.close();
  }

  // A site that is not allowed yet, a site the AI asked for, and a window
  // whose sites Chrome has to allow first.
  {
    const notion = { id: 44, title: "Q1 planning", url: "https://www.notion.so/q1" };
    const state = {
      ...WORKING,
      activeTab: notion,
      activeSite: { origin: "https://www.notion.so", allowed: false },
      activeGrant: null,
      activity: {},
      requests: [{ origin: "https://admin.shopify.com", at: 2 }],
      windowShare: { tabs: 3, sites: ["https://www.notion.so/*"] },
    };
    const answers = { "share-window-tabs": { shared: 2, skipped: ["https://www.notion.so"] } };
    const page = await open("popup.html", { state, answers });
    const levels = page.getByRole("radiogroup", { name: "AI access on this tab" });
    assert.equal(
      await levels.getByRole("radio", { name: "Off" }).getAttribute("aria-checked"),
      "true",
    );
    await page.getByText("Your AI can't see this tab.").waitFor();

    await page.getByRole("switch", { name: "Allow all of www.notion.so" }).click();
    assert.equal((await lastSent(page, "site-allowed")).origin, "https://www.notion.so");
    assert.deepEqual(await page.evaluate(() => globalThis.__asked), [
      { origins: ["https://www.notion.so/*"], gesture: true },
    ]);

    await page.getByText("Your AI asks to use admin.shopify.com").waitFor();
    assert.equal(
      await page.evaluate(() =>
        document
          .querySelector('[role="radiogroup"]')
          .compareDocumentPosition(document.querySelector('[data-action="review-request"]')),
      ),
      4,
      "a request comes after this tab's card, so it never moves the levels",
    );
    await page.getByRole("button", { name: "Review" }).click();
    assert.equal((await lastSent(page, "review-request")).origin, "https://admin.shopify.com");

    await page.locator("#share-window").click();
    assert.equal((await lastSent(page, "share-window-tabs")).windowId, 7);
    assert.equal((await page.evaluate(() => globalThis.__asked)).length, 2);
    await page
      .getByRole("status")
      .filter({ hasText: "Shared 2 tabs. Not allowed: www.notion.so." })
      .waitFor();
    await page.close();

    const refused = await open("popup.html", { state, granted: false });
    await refused.getByRole("switch", { name: "Allow all of www.notion.so" }).click();
    await refused
      .getByRole("status")
      .filter({ hasText: "Chrome did not allow the site." })
      .waitFor();
    assert.deepEqual(await sent(refused, "site-allowed"), []);
    await refused.close();
  }

  // Stopped: one Resume, and no second Stop.
  {
    const state = {
      ...WORKING,
      hold: { all: true, tabs: [] },
      grants: [],
      activeGrant: null,
      activity: {},
    };
    const page = await open("popup.html", { state });
    await page.getByText("AI access is stopped").waitFor();
    assert.equal(await page.getByRole("button", { name: "Stop all access" }).count(), 0);
    await page.getByRole("button", { name: "Resume" }).click();
    await lastSent(page, "resume-all");
    await page.getByText("No tabs yet.", { exact: false }).waitFor();
    await page.close();
  }

  // An upload the user approves first: the row names the file, with Allow
  // and Don't allow, and each tells the worker which tab.
  {
    const state = {
      ...WORKING,
      help: {
        41: {
          help: "Upload “cv.pdf” to this page?",
          upload: "cv.pdf",
          origin: "https://linear.app",
          at: 1,
        },
      },
    };
    const page = await open("popup.html", { state });
    await page.getByText("Your AI wants to upload a file", { exact: true }).waitFor();
    await page.getByText("cv.pdf", { exact: true }).waitFor();
    await page.getByRole("button", { name: "Don't allow" }).click();
    assert.equal((await lastSent(page, "help-deny")).tabId, 41);
    await page.getByRole("button", { name: "Allow", exact: true }).click();
    assert.equal((await lastSent(page, "help-done")).tabId, 41);
    assert.deepEqual(page.errors, []);
    await page.close();
  }

  // Sites and settings, and back.
  {
    const page = await open("popup.html");
    await page.getByRole("button", { name: "Sites and settings" }).click();
    await page.getByRole("heading", { name: "Sites and settings" }).waitFor();
    assert.equal(
      await page.evaluate(() => document.activeElement.getAttribute("aria-label")),
      "Back",
    );
    await page.getByRole("button", { name: "Remove github.com" }).click();
    assert.equal((await lastSent(page, "remove-site")).origin, "https://github.com");
    assert.equal(
      await page.getByRole("button", { name: /for 1 more hour/ }).count(),
      0,
      "a site with no end has nothing to add",
    );
    const codes = page.getByRole("switch", { name: "Let your AI fill one-time codes" });
    assert.equal(await codes.getAttribute("aria-checked"), "false");
    await codes.click();
    assert.equal((await lastSent(page, "set-allow-codes")).enabled, true);
    const uploads = page.getByRole("switch", { name: "Let your AI upload files to pages" });
    assert.equal(await uploads.getAttribute("aria-checked"), "true", "on until turned off");
    await uploads.click();
    assert.deepEqual(await lastSent(page, "upload-settings"), {
      type: "upload-settings",
      on: false,
    });
    const askFirst = page.getByRole("switch", { name: "Ask me before each upload" });
    assert.equal(await askFirst.getAttribute("aria-checked"), "false");
    await askFirst.click();
    assert.deepEqual(await lastSent(page, "upload-settings"), {
      type: "upload-settings",
      ask: true,
    });
    await update(page, { uploads: { on: false, ask: true } });
    await page.waitForFunction(
      () =>
        document.querySelector('[data-action="toggle-uploads"]')?.getAttribute("aria-checked") ===
        "false",
    );
    assert.equal(
      await page.getByRole("link", { name: "Manage them in RemoteArc" }).getAttribute("href"),
      "https://agent.remotearc.app/dashboard/connect/devices",
    );
    await page.getByText("Chrome on Personal Mac").waitFor();
    assert.equal(
      await page.getByRole("link", { name: "Privacy" }).getAttribute("href"),
      "https://remotearc.app/privacy",
    );
    await page.getByRole("button", { name: "Back" }).click();
    await page.getByRole("radiogroup", { name: "AI access on this tab" }).waitFor();
    assert.equal(
      await page.evaluate(() => document.activeElement.getAttribute("aria-label")),
      "Sites and settings",
    );
    await page.getByRole("button", { name: "Sites and settings" }).click();
    await page.getByRole("button", { name: "Disconnect" }).click();
    await lastSent(page, "disconnect-browser");
    await page.close();
  }

  // A site allowed for a limited time shows how long it has left, on the
  // main screen and in the list, where Add 1 hour moves its end.
  {
    // Midday, so tonight's midnight is more than an hour away whenever this runs.
    const now = new Date(2026, 11, 18, 12, 0).getTime();
    const midnight = new Date(now);
    midnight.setHours(24, 0, 0, 0);
    const page = await open("popup.html", {
      clock: now,
      state: {
        ...WORKING,
        activeSite: { origin: "https://linear.app", allowed: true, until: now + 41.5 * 60000 },
        sites: ["https://github.com", "https://linear.app", "https://notion.so"],
        siteUntil: {
          "https://github.com": midnight.getTime(),
          "https://linear.app": now + 41.5 * 60000,
          "https://notion.so": null,
        },
      },
    });
    await page.getByText("42 min left").waitFor();
    await page.getByRole("button", { name: "Sites and settings" }).click();
    await page.getByText("Until midnight").waitFor();
    assert.equal(await page.getByText("42 min left").count(), 1);
    assert.equal(await page.getByRole("button", { name: /for 1 more hour/ }).count(), 2);
    await page.getByRole("button", { name: "Allow linear.app for 1 more hour" }).click();
    assert.equal((await lastSent(page, "extend-site")).origin, "https://linear.app");
    assert.deepEqual(page.errors, []);
    await page.close();
  }

  // First run, a browser page, and Chinese.
  {
    const first = await open("popup.html", { state: { connected: false, version: "0.5.1" } });
    await first.getByRole("heading", { name: "Let your AI work in this browser" }).waitFor();
    await first.getByRole("button", { name: "Connect to RemoteArc" }).click();
    await lastSent(first, "start-pairing");
    await first.getByRole("status").filter({ hasText: "Approve this browser" }).waitFor();
    await first.close();

    const state = {
      ...WORKING,
      activeTab: { id: 1, url: "chrome://newtab/" },
      activeSite: null,
      activeGrant: null,
    };
    const newTab = await open("popup.html", { state });
    await newTab.getByText("This page can't be shared").waitFor();
    assert.equal(await newTab.getByRole("radiogroup").count(), 0);
    await newTab.close();

    const zh = await open("popup.html", { language: "zh-CN" });
    await zh.getByRole("radio", { name: "点击和填写" }).waitFor();
    assert.equal(await zh.evaluate(() => document.documentElement.lang), "zh-CN");
    await zh.getByRole("button", { name: "停止全部访问" }).waitFor();
    await zh.close();
  }

  // The page that asks for a site.
  {
    const origin = encodeURIComponent("https://admin.shopify.com");
    const page = await open("approve.html?origin=" + origin);
    await page
      .getByRole("heading", { name: "Allow your AI to work on admin.shopify.com?" })
      .waitFor();
    const always = page.getByRole("radio", { name: "Always" });
    assert.equal(await always.isChecked(), true, "with no earlier choice, a site has no end");
    assert.equal(await page.locator("#ends").isHidden(), true);
    await page.getByRole("button", { name: "Allow admin.shopify.com" }).click();
    assert.deepEqual(await lastSent(page, "site-allowed"), {
      type: "site-allowed",
      origin: "https://admin.shopify.com",
      duration: "always",
    });
    assert.deepEqual(await page.evaluate(() => globalThis.__asked), [
      { origins: ["https://admin.shopify.com/*"], gesture: true },
    ]);
    await page.close();

    // How long: real radio buttons that arrow keys move between, and the
    // Allow button says what it will do.
    const hour = await open("approve.html?origin=" + origin);
    await hour.getByRole("group", { name: "How long" }).waitFor();
    await hour.getByRole("radio", { name: "Always" }).focus();
    await hour.keyboard.press("ArrowLeft");
    assert.equal(await hour.getByRole("radio", { name: "Until midnight" }).isChecked(), true);
    await hour.getByText("1 hour", { exact: true }).click();
    await hour
      .getByText(/^Ends at \d\d?:\d\d( [AP]M)?\. After that, your AI asks you again\.$/)
      .waitFor();
    await hour.getByRole("button", { name: "Allow for 1 hour" }).click();
    assert.equal((await lastSent(hour, "site-allowed")).duration, "hour");
    assert.equal(await hour.getByRole("radio", { name: "1 hour" }).isDisabled(), true);
    await hour.close();

    // The page starts on the last choice.
    const tonight = await open("approve.html?origin=" + origin, {
      language: "zh-CN",
      local: { raSiteDuration: "today" },
    });
    await tonight.getByRole("button", { name: "允许到今晚 12 点" }).waitFor();
    assert.equal(await tonight.getByRole("radio", { name: "到今晚 12 点" }).isChecked(), true);
    await tonight.getByText("今晚 12 点自动收回，之后 AI 再要用会重新问你。").waitFor();
    assert.deepEqual(tonight.errors, []);
    await tonight.close();

    // Opened from the right-click menu's hour item: an hour, whatever was last.
    const fromMenu = await open("approve.html?origin=" + origin + "&duration=hour", {
      local: { raSiteDuration: "today" },
    });
    await fromMenu.getByRole("button", { name: "Allow for 1 hour" }).waitFor();
    assert.equal(await fromMenu.getByRole("radio", { name: "1 hour" }).isChecked(), true);
    await fromMenu.close();

    // Small laptops show about 630 (1366 × 768) and 580 (1280 × 720) pixels of a page. Who
    // asks, what it may do, how long and the answer all fit there, so nobody has to look for
    // Allow. The page is in the computer's own font: a wide one, where Inter is missing,
    // breaks more lines, so there is room for that too.
    for (const [width, height] of [
      [1366, 630],
      [1280, 580],
    ])
      for (const language of ["en-US", "zh-CN"]) {
        const caller = { name: "Claude", code: "K7QX" };
        const asked = await open("approve.html?origin=" + origin + "&duration=hour", {
          language,
          session: {
            raRequests: {
              shop: {
                origin: "https://admin.shopify.com",
                at: Date.now(),
                purpose: "open",
                caller,
              },
            },
          },
        });
        await asked.setViewportSize({ width, height });
        await asked.getByText("K7QX").waitFor();
        assert.equal(await asked.locator("#ends").isVisible(), true);
        const ends = async () => {
          const answer = await asked.locator("#allow").boundingBox();
          return answer.y + answer.height;
        };
        const end = await ends();
        assert.ok(end <= height, `${language}, ${height}: Allow ends at ${end}`);
        await asked.addStyleTag({ content: "body { letter-spacing: 0.06em; }" });
        const wide = await ends();
        assert.ok(wide <= height, `${language}, ${height}, in a wide font: Allow ends at ${wide}`);
        await asked.close();
      }

    const later = await open("approve.html?origin=" + origin, { language: "zh-CN" });
    await later.getByRole("heading", { name: "允许 AI 在 admin.shopify.com 上工作？" }).waitFor();
    await later.getByRole("button", { name: "暂不" }).click();
    assert.equal((await lastSent(later, "dismiss-request")).origin, "https://admin.shopify.com");
    await later.close();

    const bad = await open("approve.html?origin=" + encodeURIComponent("javascript:alert(1)"));
    await bad.getByRole("status").filter({ hasText: "not valid" }).waitFor();
    assert.equal(await bad.locator("#allow").isDisabled(), true);
    await bad.close();
  }

  // The bar on a shared page: the worker says what the AI is doing, and only
  // a real click on Pause or Stop reaches the worker.
  {
    const page = await browser.newPage({ viewport: { width: 960, height: 600 } });
    await page.addInitScript(() => {
      globalThis.__sent = [];
      globalThis.__listeners = [];
      const attach = Element.prototype.attachShadow;
      Element.prototype.attachShadow = function (init) {
        globalThis.__root = attach.call(this, init);
        globalThis.__mode = init.mode;
        return globalThis.__root;
      };
      globalThis.chrome = {
        runtime: {
          onMessage: { addListener: (listener) => globalThis.__listeners.push(listener) },
          sendMessage: async (message) => globalThis.__sent.push(message),
        },
      };
    });
    await page.goto(base + "form.html");
    await page.addScriptTag({ url: "/page-indicator.js" });
    await page.addScriptTag({ url: "/page-indicator.js" });
    const tell = (state, kind, extra = {}) =>
      page.evaluate(
        ({ state, kind, extra }) => {
          const answers = [];
          const words = {
            working: "Your AI is using this tab",
            paused: "Your AI is paused on this tab",
            pause: "Pause",
            stop: "Stop all",
            tag: "Your AI is typing",
            needs: "Your AI needs you: Sign in to Northwind",
            done: "Done, continue",
            thanks: "Thanks. Your AI will carry on.",
            ...extra,
          };
          const message = {
            source: "remote-arc-browser",
            tool: "ra_indicator",
            arguments: { state, kind, words },
          };
          globalThis.__listeners[0](message, {}, (answer) => answers.push(answer));
          return answers;
        },
        { state, kind, extra },
      );
    assert.equal(
      await page.evaluate(() => globalThis.__listeners.length),
      1,
      "added once per page",
    );
    assert.deepEqual(
      await page.evaluate(() => {
        const answers = [];
        const kept = globalThis.__listeners[0](
          { source: "remote-arc-browser", tool: "ra_ping" },
          {},
          (a) => answers.push(a),
        );
        return [kept, answers.length];
      }),
      [false, 0],
      "the page script answers the AI's own calls",
    );

    await page.locator("#description").focus();
    assert.deepEqual(await tell("working", "fill"), [{ ok: true }]);
    assert.equal(
      await page.evaluate(() => globalThis.__mode),
      "closed",
      "the page cannot reach it",
    );
    const inBar = (selector) =>
      page.evaluate((s) => globalThis.__root.querySelector(s)?.textContent, selector);
    assert.equal(await inBar(".text"), "Your AI is using this tab");
    await page.waitForFunction(() => !globalThis.__root.querySelector(".outline").hidden);
    assert.equal(await inBar(".tag"), "Your AI is typing");
    const outline = await page.evaluate(() =>
      globalThis.__root.querySelector(".outline").getBoundingClientRect().toJSON(),
    );
    const field = await page.locator("#description").boundingBox();
    assert.ok(
      Math.abs(outline.x + 3 - field.x) < 1 && Math.abs(outline.width - 6 - field.width) < 1,
    );

    await page.evaluate(() => globalThis.__root.querySelector(".pause").click());
    assert.deepEqual(
      await page.evaluate(() => globalThis.__sent),
      [],
      "a script's click is ignored",
    );
    const pause = await page.evaluate(() =>
      globalThis.__root.querySelector(".pause").getBoundingClientRect().toJSON(),
    );
    await page.mouse.click(pause.x + pause.width / 2, pause.y + pause.height / 2);
    assert.deepEqual(await page.evaluate(() => globalThis.__sent), [{ type: "ra-page-pause" }]);

    await tell("paused");
    assert.equal(await inBar(".text"), "Your AI is paused on this tab");
    assert.equal(await page.evaluate(() => globalThis.__root.querySelector(".pause").hidden), true);
    const stop = await page.evaluate(() =>
      globalThis.__root.querySelector(".stop").getBoundingClientRect().toJSON(),
    );
    await page.mouse.click(stop.x + stop.width / 2, stop.y + stop.height / 2);
    assert.deepEqual((await page.evaluate(() => globalThis.__sent)).at(-1), {
      type: "ra-page-stop",
    });
    await tell("ended");
    assert.equal(await page.evaluate(() => globalThis.__root.querySelector(".pill").hidden), true);

    // A step the AI asked for stays on the bar, with Done, until it is done.
    const shown = (selector) =>
      page.evaluate((s) => !globalThis.__root.querySelector(s).hidden, selector);
    await tell("needs");
    assert.equal(await inBar(".text"), "Your AI needs you: Sign in to Northwind");
    assert.equal(await inBar(".done"), "Done, continue");
    assert.deepEqual([await shown(".done"), await shown(".pause")], [true, false]);
    await tell("working", "read");
    assert.equal(
      await inBar(".text"),
      "Your AI needs you: Sign in to Northwind",
      "the AI reading the page leaves the step there",
    );
    const sentBefore = (await page.evaluate(() => globalThis.__sent)).length;
    await page.evaluate(() => globalThis.__root.querySelector(".done").click());
    assert.equal((await page.evaluate(() => globalThis.__sent)).length, sentBefore);
    const done = await page.evaluate(() =>
      globalThis.__root.querySelector(".done").getBoundingClientRect().toJSON(),
    );
    await page.mouse.click(done.x + done.width / 2, done.y + done.height / 2);
    assert.deepEqual((await page.evaluate(() => globalThis.__sent)).at(-1), {
      type: "ra-page-help-done",
    });
    await tell("helped");
    assert.equal(await inBar(".text"), "Thanks. Your AI will carry on.");
    assert.equal(await shown(".done"), false);
    await tell("helped");
    assert.equal(await inBar(".text"), "Thanks. Your AI will carry on.", "said once");
    await tell("needs");
    await tell("working", "click");
    assert.equal(await inBar(".text"), "Your AI is using this tab", "the AI moved on");
    assert.equal(await shown(".done"), false);

    // An upload the user approves first: Allow and Don't allow, and only a
    // real click on Don't allow counts.
    const upload = {
      needs: "Your AI wants to upload “cv.pdf” here",
      done: "Allow",
      deny: "Don't allow",
    };
    await tell("needs", undefined, upload);
    assert.equal(await inBar(".text"), "Your AI wants to upload “cv.pdf” here");
    assert.deepEqual([await inBar(".done"), await inBar(".deny")], ["Allow", "Don't allow"]);
    assert.deepEqual(
      [await shown(".done"), await shown(".deny"), await shown(".pause")],
      [true, true, false],
    );
    const beforeDeny = (await page.evaluate(() => globalThis.__sent)).length;
    await page.evaluate(() => globalThis.__root.querySelector(".deny").click());
    assert.equal((await page.evaluate(() => globalThis.__sent)).length, beforeDeny);
    const deny = await page.evaluate(() =>
      globalThis.__root.querySelector(".deny").getBoundingClientRect().toJSON(),
    );
    await page.mouse.click(deny.x + deny.width / 2, deny.y + deny.height / 2);
    assert.deepEqual((await page.evaluate(() => globalThis.__sent)).at(-1), {
      type: "ra-page-help-deny",
    });
    await tell("needs");
    assert.equal(await shown(".deny"), false, "an ordinary step has Done only");

    // A file the AI put in is outlined where it went, not where focus is.
    await page.locator("#title").focus();
    await page.evaluate(() => {
      globalThis.__remoteArcUploaded = document.querySelector("#description");
    });
    await tell("working", "upload", { tag: "Your AI added this file" });
    await page.waitForFunction(() => !globalThis.__root.querySelector(".outline").hidden);
    assert.equal(await inBar(".tag"), "Your AI added this file");
    const around = await page.evaluate(() =>
      globalThis.__root.querySelector(".outline").getBoundingClientRect().toJSON(),
    );
    const box = await page.locator("#description").boundingBox();
    assert.ok(Math.abs(around.x + 3 - box.x) < 1 && Math.abs(around.width - 6 - box.width) < 1);
    await page.close();
  }

  process.stdout.write(
    "PASS: RemoteArc Browser popup, approval page and page bar: levels, pause, stop all, needs-you, upload asks, site and window prompts, requests, settings, first run, Chinese, and trusted clicks only\n",
  );
} finally {
  await browser.close();
  server.close();
}
