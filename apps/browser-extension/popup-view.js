import { language, say } from "./strings.js";

// The popup's screens as HTML, drawn from the worker's state. popup.js puts
// them on the page and handles the clicks (each control has a data-action).

export function escapeHtml(value) {
  return String(value ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({
        "&": "&amp;",
        "<": "&lt;",
        ">": "&gt;",
        '"': "&quot;",
        "'": "&#39;",
      })[c],
  );
}

export function hostOf(value) {
  try {
    return new URL(value).hostname;
  } catch {
    return String(value || "");
  }
}

// How long a time-limited site has left: minutes in the last hour, then the
// time it ends.
export function timeLeft(until, now = Date.now(), lang = language()) {
  if (!until) return "";
  const minutes = Math.max(1, Math.ceil((until - now) / 60000));
  if (minutes <= 60) return say("site.left", { minutes }, lang);
  const end = new Date(until);
  if (end.getHours() === 0 && end.getMinutes() === 0) return say("site.untilMidnight", {}, lang);
  const time = new Intl.DateTimeFormat(lang === "zh" ? "zh-CN" : "en", {
    hour: "2-digit",
    minute: "2-digit",
  }).format(end);
  return say("site.until", { time }, lang);
}

const icon = (body, size = 16) =>
  `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;

export const ICONS = {
  settings: icon(
    '<path d="m10 3-.5 2.3-2 .9-2-.9L3 9l1.6 1.7v2.6L3 15l2.5 3.7 2-.9 2 .9L10 21h4l.5-2.3 2-.9 2 .9L21 15l-1.6-1.7v-2.6L21 9l-2.5-3.7-2 .9-2-.9L14 3Z"/><circle cx="12" cy="12" r="3"/>',
    18,
  ),
  back: icon('<path d="m15 6-6 6 6 6"/>', 18),
  close: icon('<path d="m6 6 12 12M18 6 6 18"/>'),
  next: icon('<path d="m9 6 6 6-6 6"/>', 14),
  external: icon('<path d="M6 18 18 6M6 6h12v12"/>', 12),
  globe: icon(
    '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.7 3.8 5.7 3.8 9s-1.3 6.3-3.8 9c-2.5-2.7-3.8-5.7-3.8-9S9.5 5.7 12 3Z"/>',
    15,
  ),
  eye: icon(
    '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>',
  ),
  lock: icon(
    '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  ),
  stop: icon('<rect x="6" y="6" width="12" height="12" rx="2"/>'),
  timeline: icon('<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>', 14),
};

// Icons that did not load are not asked for again while the popup is open.
const brokenIcons = new Set();
export const forgetIcon = (url) => brokenIcons.add(String(url || ""));

// A site's icon on a white tile, or a globe where there is none to show.
// Only secure addresses and inline images are loaded, without a referrer.
function tile(favIconUrl, large = false) {
  const size = large ? "tile tile-lg" : "tile";
  const url = favIconUrl || "";
  return /^(https:|data:image\/)/.test(url) && !brokenIcons.has(url)
    ? `<span class="${size}"><img src="${escapeHtml(url)}" alt="" referrerpolicy="no-referrer" data-favicon></span>`
    : `<span class="${size} tile-blank">${ICONS.globe}</span>`;
}

function switchHtml(on, action, label) {
  return `<button class="switch" role="switch" aria-checked="${on}" aria-label="${escapeHtml(label)}" data-action="${action}" data-focus="${action}"></button>`;
}

export function accessLevel(grant) {
  if (!grant) return "off";
  return grant.permissions?.includes("interact") ? "act" : "read";
}

function header(state, view) {
  if (view === "settings")
    return `<header class="bar">
      <button class="icon-button back" data-action="close-settings" data-focus="back" aria-label="${escapeHtml(say("nav.back"))}">${ICONS.back}</button>
      <h1>${say("settings.title")}</h1>
    </header>`;
  const link = state.connected
    ? `<span class="connection"><span class="dot dot-on"></span>${say("connection.on")}</span>
       <button class="icon-button settings" data-action="open-settings" data-focus="settings" aria-label="${escapeHtml(say("nav.settings"))}">${ICONS.settings}</button>`
    : `<span class="connection"><span class="dot dot-off"></span>${say("connection.off")}</span>`;
  return `<header class="bar brand">
    <img src="remote-arc.svg" width="24" height="24" alt="" />
    <b>RemoteArc</b><span class="product">${say("brand.product")}</span>
    <span class="grow"></span>${link}
  </header>`;
}

function welcome() {
  const point = (glyph, title, note) => `<li>
    <span class="point-icon">${glyph}</span>
    <div><div class="line">${title}</div><div class="sub">${note}</div></div>
  </li>`;
  return `<div class="welcome">
    <div class="welcome-copy">
      <h1>${say("welcome.title")}</h1>
      <p>${say("welcome.lead")}</p>
    </div>
    <ul class="points">
      ${point(ICONS.eye, say("welcome.choose"), say("welcome.chooseNote"))}
      ${point(ICONS.lock, say("welcome.secrets"), say("welcome.secretsNote"))}
      ${point(ICONS.stop, say("welcome.stop"), say("welcome.stopNote"))}
    </ul>
  </div>
  <div class="welcome-actions">
    <button class="btn btn-primary btn-lg" id="connect" data-action="connect" data-focus="connect">${say("welcome.connect")}</button>
    <p class="sub center">${say("welcome.connectNote")}</p>
  </div>`;
}

function stopped() {
  return `<section class="card row-card" aria-label="${escapeHtml(say("stopped.title"))}">
    <span class="dot dot-held"></span>
    <div class="grow"><div class="line">${say("stopped.title")}</div><div class="sub">${say("stopped.note")}</div></div>
    <button class="btn btn-primary" data-action="resume-all" data-focus="resume-all">${say("stopped.resume")}</button>
  </section>`;
}

function request(item, icons) {
  const site = hostOf(item.origin);
  return `<section class="card row-card" aria-label="${escapeHtml(say("request.title", { site }))}">
    ${tile(icons[site], true)}
    <div class="grow"><div class="line">${escapeHtml(say("request.title", { site }))}</div><div class="sub">${say("request.note")}</div></div>
    <button class="btn btn-primary" data-action="review-request" data-origin="${escapeHtml(item.origin)}" data-focus="review-${escapeHtml(site)}">${say("request.review")}</button>
  </section>`;
}

// A step the AI asked for on another tab: the user goes there to do it.
function helpElsewhere(tabId, step, icons) {
  const site = hostOf(step.origin);
  const title = say("help.elsewhere", { site });
  return `<section class="card row-card" aria-label="${escapeHtml(title)}">
    ${tile(icons[site], true)}
    <div class="grow"><div class="line">${escapeHtml(title)}</div><div class="sub clamp-2">${escapeHtml(step.help)}</div></div>
    <button class="btn btn-primary" data-action="go-to-tab" data-tab-id="${Number(tabId)}" data-focus="go-${Number(tabId)}">${say("help.go")}</button>
  </section>`;
}

// While the tab is shared this row is always there, with Pause or Resume in
// the same place, so the controls below never move as the AI works.
function activity(state, tabId) {
  if (tabId === undefined) return "";
  const row = (mark, title, note, button) => `<div class="activity">
    ${mark}
    <div class="grow"><div class="line clip">${title}</div><div class="sub clip">${note}</div></div>
    ${button}
  </div>`;
  if (state.hold?.tabs?.includes(tabId))
    return row(
      `<span class="dot dot-held"></span>`,
      say("tab.paused"),
      say("tab.pausedNote"),
      `<button class="btn btn-primary" data-action="resume-tab" data-tab-id="${tabId}" data-focus="pause">${say("tab.resume")}</button>`,
    );
  // The step the AI asked for, in full: the user has to do it. An upload
  // waits for Allow or Don't allow.
  const help = state.help?.[tabId];
  if (help?.upload)
    return `<div class="activity">
    <span class="dot dot-held"></span>
    <div class="grow"><div class="line">${say("help.uploadTitle")}</div><div class="sub clip">${escapeHtml(help.upload)}</div></div>
    <button class="btn btn-secondary" data-action="help-deny" data-tab-id="${tabId}" data-focus="deny">${say("help.deny")}</button>
    <button class="btn btn-primary" data-action="help-done" data-tab-id="${tabId}" data-focus="pause">${say("help.allow")}</button>
  </div>`;
  if (help)
    return `<div class="activity">
    <span class="dot dot-held"></span>
    <div class="grow"><div class="line">${say("help.title")}</div><div class="sub clamp-2">${escapeHtml(help.help)}</div></div>
    <button class="btn btn-primary" data-action="help-done" data-tab-id="${tabId}" data-focus="pause">${say("help.done")}</button>
  </div>`;
  const step = state.activity?.[tabId];
  const pause = `<button class="btn btn-secondary" data-action="pause-tab" data-tab-id="${tabId}" data-focus="pause">${say("tab.pause")}</button>`;
  if (!step)
    return row(`<span class="dot dot-idle"></span>`, say("tab.idle"), say("tab.idleNote"), pause);
  return row(
    `<span class="pulse"><span></span><span></span></span>`,
    say("tab.working"),
    say("doing." + step.kind),
    pause,
  );
}

function thisTab(state) {
  const tab = state.activeTab;
  if (!state.activeSite)
    return `<section class="card" aria-label="${escapeHtml(say("tab.unsupported"))}">
      <div class="tab-head">${tile("", true)}
        <div class="grow"><div class="title">${say("tab.unsupported")}</div><div class="sub">${say("tab.unsupportedNote")}</div></div>
      </div>
    </section>`;
  const site = hostOf(state.activeSite.origin);
  const grant = state.activeGrant;
  const level = accessLevel(grant);
  const levels = ["off", "read", "act"]
    .map(
      (id) =>
        `<button role="radio" aria-checked="${id === level}" tabindex="${id === level ? 0 : -1}" data-action="set-access" data-level="${id}" data-focus="level-${id}">${say("level." + id)}</button>`,
    )
    .join("");
  const allowed = Boolean(state.activeSite.allowed);
  // What the AI did on a shared tab, in Chrome's side panel.
  const timeline = grant
    ? `<button class="btn-quiet timeline" data-action="open-panel" data-focus="open-panel" title="${escapeHtml(say("tab.timelineLabel"))}">${ICONS.timeline}${say("tab.timeline")}</button>`
    : "";
  return `<section class="card" aria-label="${escapeHtml(tab?.title || site)}">
    <div class="tab-head">${tile(tab?.favIconUrl, true)}
      <div class="grow"><div class="title">${escapeHtml(tab?.title || site)}</div><div class="sub">${escapeHtml(site)}</div></div>
      ${timeline}
    </div>
    ${activity(state, grant?.tabId)}
    <div class="access">
      <div class="levels" role="radiogroup" aria-label="${escapeHtml(say("tab.access"))}">${levels}</div>
      <p class="sub">${say("level." + level + "Note")}</p>
    </div>
    <div class="site-row">
      <div class="grow"><div class="line">${escapeHtml(say("site.allow", { site }))}</div><div class="sub">${allowed && state.activeSite.until ? timeLeft(state.activeSite.until) : say(allowed ? "site.allowedNote" : "site.askNote")}</div></div>
      ${switchHtml(allowed, "toggle-site", say("site.allow", { site }))}
    </div>
  </section>`;
}

function tabRow(state, grant) {
  const site = hostOf(grant.url);
  const title = grant.title || site;
  const paused = state.hold?.tabs?.includes(grant.tabId);
  const working = !paused && state.activity?.[grant.tabId];
  const label = paused
    ? `<span class="held">${say("tabs.paused")}</span>`
    : state.help?.[grant.tabId]
      ? `<span class="held">${say("tabs.needs")}</span>`
      : working
        ? `<span class="live">${say("tabs.working")}</span>`
        : say(accessLevel(grant) === "act" ? "tabs.act" : "tabs.read");
  return `<div class="row">
    ${tile(grant.favIconUrl)}
    <div class="grow"><div class="line clip">${escapeHtml(title)}</div><div class="sub clip">${escapeHtml(site)} · ${label}</div></div>
    <button class="icon-button" data-action="revoke-tab" data-tab-id="${grant.tabId}" data-focus="revoke-${grant.tabId}" aria-label="${escapeHtml(say("tabs.stop", { title }))}">${ICONS.close}</button>
  </div>`;
}

function tabs(state) {
  const grants = state.grants || [];
  const share = state.windowShare?.tabs
    ? `<button class="btn-quiet" id="share-window" data-action="share-window" data-focus="share-window">${say("tabs.shareWindow")}</button>`
    : "";
  const rows = grants.map((grant) => tabRow(state, grant)).join("");
  return `<section class="tabs" aria-labelledby="tabs-title">
    <div class="section-head"><h2 id="tabs-title">${say("tabs.title")}</h2><span class="count">${grants.length}</span><span class="grow"></span>${share}</div>
    ${rows ? `<div class="group">${rows}</div>` : `<p class="sub empty">${say("tabs.empty")}</p>`}
  </section>`;
}

// Sites the AI asks for come after this tab's card: they arrive while the
// user may be choosing, and must not move what is under the pointer.
function main(state, icons) {
  return `${state.hold?.all ? stopped() : ""}
  ${thisTab(state)}
  ${Object.entries(state.help || {})
    .filter(([tabId]) => Number(tabId) !== state.activeGrant?.tabId)
    .slice(0, 2)
    .map(([tabId, step]) => helpElsewhere(tabId, step, icons))
    .join("")}
  ${(state.requests || [])
    .slice(0, 2)
    .map((item) => request(item, icons))
    .join("")}
  ${tabs(state)}
  <footer class="foot">
    <button class="btn-quiet sites-link" data-action="open-settings" data-focus="sites-link">${say("footer.sites")}<span class="count">${(state.sites || []).length}</span>${ICONS.next}</button>
    <span class="grow"></span>
    ${state.hold?.all ? "" : `<button class="btn btn-danger" data-action="stop-all" data-focus="stop-all">${say("footer.stopAll")}</button>`}
  </footer>`;
}

function settings(state, icons) {
  const sites = state.sites || [];
  const rows = sites
    .map((origin) => {
      const site = hostOf(origin);
      const until = state.siteUntil?.[origin];
      const extend = until
        ? `<button class="btn btn-secondary" data-action="extend-site" data-origin="${escapeHtml(origin)}" data-focus="extend-${escapeHtml(site)}" aria-label="${escapeHtml(say("settings.extendLabel", { site }))}">${say("settings.extend")}</button>`
        : "";
      return `<div class="row">${tile(icons[site])}<div class="grow"><div class="line clip">${escapeHtml(site)}</div>${until ? `<div class="sub live">${timeLeft(until)}</div>` : ""}</div>${extend}
        <button class="icon-button" data-action="remove-site" data-origin="${escapeHtml(origin)}" data-focus="remove-${escapeHtml(site)}" aria-label="${escapeHtml(say("settings.remove", { site }))}">${ICONS.close}</button></div>`;
    })
    .join("");
  return `<section class="stack" aria-labelledby="sites-title">
    <div class="section-head"><h2 id="sites-title">${say("settings.sites")}</h2><span class="count">${sites.length}</span></div>
    ${rows ? `<div class="group">${rows}</div>` : `<p class="sub empty">${say("settings.noSites")}</p>`}
    <p class="sub">${say("settings.sitesNote")}</p>
  </section>
  <section class="stack" aria-labelledby="uploads-title">
    <h2 id="uploads-title">${say("settings.uploads")}</h2>
    <div class="group">
      <div class="setting">
        <div class="grow"><div class="line">${say("settings.uploadsSwitch")}</div><div class="sub">${say("settings.uploadsNote")}</div></div>
        ${switchHtml(state.uploads?.on !== false, "toggle-uploads", say("settings.uploadsSwitch"))}
      </div>
      <div class="setting">
        <div class="grow"><div class="line">${say("settings.uploadsAsk")}</div><div class="sub">${say("settings.uploadsAskNote")}</div></div>
        ${switchHtml(Boolean(state.uploads?.ask), "toggle-upload-ask", say("settings.uploadsAsk"))}
      </div>
    </div>
    <p class="sub">${say("settings.uploadsFrom")}</p>
    <a class="text-link" href="https://agent.remotearc.app/dashboard/connect/devices" target="_blank" rel="noreferrer">${say("settings.uploadsManage")}${ICONS.external}</a>
  </section>
  <section class="stack" aria-labelledby="codes-title">
    <h2 id="codes-title">${say("settings.codes")}</h2>
    <div class="group padded">
      <div class="grow"><div class="line">${say("settings.codesSwitch")}</div><div class="sub">${say("settings.codesNote")}</div></div>
      ${switchHtml(Boolean(state.allowCodes), "toggle-codes", say("settings.codesSwitch"))}
    </div>
  </section>
  <section class="stack" aria-labelledby="ball-title">
    <h2 id="ball-title">${say("settings.ball")}</h2>
    <div class="group padded">
      <div class="grow"><div class="line">${say("settings.ballSwitch")}</div><div class="sub">${say("settings.ballNote")}</div></div>
      ${switchHtml(state.ball?.on !== false, "toggle-ball", say("settings.ballSwitch"))}
    </div>
    ${
      state.ball?.hidden?.length
        ? `<div class="hidden-sites"><span class="sub">${say("settings.ballHidden", { count: state.ball.hidden.length })}</span>
      <button class="btn-quiet" data-action="show-ball" data-focus="show-ball">${say("settings.ballShow")}</button></div>`
        : ""
    }
  </section>
  <section class="stack" aria-labelledby="browser-title">
    <h2 id="browser-title">${say("settings.browser")}</h2>
    <div class="group padded">
      <div class="grow"><div class="line clip">${escapeHtml(state.deviceName || "Chrome")}</div><div class="sub with-dot"><span class="dot dot-on"></span>${say("settings.connected")}</div></div>
      <button class="btn btn-secondary" data-action="disconnect" data-focus="disconnect">${say("settings.disconnect")}</button>
    </div>
  </section>
  <footer class="foot sub">
    <span>${escapeHtml(say("settings.version", { version: state.version || "" }))}</span>
    <span class="grow"></span>
    <a class="quiet-link" href="https://remotearc.app/privacy" target="_blank" rel="noreferrer">${say("settings.privacy")}${ICONS.external}</a>
  </footer>`;
}

// Site icons the popup already knows, from the open tabs, by host name.
function knownIcons(state) {
  const icons = {};
  for (const tab of [state.activeTab, ...(state.grants || [])])
    if (tab?.favIconUrl && tab.url) icons[hostOf(tab.url)] ||= tab.favIconUrl;
  return icons;
}

// The whole popup for a state: the first run, the main screen or settings.
export function popupHtml(state, view) {
  if (!state.connected) return header(state, "main") + welcome();
  const icons = knownIcons(state);
  if (view === "settings") return header(state, view) + settings(state, icons);
  return header(state, view) + main(state, icons);
}
