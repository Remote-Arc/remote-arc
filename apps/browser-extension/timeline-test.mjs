// The ball on a shared page, the side panel's timeline and the popup's way to
// both, in Chromium with Chrome's extension APIs stood in for: what the user
// sees in each state and what each control asks the worker to do.
// Run: node apps/browser-extension/timeline-test.mjs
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
const ARTICLE = `<!doctype html><html><body style="margin:0;height:1600px">
  <h1>Orders</h1><p>New purchase order</p></body></html>`;

const server = http.createServer((req, res) => {
  const name = new URL(req.url, "http://x").pathname.slice(1);
  if (name === "article.html")
    return res.writeHead(200, { "content-type": "text/html" }).end(ARTICLE);
  const file = path.join(here, name);
  if (!file.startsWith(here + path.sep) || !fs.existsSync(file)) return res.writeHead(404).end();
  res.writeHead(200, { "content-type": TYPES[path.extname(file)] || "text/plain" });
  fs.createReadStream(file).pipe(res);
});
await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
const base = `http://127.0.0.1:${server.address().port}/`;

const minute = 60000;
const now = Date.now();
const portal = {
  tabId: 41,
  title: "New order",
  url: "https://portal.northwind.example/orders/new",
  origin: "https://portal.northwind.example",
  mode: "site",
  permissions: ["read", "interact"],
};
const STEPS = [
  { kind: "open", place: "portal.northwind.example/orders", at: now - 2.5 * minute },
  { kind: "click", name: "New order", at: now - 2 * minute },
  { kind: "read", title: "New order", at: now - 2 * minute },
  { kind: "fill", name: "Supplier", value: "Northwind <b>Office</b>", at: now - minute },
  { kind: "fill", name: "Code", hidden: true, at: now - minute },
  { kind: "fill", name: "Address", value: "88 Caoxi North Road", at: now - 1000 },
];
const WORKING = {
  connected: true,
  version: "0.5.0",
  grants: [portal],
  hold: { all: false, tabs: [] },
  activity: { 41: { kind: "fill", at: now } },
  help: {},
  ball: { on: true, hidden: [], top: 0.35 },
};

const browser = await chromium.launch();

// An extension page with Chrome's APIs stood in for: every message it sends
// is kept, the worker answers with `state`, the tab in front is `tab`, and
// session storage holds the timeline.
async function open(
  file,
  { state = WORKING, tab = { id: 41 }, steps = STEPS, language = "en-US" },
) {
  const page = await browser.newPage({ viewport: { width: 380, height: 640 } });
  const errors = [];
  page.on("pageerror", (error) => errors.push(error));
  await page.addInitScript(
    ({ state, tab, steps, language }) => {
      const listeners = { storage: [], activated: [] };
      globalThis.__sent = [];
      globalThis.__state = state;
      globalThis.__tab = tab;
      globalThis.__session = { raTimeline: { 41: steps } };
      globalThis.__closed = false;
      globalThis.close = () => (globalThis.__closed = true);
      globalThis.__changed = () => listeners.storage.forEach((listener) => listener({}, "session"));
      globalThis.__activated = () => listeners.activated.forEach((listener) => listener({}));
      globalThis.chrome = {
        runtime: {
          async sendMessage(message) {
            globalThis.__sent.push(message);
            return message.type === "browser-state" ? globalThis.__state : { ok: true };
          },
        },
        tabs: {
          query: async () => [globalThis.__tab],
          onActivated: { addListener: (listener) => listeners.activated.push(listener) },
          onUpdated: { addListener() {} },
        },
        windows: { getCurrent: async () => ({ id: 7 }) },
        sidePanel: {
          async open(where) {
            globalThis.__sent.push({
              type: "sidePanel.open",
              ...where,
              gesture: navigator.userActivation.isActive,
            });
          },
        },
        storage: {
          local: { get: async () => ({}) },
          session: {
            get: async (key) =>
              key in globalThis.__session ? { [key]: globalThis.__session[key] } : {},
            set: async () => undefined,
          },
          onChanged: { addListener: (listener) => listeners.storage.push(listener) },
        },
        i18n: { getUILanguage: () => language },
      };
    },
    { state, tab, steps, language },
  );
  await page.goto(base + file);
  page.errors = errors;
  return page;
}

const sent = (page, type) =>
  page.evaluate((type) => globalThis.__sent.filter((message) => message.type === type), type);
const lastSent = async (page, type) => {
  await page.waitForFunction((type) => globalThis.__sent.some((m) => m.type === type), type);
  return (await sent(page, type)).at(-1);
};
const update = (page, change) =>
  page.evaluate((change) => {
    globalThis.__state = { ...globalThis.__state, ...change };
    globalThis.__changed();
  }, change);

try {
  // The side panel on a tab where the AI is at work.
  {
    const page = await open("side-panel.html", {});
    await page.getByText("Your AI is working").waitFor();
    await page.getByText("portal.northwind.example", { exact: true }).waitFor();
    await page.getByText("Click & fill").waitFor();
    await page.getByText("2 min").waitFor();
    const list = page.getByRole("list");
    assert.deepEqual(
      (await list.locator(".step-title").allInnerTexts()).map((text) => text.trim()),
      [
        "Opened a page",
        "Clicked “New order”",
        "Read the page",
        "Filled in “Supplier”",
        "Filled in “Code”",
        "Filled in “Address”",
      ],
    );
    assert.equal(
      await list.locator(".step-detail").nth(2).innerText(),
      "Northwind <b>Office</b>",
      "the page's words are shown as text",
    );
    await list.getByText("Value hidden").waitFor();
    assert.match(await list.locator("time").first().innerText(), /^\d\d:\d\d$/);
    assert.equal(
      await list.locator('[aria-current="step"] .step-title').innerText(),
      "Filled in “Address”",
      "the newest step is marked while the AI works",
    );

    // A new step arrives at the bottom and stays in sight.
    await page.evaluate(
      (at) => globalThis.__session.raTimeline[41].push({ kind: "click", name: "Place order", at }),
      Date.now(),
    );
    await update(page, {});
    await page.getByText("Clicked “Place order”").waitFor();
    assert.equal(await list.locator("li").count(), 7);
    assert.ok(await page.getByText("Clicked “Place order”").isVisible());

    await page.getByRole("button", { name: "Pause" }).click();
    assert.equal((await lastSent(page, "pause-tab")).tabId, 41);
    await update(page, { hold: { all: false, tabs: [41] } });
    await page.getByText("Paused on this tab").waitFor();
    assert.equal(await page.locator('[aria-current="step"]').count(), 0);
    await page.getByRole("button", { name: "Resume" }).click();
    assert.equal((await lastSent(page, "resume-tab")).tabId, 41);

    // The AI asked for a step: it is there in full, with Done.
    await update(page, {
      hold: { all: false, tabs: [] },
      help: { 41: { help: "Sign in with your work account, then press Done", done: false } },
    });
    await page.getByText("Your AI needs you").waitFor();
    await page.getByText("Sign in with your work account, then press Done").waitFor();
    await page.getByRole("button", { name: "Done, continue" }).click();
    assert.equal((await lastSent(page, "help-done")).tabId, 41);

    await page.getByRole("button", { name: "Stop all access" }).click();
    await lastSent(page, "stop-all");
    await page.getByRole("button", { name: "Close side panel" }).click();
    assert.equal(await page.evaluate(() => globalThis.__closed), true);

    // Another tab in front, not shared: the panel says how to share it.
    await page.evaluate(() => (globalThis.__tab = { id: 99 }));
    await update(page, { help: {} });
    await page.evaluate(() => globalThis.__activated());
    await page.getByText("This tab isn't shared with your AI").waitFor();
    await page.getByText("Share it from RemoteArc Browser in Chrome's toolbar.").waitFor();
    assert.deepEqual(page.errors, []);
    await page.close();
  }

  // Quiet, with nothing done yet, in Chinese.
  {
    const page = await open("side-panel.html", {
      state: { ...WORKING, activity: {} },
      steps: [],
      language: "zh-CN",
    });
    await page.getByText("AI 现在没有在操作").waitFor();
    await page.getByText("还没有操作。AI 在这个标签页上的每一步都会实时列在这里。").waitFor();
    await page.getByText("只保存在这台电脑上，关掉标签页就清空。").waitFor();
    assert.equal(await page.getByText("刚开始").count(), 0, "no time while the AI is quiet");
    assert.deepEqual(page.errors, []);
    await page.close();
  }

  // The popup opens the timeline for a shared tab, straight from the click.
  {
    const state = {
      ...WORKING,
      deviceName: "Chrome",
      activeTab: { id: 41, title: portal.title, url: portal.url },
      activeSite: { origin: portal.origin, allowed: true },
      activeGrant: portal,
      sites: [portal.origin],
      windowShare: { tabs: 0, sites: [] },
      requests: [],
    };
    const page = await open("popup.html", { state });
    await page.getByRole("button", { name: "Timeline" }).click();
    const opened = await lastSent(page, "sidePanel.open");
    assert.deepEqual(opened, { type: "sidePanel.open", windowId: 7, gesture: true });
    await page.waitForFunction(() => globalThis.__closed);
    await page.close();

    const unshared = await open("popup.html", {
      state: { ...state, activeGrant: null, grants: [] },
    });
    await unshared.getByText("Your AI can't see this tab.").waitFor();
    assert.equal(await unshared.getByRole("button", { name: "Timeline" }).count(), 0);
    await unshared.close();

    // Settings: the switch for the ball, and the sites it was hidden on.
    const settings = await open("popup.html", {
      state: { ...state, ball: { on: true, hidden: ["https://a.example", "https://b.example"] } },
    });
    await settings.getByRole("button", { name: "Sites and settings" }).click();
    const ball = settings.getByRole("switch", { name: "Show the RemoteArc button on shared tabs" });
    assert.equal(await ball.getAttribute("aria-checked"), "true");
    await ball.click();
    assert.deepEqual(await lastSent(settings, "ball-settings"), {
      type: "ball-settings",
      enabled: false,
    });
    await settings.getByText("Hidden on 2 sites").waitFor();
    await settings.getByRole("button", { name: "Show again" }).click();
    assert.deepEqual(await lastSent(settings, "ball-settings"), {
      type: "ball-settings",
      everywhere: true,
    });
    assert.deepEqual(settings.errors, []);
    await settings.close();
  }

  // The ball on a shared page: shown only when the worker says, follows the
  // AI, and only a real click, drag or × reaches the worker.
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
    await page.goto(base + "article.html");
    await page.addScriptTag({ url: "/page-ball.js" });
    await page.addScriptTag({ url: "/page-ball.js" });
    assert.equal(await page.evaluate(() => globalThis.__listeners.length), 1, "added once");
    const tell = (tool, args) =>
      page.evaluate(
        ({ tool, args }) => {
          const answers = [];
          globalThis.__listeners[0](
            { source: "remote-arc-browser", tool, arguments: args },
            {},
            (a) => answers.push(a),
          );
          return answers;
        },
        { tool, args },
      );
    const indicator = (state, kind = "") =>
      tell("ra_indicator", {
        state,
        kind,
        words: { needs: "Your AI needs you: Sign in", paused: "Your AI is paused on this tab" },
      });
    const ball = () =>
      page.evaluate(() => {
        const element = globalThis.__root?.querySelector(".ball");
        if (!element?.isConnected || element.hidden) return null;
        const box = element.getBoundingClientRect();
        return {
          state: ["idle", "working", "needs", "paused"].find((s) => element.classList.contains(s)),
          right: Math.round(box.right),
          middle: Math.round(box.top + box.height / 2),
          text: element.querySelector(".text").textContent,
          count: element.querySelector(".count").hidden
            ? ""
            : element.querySelector(".count").textContent,
          badge: !element.querySelector(".badge").hidden,
          label: element.querySelector(".face").getAttribute("aria-label"),
        };
      });
    const centre = (selector) =>
      page.evaluate((selector) => {
        const box = globalThis.__root.querySelector(selector).getBoundingClientRect();
        return { x: box.left + box.width / 2, y: box.top + box.height / 2 };
      }, selector);

    // The AI's work alone does not put it on the page.
    await indicator("working", "fill");
    assert.equal(await ball(), null);

    assert.deepEqual(
      await tell("ra_ball", {
        show: true,
        top: 0.35,
        words: {
          open: "Open the RemoteArc timeline",
          hide: "Hide on this site",
          idle: "Your AI can use this tab",
          step: "Step {n}",
        },
        step: { text: "Clicked “Place order”", count: 4 },
      }),
      [{ ok: true }],
    );
    assert.equal(
      await page.evaluate(() => globalThis.__mode),
      "closed",
      "the page cannot reach it",
    );
    let shown = await ball();
    assert.equal(shown.state, "working", "it shows that the AI just worked here");
    assert.equal(shown.right, 960, "on the right edge");
    assert.equal(shown.middle, 210);
    assert.equal(shown.label, "Open the RemoteArc timeline");

    // Hovering shows the last step and how many there were.
    const face = await centre(".face");
    await page.mouse.move(face.x, face.y);
    assert.equal(
      await page.evaluate(() => globalThis.__root.querySelector(".more").offsetWidth > 0),
      true,
    );
    shown = await ball();
    assert.deepEqual([shown.text, shown.count], ["Clicked “Place order”", "Step 4"]);
    await tell("ra_ball", {
      step: { text: "Filled in “Address”", count: 5 },
      words: { step: "Step {n}" },
    });
    assert.deepEqual(
      [(await ball()).text, (await ball()).count],
      ["Filled in “Address”", "Step 5"],
    );

    // Only a real click opens the timeline.
    await page.evaluate(() => globalThis.__root.querySelector(".face").click());
    assert.deepEqual(await page.evaluate(() => globalThis.__sent), []);
    await page.mouse.click(face.x, face.y);
    assert.deepEqual(await page.evaluate(() => globalThis.__sent), [{ type: "ra-ball-open" }]);

    // It follows the AI: working, waiting for the user, then quiet again.
    await page.mouse.move(400, 400);
    await indicator("working", "click");
    assert.equal((await ball()).state, "working");
    await indicator("needs");
    shown = await ball();
    assert.deepEqual(
      [shown.state, shown.badge, shown.text, shown.count],
      ["needs", true, "Your AI needs you: Sign in", ""],
    );
    await indicator("working", "read");
    assert.equal((await ball()).state, "needs", "reading the page leaves the step waiting");
    await indicator("helped");
    assert.equal((await ball()).state, "idle");

    // Dragging moves it and is not a click.
    const from = await centre(".face");
    await page.mouse.move(from.x, from.y);
    await page.mouse.down();
    await page.mouse.move(from.x, from.y - 60, { steps: 4 });
    await page.mouse.up();
    const moved = await lastSent(page, "ra-ball-move");
    assert.ok(Math.abs(moved.top - (from.y - 60) / 600) < 0.01, JSON.stringify(moved));
    assert.equal((await sent(page, "ra-ball-open")).length, 1, "a drag opens nothing");
    assert.ok(Math.abs((await ball()).middle - (from.y - 60)) <= 1);

    // × hides it on this site. It sits at the far end of the open ball,
    // away from the pointer that opened it.
    const atLogo = await centre(".face svg");
    await page.mouse.move(atLogo.x, atLogo.y);
    const hide = await centre(".hide");
    assert.ok(atLogo.x - hide.x > 100, "the logo stays under the pointer");
    await page.mouse.click(hide.x, hide.y);
    assert.deepEqual((await page.evaluate(() => globalThis.__sent)).at(-1), {
      type: "ra-ball-hide",
    });
    assert.equal(await ball(), null);

    // Shown again, then taken away when the tab is no longer shared.
    await tell("ra_ball", { show: true, top: 0.5, words: { idle: "Your AI can use this tab" } });
    assert.equal((await ball()).middle, 300);
    await indicator("ended");
    assert.equal(await ball(), null);
    await page.close();
  }

  process.stdout.write(
    "PASS: RemoteArc Browser timeline: side panel states and controls, the popup's way in, ball settings, and the page ball's states, drag, hide and trusted clicks only\n",
  );
} finally {
  await browser.close();
  server.close();
}
