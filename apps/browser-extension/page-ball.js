// The ball RemoteArc Browser keeps on the edge of a shared page: small while
// the AI is quiet, ringed in blue while it works, amber with a badge when it
// needs the user. Hovering shows what the AI did last; a click opens the
// side panel's timeline, × hides the ball on this site, and it can be dragged
// up or down. It opens to the left, so the logo stays under the pointer and
// × sits at the far end, away from it. The worker says when to show it (ra_ball) and follows the AI
// with the same messages as the bar (ra_indicator). The page's own scripts
// cannot reach it, and only real clicks count.
(() => {
  if (globalThis.__remoteArcBall) return;
  globalThis.__remoteArcBall = true;

  const QUIET_AFTER_MS = 8000;
  const LOGO = `<svg viewBox="0 0 64 64" fill="none" aria-hidden="true">
    <path d="M10 42C15 20 27 12 44 17C50 19 54 24 56 30" stroke="#7dd3fc" stroke-width="7" stroke-linecap="round"/>
    <path d="M54 42C49 29 42 24 32 24C22 24 15 31 10 42" stroke="#38bdf8" stroke-width="7" stroke-linecap="round" opacity=".78"/>
    <circle cx="10" cy="42" r="5" fill="#7dd3fc"/><circle cx="54" cy="42" r="5" fill="#38bdf8"/>
    <circle cx="32" cy="24" r="3.5" fill="#f0f9ff"/></svg>`;
  const CLOSE = `<svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor"
    stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M3 3l6 6M9 3l-6 6"/></svg>`;
  const STYLE = `
    :host { all: initial; }
    .ball { position: fixed; right: 0; z-index: 2147483646; transform: translateY(-50%);
      display: flex; align-items: center; height: 32px; box-sizing: border-box;
      border: 1px solid #323232; border-right: 0; border-radius: 16px 0 0 16px; background: #1a1a1a;
      color: #ededed; box-shadow: 0 6px 18px rgb(0 0 0 / 22%);
      font: 500 12px/1.2 Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif;
      font-feature-settings: "cv11", "ss01", "calt"; -webkit-font-smoothing: antialiased; }
    .ball[hidden], .badge[hidden], .count[hidden] { display: none; }
    button { margin: 0; border: 0; background: transparent; color: inherit; font: inherit; cursor: pointer; }
    button:focus-visible { outline: 2px solid #7dd3fc; outline-offset: 2px; }
    .face { display: flex; align-items: center; gap: 8px; height: 100%; padding: 0 5px 0 7px;
      border-radius: inherit; touch-action: none; user-select: none; }
    .face svg { width: 14px; height: 14px; flex-shrink: 0; opacity: 0.7; }
    .more, .hide { display: none; }
    .ball.working, .ball.needs { height: 40px; border-radius: 20px 0 0 20px; }
    .ball.working .face, .ball.needs .face { padding: 0 11px 0 15px; }
    .ball.working .face svg, .ball.needs .face svg { width: 18px; height: 18px; opacity: 1; }
    .ball.working { border-color: #38bdf8; }
    .ball.needs { border-color: #fbbf24; }
    .ball.open { height: 40px; border-radius: 20px 0 0 20px; }
    .ball.open:not(.needs) { border-color: #38bdf8; }
    .ball.open .face { padding: 0 11px 0 4px; }
    .ball.open .face svg { width: 16px; height: 16px; opacity: 1; }
    .ball.open .more { display: flex; align-items: center; gap: 8px; }
    .ball.open .hide { display: flex; }
    .text { max-width: 280px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .count { color: #a3a3a3; white-space: nowrap; }
    .hide { width: 28px; height: 28px; margin: 0 0 0 6px; padding: 0; border-radius: 6px;
      align-items: center; justify-content: center; color: #a3a3a3; flex-shrink: 0; }
    .hide:hover { background: #2c2c2c; color: #ededed; }
    .badge { position: absolute; left: -4px; top: -5px; min-width: 16px; height: 16px; padding: 0 4px;
      box-sizing: border-box; border-radius: 8px; background: #fbbf24; color: #1a1a1a;
      font-size: 10px; font-weight: 600; display: flex; align-items: center; justify-content: center; }
    @media (prefers-reduced-motion: no-preference) {
      .ball.working:not(.open) { animation: ring 1.8s cubic-bezier(0.2, 0.7, 0.2, 1) infinite; }
      @keyframes ring { from { box-shadow: 0 0 0 0 rgb(56 189 248 / 55%); }
        to { box-shadow: 0 0 0 10px rgb(56 189 248 / 0%); } }
    }`;

  let host;
  let parts;
  let shown = false;
  let state = "idle";
  let quietTimer;
  let top = 0.35;
  let words = { open: "", hide: "", idle: "", step: "" };
  let step = { text: "", count: 0 };
  let heldText = "";
  let drag = null;
  let dragged = false;

  const ask = (message) => chrome.runtime.sendMessage(message).catch(() => undefined);
  const clampTop = (value) => Math.min(0.85, Math.max(0.08, value));

  function build() {
    host = document.createElement("remote-arc-ball");
    const root = host.attachShadow({ mode: "closed" });
    root.innerHTML = `<style>${STYLE}</style>
      <div class="ball idle" hidden>
        <button class="hide" type="button">${CLOSE}</button>
        <button class="face" type="button"><span class="more"><span class="text"></span><span class="count"></span></span>${LOGO}</button>
        <span class="badge" aria-hidden="true" hidden>1</span>
      </div>`;
    parts = {
      ball: root.querySelector(".ball"),
      face: root.querySelector(".face"),
      text: root.querySelector(".text"),
      count: root.querySelector(".count"),
      hide: root.querySelector(".hide"),
      badge: root.querySelector(".badge"),
    };
    // Open while the pointer is on it or focus is in it. Moving focus from
    // the logo to × keeps it open, so the click on × lands.
    const reach = { pointer: false, focus: false };
    const open = (change) => (event) => {
      Object.assign(reach, change(event));
      parts.ball.classList.toggle("open", reach.pointer || reach.focus || Boolean(drag));
    };
    parts.ball.addEventListener(
      "pointerenter",
      open(() => ({ pointer: true })),
    );
    parts.ball.addEventListener(
      "pointerleave",
      open(() => ({ pointer: false })),
    );
    parts.ball.addEventListener(
      "focusin",
      open(() => ({ focus: true })),
    );
    parts.ball.addEventListener(
      "focusout",
      open((event) => ({ focus: parts.ball.contains(event.relatedTarget) })),
    );

    // Dragging moves the ball up or down; a drag is not a click.
    parts.face.addEventListener("pointerdown", (event) => {
      if (!event.isTrusted || event.button !== 0) return;
      const box = parts.ball.getBoundingClientRect();
      drag = { y: event.clientY, middle: box.top + box.height / 2 };
      dragged = false;
      parts.face.setPointerCapture?.(event.pointerId);
    });
    parts.face.addEventListener("pointermove", (event) => {
      if (!drag || !event.isTrusted) return;
      const moved = event.clientY - drag.y;
      if (!dragged && Math.abs(moved) < 5) return;
      dragged = true;
      top = clampTop((drag.middle + moved) / Math.max(1, innerHeight));
      parts.ball.style.top = top * 100 + "%";
    });
    const endDrag = () => {
      if (!drag) return;
      drag = null;
      if (dragged) ask({ type: "ra-ball-move", top });
    };
    parts.face.addEventListener("pointerup", endDrag);
    parts.face.addEventListener("pointercancel", endDrag);
    parts.face.addEventListener("click", (event) => {
      if (!event.isTrusted) return;
      if (dragged) {
        dragged = false;
        return;
      }
      ask({ type: "ra-ball-open" });
    });
    parts.hide.addEventListener("click", (event) => {
      if (!event.isTrusted) return;
      ask({ type: "ra-ball-hide" });
      remove();
    });
  }

  function remove() {
    shown = false;
    clearTimeout(quietTimer);
    host?.remove();
  }

  function render() {
    if (!shown) return;
    if (!host) build();
    if (!host.isConnected) (document.body || document.documentElement).appendChild(host);
    const { ball, face, text, count, hide, badge } = parts;
    ball.classList.remove("idle", "working", "needs", "paused");
    ball.classList.add(state);
    ball.style.top = top * 100 + "%";
    const held = state === "needs" || state === "paused";
    text.textContent = held ? heldText : step.text || words.idle;
    count.textContent = words.step.replace("{n}", String(step.count));
    count.hidden = held || !step.count;
    badge.hidden = state !== "needs";
    face.setAttribute("aria-label", words.open);
    face.title = text.textContent;
    hide.setAttribute("aria-label", words.hide);
    hide.title = words.hide;
    ball.hidden = false;
  }

  function become(next, text = "") {
    clearTimeout(quietTimer);
    state = next;
    heldText = text;
    if (next === "working")
      quietTimer = setTimeout(() => {
        state = "idle";
        render();
      }, QUIET_AFTER_MS);
    render();
  }

  // The bar's messages: the AI working, paused, waiting for the user, or no
  // longer on this tab.
  function follow(next, kind, text) {
    if (next === "ended") return remove();
    if (next === "needs") return become("needs", text.needs);
    if (next === "paused") return become("paused", text.paused);
    if (next === "helped" || next === "resumed")
      return state === "working" ? undefined : become("idle");
    if (next !== "working") return;
    // Reading the page to see whether the step is done leaves it waiting.
    if ((state === "needs" || state === "paused") && kind === "read") return;
    become("working");
  }

  function show(args) {
    if (args.show === false) return remove();
    if (args.step)
      step = { text: String(args.step.text || ""), count: Number(args.step.count) || 0 };
    if (args.show === true) {
      shown = true;
      const given = args.words || {};
      words = {
        open: String(given.open || ""),
        hide: String(given.hide || ""),
        idle: String(given.idle || ""),
        step: String(given.step || words.step),
      };
      if (Number.isFinite(args.top)) top = clampTop(args.top);
    } else if (args.words?.step) words.step = String(args.words.step);
    render();
  }

  chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
    if (message?.source !== "remote-arc-browser") return false;
    const args = message.arguments || {};
    try {
      if (message.tool === "ra_ball") {
        show(args);
        sendResponse({ ok: true });
      } else if (message.tool === "ra_indicator") {
        const text = args.words || {};
        follow(String(args.state || ""), String(args.kind || ""), {
          needs: String(text.needs || ""),
          paused: String(text.paused || ""),
        });
      }
    } catch {
      // A page that blocks the ball still lets the AI work.
    }
    return false;
  });
})();
