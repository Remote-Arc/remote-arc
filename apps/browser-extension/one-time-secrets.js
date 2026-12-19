import { originOf } from "./origins.js";

// A value the user typed into Remote Arc for one fill. The browser encrypts it
// to a key made here for that request (P-256, HKDF-SHA-256, AES-256-GCM), so
// the Relay forwards only ciphertext. It lives in session storage (memory,
// out of reach of web pages and content scripts), is bound to one site, is
// filled once, and expires after 10 minutes.
const SECRET_HANDLE = /^sec_[a-z2-7]{24}$/;
const SECRET_LIFETIME_MS = 10 * 60 * 1000;
const subtle = globalThis.crypto.subtle;
const encoder = new TextEncoder();
const fromB64 = (text) => {
  const binary = atob(String(text).replace(/-/g, "+").replace(/_/g, "/"));
  return Uint8Array.from(binary, (c) => c.charCodeAt(0));
};
const toB64 = (bytes) =>
  btoa(String.fromCharCode(...new Uint8Array(bytes)))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");

let secretUpdates = Promise.resolve();
function withSecrets(change) {
  const next = secretUpdates.then(async () => {
    const { raSecrets } = await chrome.storage.session.get("raSecrets");
    const items = raSecrets || {};
    const now = Date.now();
    for (const [handle, item] of Object.entries(items))
      if (!(item.expires > now)) delete items[handle];
    // Saved even when the change fails: a key used in a failed delivery is
    // gone, so the same request cannot be tried again.
    try {
      return await change(items, now);
    } finally {
      await chrome.storage.session.set({ raSecrets: items });
    }
  });
  secretUpdates = next.catch(() => undefined);
  return next;
}

async function secretKey(privateKey, publicKey, handle) {
  const bits = await subtle.deriveBits({ name: "ECDH", public: publicKey }, privateKey, 256);
  const ikm = await subtle.importKey("raw", bits, "HKDF", false, ["deriveKey"]);
  return subtle.deriveKey(
    {
      name: "HKDF",
      hash: "SHA-256",
      salt: new Uint8Array(),
      info: encoder.encode("remote-arc one-time secret v1 " + handle),
    },
    ikm,
    { name: "AES-GCM", length: 256 },
    false,
    ["decrypt"],
  );
}

export async function prepareSecret(args) {
  const handle = String(args.handle || "");
  const site = originOf(String(args.site || ""));
  if (!SECRET_HANDLE.test(handle) || !site)
    throw new Error("A one-time secret needs a handle and the site it is for.");
  const pair = await subtle.generateKey({ name: "ECDH", namedCurve: "P-256" }, true, [
    "deriveBits",
  ]);
  const privateJwk = await subtle.exportKey("jwk", pair.privateKey);
  const publicKey = toB64(await subtle.exportKey("raw", pair.publicKey));
  await withSecrets((items, now) => {
    if (items[handle])
      throw new Error("SECRET_EXISTS: this handle was already prepared in this browser.");
    items[handle] = { site, key: privateJwk, expires: now + SECRET_LIFETIME_MS };
  });
  return { handle, public_key: publicKey };
}

export async function deliverSecret(args) {
  const handle = String(args.handle || "");
  return withSecrets(async (items, now) => {
    const item = items[handle];
    if (!item?.key)
      throw new Error(
        "SECRET_NOT_FOUND: this request expired or was already used in this browser. Ask the user to start a new one.",
      );
    const jwk = item.key;
    delete item.key;
    try {
      const privateKey = await subtle.importKey(
        "jwk",
        jwk,
        { name: "ECDH", namedCurve: "P-256" },
        false,
        ["deriveBits"],
      );
      const epk = await subtle.importKey(
        "raw",
        fromB64(args.epk),
        { name: "ECDH", namedCurve: "P-256" },
        false,
        [],
      );
      const key = await secretKey(privateKey, epk, handle);
      const plain = await subtle.decrypt(
        { name: "AES-GCM", iv: fromB64(args.iv), additionalData: encoder.encode(handle) },
        key,
        fromB64(args.ciphertext),
      );
      const value = new TextDecoder().decode(plain);
      if (!value) throw new Error("empty");
      Object.assign(item, { value, expires: now + SECRET_LIFETIME_MS });
    } catch {
      delete items[handle];
      throw new Error(
        "SECRET_UNREADABLE: the encrypted secret could not be opened in this browser. Ask the user to enter it again.",
      );
    }
    return { handle, delivered: true };
  });
}

// The value, for a fill on its own site. It is removed only once the fill
// succeeds, so a stale ref can be fixed and retried.
export async function peekSecret(handle, url) {
  return withSecrets((items) => {
    const item = items[handle];
    if (!item)
      throw new Error(
        "SECRET_NOT_FOUND: no secret " +
          handle +
          " is waiting in this browser. It is used once and expires after 10 minutes; ask the user again with request_secret.",
      );
    if (item.value === undefined)
      throw new Error("SECRET_PENDING: the user has not entered " + handle + " yet.");
    if (originOf(url || "") !== item.site)
      throw new Error(
        "SECRET_WRONG_SITE: " +
          handle +
          " may be filled only on " +
          item.site +
          ". Open that site in this tab first.",
      );
    return item.value;
  });
}

export const spendSecret = (handle) =>
  withSecrets((items) => {
    delete items[handle];
  });
