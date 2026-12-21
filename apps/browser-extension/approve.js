import { originOf, patternOf } from "./origins.js";
import { language, say } from "./strings.js";
import { requestFor } from "./site-requests.js";

// One click to let the AI use a site: Chrome then shows its own permission
// prompt for that site, and RemoteArc Browser records it.
const status = document.querySelector("#status");
const allow = document.querySelector("#allow");
const deny = document.querySelector("#deny");
const ends = document.querySelector("#ends");
const choices = [...document.querySelectorAll('input[name="duration"]')];
const origin = originOf(new URLSearchParams(location.search).get("origin") || "");
const site = origin ? new URL(origin).hostname : "";

function tell(text) {
  status.textContent = text;
  status.hidden = !text;
}

document.documentElement.lang = language() === "zh" ? "zh-CN" : "en";
for (const element of document.querySelectorAll("[data-say]"))
  element.textContent = say(element.dataset.say, { site: site || "?" });

if (!origin) {
  tell(say("approve.bad"));
  allow.disabled = true;
} else {
  document.querySelector("#site").textContent = site;
  document.title = site + " · RemoteArc";
}

// Who asked and what it was doing, when an AI asked. A page the person
// opened themselves (the right-click menu) has no request and shows neither.
const WHY = {
  open: "approve.whyOpen",
  navigate: "approve.whyNavigate",
  moved: "approve.whyMoved",
};
// Answering clears the request; what the page showed stays until it closes.
function showAsker(request) {
  const caller = request?.caller;
  if (!caller && !request?.purpose) return;
  document.querySelector("#asker").hidden = false;
  document.querySelector("#asker-who").textContent = caller?.name
    ? say("approve.askedBy", { name: caller.name })
    : say("approve.askedByUnnamed");
  document.querySelector("#asker-code").textContent = caller
    ? say("approve.code", { code: caller.code })
    : "";
  document.querySelector("#asker-code").hidden = !caller;
  const why = WHY[request.purpose];
  document.querySelector("#asker-why").textContent = why ? say(why, { site }) : "";
  document.querySelector("#asker-hint").textContent = caller ? say("approve.codeHint") : "";
}
// A newer request for the same site (another step, another AI) replaces it.
const refreshAsker = () => requestFor(origin).then(showAsker, () => undefined);
if (origin) {
  refreshAsker();
  chrome.storage.session?.onChanged?.addListener((changes) => {
    if (changes.raRequests) refreshAsker();
  });
}

// How long: 1 hour, until midnight or always. The page starts on the last
// choice, and the Allow button says what it will do.
const chosen = () => choices.find((choice) => choice.checked)?.value || "always";
const clock = new Intl.DateTimeFormat(document.documentElement.lang, {
  hour: "2-digit",
  minute: "2-digit",
});
function showChoice() {
  const duration = chosen();
  const label = { hour: "approve.allowHour", today: "approve.allowToday" }[duration];
  allow.textContent = say(label || "approve.allow", { site: site || "?" });
  ends.hidden = duration === "always";
  if (duration === "hour")
    ends.textContent = say("approve.endsAt", { time: clock.format(Date.now() + 3600000) });
  if (duration === "today") ends.textContent = say("approve.endsMidnight");
}
for (const choice of choices) choice.addEventListener("change", showChoice);
// A page opened for one hour (the right-click menu) starts there instead.
const asked = new URLSearchParams(location.search).get("duration");
chrome.storage.local.get("raSiteDuration").then(({ raSiteDuration }) => {
  const first =
    choices.find((choice) => choice.value === asked) ||
    choices.find((choice) => choice.value === raSiteDuration);
  if (first) first.checked = true;
  showChoice();
}, showChoice);

const closeSoon = (ms) => setTimeout(() => window.close(), ms);

allow.addEventListener("click", () => {
  if (!origin) return;
  // Called straight from the click, as Chrome requires for its prompt.
  chrome.permissions.request({ origins: [patternOf(origin)] }).then(
    async (granted) => {
      if (!granted) {
        tell(say("approve.denied"));
        return;
      }
      await chrome.runtime.sendMessage({ type: "site-allowed", origin, duration: chosen() });
      tell(say("approve.done"));
      allow.disabled = true;
      deny.disabled = true;
      for (const choice of choices) choice.disabled = true;
      closeSoon(1500);
    },
    (error) => tell(error instanceof Error ? error.message : String(error)),
  );
});

deny.addEventListener("click", async () => {
  if (origin) await chrome.runtime.sendMessage({ type: "dismiss-request", origin });
  tell(say("approve.denied"));
  allow.disabled = true;
  deny.disabled = true;
  closeSoon(800);
});
