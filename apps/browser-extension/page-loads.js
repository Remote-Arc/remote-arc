// Waiting for a tab's page: until it has loaded, or for a load an action
// starts. The worker then waits for the page to stop changing (settle in
// service-worker.js).

export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

export async function waitComplete(tabId, limitMs = 15000) {
  const until = Date.now() + limitMs;
  while (Date.now() < until) {
    const tab = await chrome.tabs.get(tabId).catch(() => null);
    if (!tab) return false;
    if (tab.status === "complete") return true;
    await sleep(60);
  }
  return false;
}

// Watches for a page load that an action starts.
export function watchLoad(tabId) {
  let started = false;
  const listener = (id, info) => {
    if (id === tabId && (info.status === "loading" || info.url)) started = true;
  };
  chrome.tabs.onUpdated.addListener(listener);
  return {
    async started(windowMs) {
      const until = Date.now() + windowMs;
      while (!started && Date.now() < until) await sleep(30);
      return started;
    },
    stop() {
      chrome.tabs.onUpdated.removeListener(listener);
    },
  };
}
