import { say } from "./strings.js";

// How this browser introduces itself to RemoteArc. Every browser used to pair
// as "Chrome Browser", so two of them on one account looked the same to the
// person and to their AI. The name now says which browser on which system
// ("Chrome on Mac"); the person can change it on the pairing page, and later
// in the Dashboard. A browser cannot read its computer's name, so the
// hostname stays the same for every browser and tells nothing apart.

const SYSTEMS = { mac: "Mac", win: "Windows", linux: "Linux", cros: "ChromeOS" };
// Chromium browsers name themselves in navigator.userAgentData; Chrome last,
// since the others list "Chromium" and some list "Google Chrome" as well.
const BROWSERS = [
  ["Microsoft Edge", "Edge"],
  ["Brave", "Brave"],
  ["Opera", "Opera"],
  ["Vivaldi", "Vivaldi"],
  ["Google Chrome", "Chrome"],
];

/** "Edge", "Brave", or "Chrome" when the browser does not say. */
export function browserBrand(nav = globalThis.navigator) {
  const brands = (nav?.userAgentData?.brands || []).map((item) => String(item?.brand || ""));
  return BROWSERS.find(([brand]) => brands.includes(brand))?.[1] || "Chrome";
}

/** "Chrome on Mac" in the browser's language, or the browser alone when the system is unknown. */
export async function defaultDeviceName(runtime = globalThis.chrome?.runtime, nav) {
  const info = await Promise.resolve(runtime?.getPlatformInfo?.()).catch(() => null);
  const browser = browserBrand(nav);
  const system = SYSTEMS[info?.os];
  return system ? say("device.nameOn", { browser, system }) : browser;
}

/** What pairing and every connection report about this browser. */
export const BROWSER_DEVICE = { platform: "browser", arch: "chrome", hostname: "chrome-extension" };

/** The first message on each connection to RemoteArc. */
export function helloFor(creds, version, tools, capabilities) {
  return {
    type: "hello",
    device: {
      id: creds.deviceId,
      name: creds.deviceName || "RemoteArc Browser",
      ...BROWSER_DEVICE,
      agentVersion: "browser-" + version,
    },
    tools,
    capabilities,
  };
}
