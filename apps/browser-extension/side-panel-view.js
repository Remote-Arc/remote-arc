import { language, say } from "./strings.js";
import { ICONS, accessLevel, escapeHtml, hostOf } from "./popup-view.js";
import { currentRun, describeStep } from "./tab-timeline.js";

// The side panel as HTML: the tab in front, what the AI is doing there, and
// every step it took on that tab. side-panel.js draws it and handles the
// clicks (each control has a data-action).

const LOGO = `<img src="remote-arc.svg" width="20" height="20" alt="" />`;

function clock(at, lang) {
  return new Intl.DateTimeFormat(lang === "zh" ? "zh-CN" : "en", {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(new Date(at));
}

// How long this run of work has gone on, while the AI works.
function elapsed(steps, now, lang) {
  const first = currentRun(steps)[0];
  if (!first) return "";
  const minutes = Math.floor((now - first.at) / 60000);
  return minutes < 1 ? say("panel.justNow", {}, lang) : say("panel.for", { minutes }, lang);
}

function header() {
  return `<header class="panel-bar brand">
    ${LOGO}<b>RemoteArc</b>
    <span class="grow"></span>
    <button class="icon-button" data-action="close" data-focus="close" aria-label="${escapeHtml(say("panel.close"))}">${ICONS.close}</button>
  </header>`;
}

function stopped() {
  return `<section class="card row-card" aria-label="${escapeHtml(say("stopped.title"))}">
    <span class="dot dot-held"></span>
    <div class="grow"><div class="line">${say("stopped.title")}</div><div class="sub">${say("stopped.note")}</div></div>
    <button class="btn btn-primary" data-action="resume-all" data-focus="resume-all">${say("stopped.resume")}</button>
  </section>`;
}

function notShared(state) {
  return `${state.hold?.all ? stopped() : ""}
  <section class="panel-empty">
    <div class="line">${say("panel.notShared")}</div>
    <p class="sub">${say("panel.notSharedNote")}</p>
  </section>`;
}

// The site, what the AI is doing on it now, and the controls.
function now(state, grant, steps, time, lang) {
  const tabId = grant.tabId;
  const site = hostOf(grant.url);
  const paused = state.hold?.tabs?.includes(tabId);
  const help = state.help?.[tabId];
  const working = !paused && !help && state.activity?.[tabId];
  const mark = working
    ? `<span class="pulse"><span></span><span></span></span>`
    : `<span class="dot ${paused || help ? "dot-held" : "dot-idle"}"></span>`;
  const title = paused
    ? say("panel.paused")
    : help
      ? say("help.title")
      : say(working ? "panel.working" : "panel.idle");
  const control = paused
    ? `<button class="btn btn-primary" data-action="resume-tab" data-focus="pause">${say("tab.resume")}</button>`
    : `<button class="btn btn-secondary" data-action="pause-tab" data-focus="pause">${say("tab.pause")}</button>`;
  return `<section class="panel-now" aria-label="${escapeHtml(site)}">
    <div class="panel-site">
      <span class="letter" aria-hidden="true">${escapeHtml(
        site
          .replace(/^www\./, "")
          .charAt(0)
          .toUpperCase(),
      )}</span>
      <div class="grow"><div class="line clip">${escapeHtml(site)}</div><div class="sub">${say(accessLevel(grant) === "act" ? "tabs.act" : "tabs.read")}</div></div>
    </div>
    <div class="panel-status">
      ${mark}<span class="grow line">${title}</span>
      ${working ? `<span class="sub">${elapsed(steps, time, lang)}</span>` : ""}
    </div>
    ${
      help
        ? `<div class="panel-help">
      <p class="sub">${escapeHtml(help.help)}</p>
      <button class="btn btn-primary" data-action="help-done" data-focus="help-done">${say("help.done")}</button>
    </div>`
        : ""
    }
    <div class="panel-actions">
      ${control}
      <button class="btn btn-danger" data-action="stop-all" data-focus="stop-all">${say("footer.stopAll")}</button>
    </div>
  </section>`;
}

function timeline(state, grant, steps, lang) {
  const working = state.activity?.[grant.tabId] && !state.hold?.tabs?.includes(grant.tabId);
  const items = steps
    .map((step, index) => {
      const { title, detail } = describeStep(step, lang);
      const latest = working && index === steps.length - 1;
      return `<li${latest ? ' class="latest" aria-current="step"' : ""}>
        <time datetime="${new Date(step.at).toISOString()}">${clock(step.at, lang)}</time>
        <span class="${latest ? "pulse" : "step-dot"}">${latest ? "<span></span><span></span>" : ""}</span>
        <div class="grow"><div class="step-title">${escapeHtml(title)}</div>${detail ? `<div class="sub step-detail">${escapeHtml(detail)}</div>` : ""}</div>
      </li>`;
    })
    .join("");
  return `<section class="panel-steps" aria-labelledby="steps-title">
    <h2 id="steps-title">${say("panel.steps")}</h2>
    ${items ? `<ol class="steps">${items}</ol>` : `<p class="sub">${say("panel.empty")}</p>`}
  </section>`;
}

// The whole panel for the tab in front of its window.
export function panelHtml(state, tab, steps = [], time = Date.now(), lang = language()) {
  const grant = (state.grants || []).find((item) => item.tabId === tab?.id);
  if (!grant) return header() + notShared(state);
  return `${header()}
  ${now(state, grant, steps, time, lang)}
  ${timeline(state, grant, steps, lang)}
  <footer class="panel-foot sub">${say("panel.local")}</footer>`;
}
