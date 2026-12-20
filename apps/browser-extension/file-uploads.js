import { originOf } from "./origins.js";
import { askUpload, clearHelp } from "./tab-help.js";

// A file the AI puts into a file field on a shared tab (shared_tab_act
// action upload). The Relay reads it from the user's computer, from a folder
// the RemoteArc Agent there allows, into a short-lived link that only this
// extension sees. The worker reads the link, at most 25 MB, and hands the
// file to the page (page-files.js), which puts it in the field. Only on tabs
// with Click & fill. The user can turn uploads off, or approve each one: on
// the page's bar, in the popup, or on their phone and in the Dashboard (the
// Relay then says approved).

export const UPLOAD_MAX_BYTES = 25 * 1024 * 1024;
const NAME_MAX = 255;

// Uploads are on unless the user turned them off; asking first is opt-in.
export async function uploadSettings() {
  const { raUploads, raUploadAsk } = await chrome.storage.local.get(["raUploads", "raUploadAsk"]);
  return { on: raUploads !== false, ask: raUploadAsk === true };
}

export async function changeUploads(message) {
  if (typeof message.on === "boolean") await chrome.storage.local.set({ raUploads: message.on });
  if (typeof message.ask === "boolean")
    await chrome.storage.local.set({ raUploadAsk: message.ask });
  return { ok: true, uploads: await uploadSettings() };
}

const fileName = (file) =>
  String(file?.name ?? "")
    .replace(/[\\/\r\n\t]/g, " ")
    .trim()
    .slice(0, NAME_MAX);

// The field is still on the page and takes this file. Checked before the
// owner is asked or the file is read, so a stale ref spends neither.
async function checkField(tab, args, inject) {
  await inject(tab.id);
  const answer = await chrome.tabs.sendMessage(tab.id, {
    source: "remote-arc-browser",
    tool: "ra_act",
    arguments: {
      action: "upload",
      snapshot_id: args.snapshot_id,
      ref: args.ref,
      file: { name: fileName(args.file), type: String(args.file?.type || "") },
    },
  });
  if (answer?.error) throw new Error(answer.error);
}

// Before an upload reaches the page: uploads are on, the field takes the
// file, and an owner who approves each one has allowed this one. Returns what
// to tell the Relay instead of uploading, or null to go on. args.approved and
// args.answered come only from the Relay: it strips them from what the AI
// sends. The owner's Allow is bound to file.key, which the Relay makes for
// one caller and one file.
export async function uploadGate(tab, args, inject) {
  const answer = { ok: true, action: "upload", origin: originOf(tab.url || ""), tab_id: tab.id };
  if (args.answered) {
    await clearHelp(tab.id);
    return { ...answer, upload: "cleared" };
  }
  const settings = await uploadSettings();
  if (!settings.on)
    throw new Error(
      "UPLOADS_OFF: the user turned off uploads in RemoteArc Browser. Ask them to add the file themselves, or to turn uploads on in its settings.",
    );
  const name = fileName(args.file);
  if (!name) throw new Error("UPLOAD_FAILED: the file has no name.");
  await checkField(tab, args, inject);
  if (!settings.ask || args.approved === true) return null;
  const key = String(args.file?.key || name).slice(0, 128);
  const asked = await askUpload(tab.id, answer.origin, name, key);
  if (asked === "allowed") return null;
  return { ...answer, upload: asked === "declined" ? "declined" : "ask" };
}

// The link must be a RemoteArc file link on the server this browser is paired
// with; nothing else is ever fetched for an upload.
export function uploadLinkAllowed(url, relayUrl) {
  try {
    const link = new URL(String(url));
    const relay = new URL(String(relayUrl).replace(/^ws(s?):/, "http$1:"));
    return (
      link.origin === relay.origin &&
      /^\/file-resource\/[\w-]+$/.test(link.pathname) &&
      !link.search &&
      !link.hash &&
      !link.username &&
      !link.password
    );
  } catch {
    return false;
  }
}

function base64(bytes) {
  let binary = "";
  for (let at = 0; at < bytes.length; at += 0x8000)
    binary += String.fromCharCode(...bytes.subarray(at, at + 0x8000));
  return btoa(binary);
}

// Reads the file from its link, never more than it said it has, for the page.
export async function readUpload(file, relayUrl, fetchImpl = fetch) {
  const size = Number(file?.size);
  if (!uploadLinkAllowed(file?.url, relayUrl))
    throw new Error("UPLOAD_FAILED: the file link is not from RemoteArc. Nothing was uploaded.");
  if (!Number.isSafeInteger(size) || size < 1 || size > UPLOAD_MAX_BYTES)
    throw new Error("UPLOAD_SIZE_LIMIT: uploads are 1 byte to 25 MB. Nothing was uploaded.");
  const response = await fetchImpl(String(file.url), {
    credentials: "omit",
    cache: "no-store",
    redirect: "error",
  });
  if (!response.ok || !response.body)
    throw new Error(
      "UPLOAD_FAILED: the file could not be read from the computer (" +
        response.status +
        "). Check that the computer is online and the file is in one of its Trusted Locations.",
    );
  const bytes = new Uint8Array(size);
  let read = 0;
  const reader = response.body.getReader();
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    if (read + value.length > size) {
      await reader.cancel().catch(() => undefined);
      throw new Error("UPLOAD_FAILED: the file changed while it was read. Nothing was uploaded.");
    }
    bytes.set(value, read);
    read += value.length;
  }
  if (read !== size)
    throw new Error("UPLOAD_FAILED: the file changed while it was read. Nothing was uploaded.");
  return { name: fileName(file), type: String(file.type || ""), data: base64(bytes) };
}
