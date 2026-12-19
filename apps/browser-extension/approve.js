import { originOf, patternOf } from "./origins.js";
import { language, say } from "./strings.js";

// One click to let the AI use a site: Chrome then shows its own permission
// prompt for that site, and RemoteArc Browser records it.
const status = document.querySelector("#status");
const allow = document.querySelector("#allow");
const deny = document.querySelector("#deny");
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
      await chrome.runtime.sendMessage({ type: "site-allowed", origin });
      tell(say("approve.done"));
      allow.disabled = true;
      deny.disabled = true;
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
