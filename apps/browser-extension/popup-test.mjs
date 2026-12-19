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
  version: "0.5.0",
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
  { state = WORKING, language = "en-US", granted = true, answers = {} } = {},
) {
  const page = await browser.newPage({ viewport: { width: 380, height: 600 } });
  const errors = [];
  page.on("pageerror", (error) => errors.push(error));
  await page.route("https://icons.invalid/**", (route) => route.abort());
  await page.addInitScript(
    ({ state, language, granted, answers }) => {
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
        windows: { getCurrent: async () => ({ id: 7 }) },
        permissions: {
          async request({ origins }) {
            globalThis.__asked.push({ origins, gesture: navigator.userActivation.isActive });
            return granted;
          },
        },
        storage: { onChanged: { addListener: (listener) => changed.push(listener) } },
        i18n: { getUILanguage: () => language },
      };
    },
    { state, language, granted, answers },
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
    const codes = page.getByRole("switch", { name: "Let your AI fill one-time codes" });
    assert.equal(await codes.getAttribute("aria-checked"), "false");
    await codes.click();
    assert.equal((await lastSent(page, "set-allow-codes")).enabled, true);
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

  // First run, a browser page, and Chinese.
  {
    const first = await open("popup.html", { state: { connected: false, version: "0.5.0" } });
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
    await page.getByRole("button", { name: "Allow admin.shopify.com" }).click();
    assert.equal((await lastSent(page, "site-allowed")).origin, "https://admin.shopify.com");
    assert.deepEqual(await page.evaluate(() => globalThis.__asked), [
      { origins: ["https://admin.shopify.com/*"], gesture: true },
    ]);
    await page.close();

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
    const tell = (state, kind) =>
      page.evaluate(
        ({ state, kind }) => {
          const answers = [];
          const words = {
            working: "Your AI is using this tab",
            paused: "Your AI is paused on this tab",
            pause: "Pause",
            stop: "Stop all",
            tag: "Your AI is typing",
          };
          const message = {
            source: "remote-arc-browser",
            tool: "ra_indicator",
            arguments: { state, kind, words },
          };
          globalThis.__listeners[0](message, {}, (answer) => answers.push(answer));
          return answers;
        },
        { state, kind },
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
    await page.close();
  }

  process.stdout.write(
    "PASS: RemoteArc Browser popup, approval page and page bar: levels, pause, stop all, site and window prompts, requests, settings, first run, Chinese, and trusted clicks only\n",
  );
} finally {
  await browser.close();
  server.close();
}
