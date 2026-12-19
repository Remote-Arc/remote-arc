// Final submits the AI sent from this browser, by idempotency key and by
// form, kept in local storage so a submit is never sent twice.

export async function ledger() {
  const { raSubmits } = await chrome.storage.local.get("raSubmits");
  return raSubmits || {};
}

export async function saveLedger(entries) {
  const weekAgo = Date.now() - 7 * 24 * 3600 * 1000;
  for (const [key, entry] of Object.entries(entries)) {
    // Expire settled page metadata, never the used-key tombstone or an
    // unresolved action. Resuming an old task must not send it a second time.
    if (entry.at < weekAgo && ["succeeded", "failed"].includes(entry.status)) {
      entries[key] = { at: entry.at, status: entry.status };
    }
  }
  await chrome.storage.local.set({ raSubmits: entries });
}

export const KEY_PATTERN = /^[A-Za-z0-9_.:-]{1,120}$/;

// WebSocket calls can arrive together, including calls for different tabs.
// Reserve and settle the shared ledger serially so storage read/modify/write
// cannot admit the same key or target twice or overwrite another reservation.
let ledgerUpdates = Promise.resolve();
export function withLedgerLock(operation) {
  const next = ledgerUpdates.then(operation);
  ledgerUpdates = next.catch(() => undefined);
  return next;
}
