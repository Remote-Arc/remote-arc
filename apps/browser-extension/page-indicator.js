// The bar RemoteArc Browser shows on a shared page while the AI works there,
// with Pause and Stop, and an outline on the field the AI is filling in or
// put a file into. When the AI asks the user to do a step (tab-help.js), the
// bar shows it with "Done, continue" and stays until it is done; an upload
// the user approves first shows Allow and Don't allow. The worker tells it what is
// happening; the page's own scripts cannot reach it, and only a real click on
// its buttons counts.
(() => {
  if (globalThis.__remoteArcIndicator) return;
  globalThis.__remoteArcIndicator = true;

  const HIDE_AFTER_MS = 8000;
  const THANKS_MS = 2500;
  const OUTLINE_MS = 2600;
  const LOGO = `<svg viewBox="0 0 64 64" width="18" height="18" fill="none" aria-hidden="true">
    <path d="M10 42C15 20 27 12 44 17C50 19 54 24 56 30" stroke="#7dd3fc" stroke-width="7" stroke-linecap="round"/>
    <path d="M54 42C49 29 42 24 32 24C22 24 15 31 10 42" stroke="#38bdf8" stroke-width="7" stroke-linecap="round" opacity=".78"/>
    <circle cx="10" cy="42" r="5" fill="#7dd3fc"/><circle cx="54" cy="42" r="5" fill="#38bdf8"/>
    <circle cx="32" cy="24" r="3.5" fill="#f0f9ff"/></svg>`;
  const STYLE = `
    :host { all: initial; }
    .pill { position: fixed; left: 50%; bottom: 22px; z-index: 2147483647; transform: translateX(-50%);
      display: flex; align-items: center; gap: 10px; height: 44px; padding: 0 6px 0 14px;
      box-sizing: border-box; border: 1px solid #323232; border-radius: 999px; background: #1a1a1a;
      color: #ededed; white-space: nowrap; box-shadow: 0 10px 30px rgb(0 0 0 / 28%), 0 2px 6px rgb(0 0 0 / 18%);
      font: 500 13px/1.2 Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif;
      font-feature-settings: "cv11", "ss01", "calt"; -webkit-font-smoothing: antialiased; }
    .pill[hidden], .outline[hidden], button[hidden] { display: none; }
    .rule { width: 1px; height: 20px; background: #323232; }
    button { height: 32px; padding: 0 12px; border: 0; border-radius: 999px; background: transparent;
      color: #ededed; font: inherit; font-size: 13px; font-weight: 550; cursor: pointer; }
    button:hover { background: #2c2c2c; }
    button:focus-visible { outline: 2px solid #7dd3fc; outline-offset: 2px; }
    .stop { color: #f87171; }
    .done { background: #ededed; color: #111111; }
    .done:hover { background: #ffffff; }
    .pill > svg, .rule, button { flex-shrink: 0; }
    .pill.needs { width: max-content; max-width: calc(100vw - 32px); height: auto; min-height: 44px;
      padding: 6px 6px 6px 14px; border-radius: 22px; }
    .pill.needs .text { max-width: 420px; min-width: 0; white-space: normal; overflow: hidden;
      display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; line-height: 1.35; }
    .outline { position: fixed; z-index: 2147483646; pointer-events: none; box-sizing: border-box;
      border: 1px solid #38bdf8; border-radius: 8px; box-shadow: 0 0 0 3px rgb(56 189 248 / 28%); }
    .tag { position: absolute; top: -11px; right: 10px; height: 20px; padding: 0 7px; border-radius: 5px;
      display: inline-flex; align-items: center; background: #38bdf8; color: #0b1220;
      font: 600 11px/1 Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif; }
    @media (prefers-reduced-motion: no-preference) {
      .pill { animation: rise 0.18s cubic-bezier(0.2, 0.7, 0.2, 1); }
      @keyframes rise { from { opacity: 0; transform: translate(-50%, 8px); } }
    }`;

  let host;
  let parts;
  let hideTimer;
  let outlineTimer;
  let target;
  let needs = false;

  function build() {
    host = document.createElement("remote-arc-indicator");
    const root = host.attachShadow({ mode: "closed" });
    root.innerHTML = `<style>${STYLE}</style>
      <div class="outline" hidden><span class="tag"></span></div>
      <div class="pill" role="status" hidden>${LOGO}<span class="text"></span><span class="rule"></span>
        <button class="deny" type="button" hidden></button><button class="done" type="button" hidden></button><button class="pause" type="button"></button><button class="stop" type="button"></button></div>`;
    parts = {
      pill: root.querySelector(".pill"),
      text: root.querySelector(".text"),
      done: root.querySelector(".done"),
      deny: root.querySelector(".deny"),
      pause: root.querySelector(".pause"),
      stop: root.querySelector(".stop"),
      outline: root.querySelector(".outline"),
      tag: root.querySelector(".tag"),
    };
    const ask = (type) => (event) => {
      if (!event.isTrusted) return;
      chrome.runtime.sendMessage({ type }).catch(() => undefined);
    };
    parts.pause.addEventListener("click", ask("ra-page-pause"));
    parts.stop.addEventListener("click", ask("ra-page-stop"));
    parts.done.addEventListener("click", ask("ra-page-help-done"));
    parts.deny.addEventListener("click", ask("ra-page-help-deny"));
  }

  function attach() {
    if (!host) build();
    if (!host.isConnected) (document.body || document.documentElement).appendChild(host);
  }

  function hideOutline() {
    target = null;
    if (parts) parts.outline.hidden = true;
  }

  function hideAll() {
    needs = false;
    clearTimeout(hideTimer);
    hideOutline();
    if (parts) parts.pill.hidden = true;
  }

  function place() {
    if (!target || !parts || parts.outline.hidden) return;
    if (!target.isConnected) return hideOutline();
    const box = target.getBoundingClientRect();
    Object.assign(parts.outline.style, {
      left: box.left - 3 + "px",
      top: box.top - 3 + "px",
      width: box.width + 6 + "px",
      height: box.height + 6 + "px",
    });
    requestAnimationFrame(place);
  }

  const FIELDS = "input, textarea, select, [contenteditable]:not([contenteditable='false'])";

  // The field the AI just filled is the one it focused; a file went into the
  // field page-files.js names, or the box a hidden one sits in.
  function outlineField(label, kind) {
    setTimeout(() => {
      const field = kind === "upload" ? globalThis.__remoteArcUploaded : document.activeElement;
      if (!label || !(kind === "upload" ? field?.isConnected : field?.matches?.(FIELDS))) return;
      target = field;
      parts.tag.textContent = label;
      parts.outline.hidden = false;
      place();
      clearTimeout(outlineTimer);
      outlineTimer = setTimeout(hideOutline, OUTLINE_MS);
    }, 160);
  }

  // The step the AI asked for, until the user or the AI ends it.
  function showNeeds(words) {
    attach();
    needs = true;
    clearTimeout(hideTimer);
    hideOutline();
    parts.pill.classList.add("needs");
    parts.text.textContent = words.needs;
    parts.text.title = words.needs;
    parts.done.textContent = words.done;
    parts.deny.textContent = words.deny;
    parts.stop.textContent = words.stop;
    parts.done.hidden = false;
    parts.deny.hidden = !words.deny;
    parts.pause.hidden = true;
    parts.pill.hidden = false;
  }

  function showThanks(words) {
    needs = false;
    parts.pill.classList.remove("needs");
    parts.text.textContent = words.thanks;
    parts.text.title = "";
    parts.done.hidden = true;
    parts.deny.hidden = true;
    clearTimeout(hideTimer);
    hideTimer = setTimeout(hideAll, THANKS_MS);
  }

  function show(state, kind, words) {
    if (state === "ended" || state === "resumed") return hideAll();
    if (state === "needs") return showNeeds(words);
    if (state === "helped") return needs ? showThanks(words) : undefined;
    // Reading the page, for example to see whether the step is done, leaves
    // the step on the bar.
    if (needs && state === "working" && kind === "read") return;
    attach();
    needs = false;
    parts.pill.classList.remove("needs");
    parts.text.title = "";
    parts.done.hidden = true;
    parts.deny.hidden = true;
    const paused = state === "paused";
    parts.text.textContent = paused ? words.paused : words.working;
    parts.pause.textContent = words.pause;
    parts.stop.textContent = words.stop;
    parts.pause.hidden = paused;
    parts.pill.hidden = false;
    clearTimeout(hideTimer);
    if (paused) return hideOutline();
    hideTimer = setTimeout(hideAll, HIDE_AFTER_MS);
    if (["fill", "form", "type", "select", "upload"].includes(kind)) outlineField(words.tag, kind);
  }

  chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
    if (message?.source !== "remote-arc-browser" || message.tool !== "ra_indicator") return false;
    const args = message.arguments || {};
    const words = args.words || {};
    try {
      show(String(args.state || ""), String(args.kind || ""), {
        working: String(words.working || ""),
        paused: String(words.paused || ""),
        pause: String(words.pause || ""),
        stop: String(words.stop || ""),
        tag: String(words.tag || ""),
        needs: String(words.needs || ""),
        done: String(words.done || ""),
        deny: String(words.deny || ""),
        thanks: String(words.thanks || ""),
      });
    } catch {
      // A page that blocks the bar still lets the AI work.
    }
    sendResponse({ ok: true });
    return false;
  });
})();
