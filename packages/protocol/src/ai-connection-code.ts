// A short code that tells a person's AI connections apart before they name
// them. Relay gives the AI the same code it shows beside the connection in the
// Dashboard and the phone app, so asking the AI "which connection are you?"
// points at one row. It is derived from the grant id, so nothing is stored,
// and it is only a label: it grants nothing and reveals nothing about the id.

// No 0/O, 1/I/L: the code is read off one screen and compared with another.
const ALPHABET = "23456789ABCDEFGHJKMNPQRSTUVWXYZ";
const LENGTH = 4;

/** "7F3K": the same four characters for the same connection, everywhere. */
export function connectionCode(grantId: string) {
  // FNV-1a, 32-bit: synchronous, so the UI and Relay compute it the same way.
  let hash = 0x811c9dc5;
  for (let index = 0; index < grantId.length; index++) {
    hash ^= grantId.charCodeAt(index);
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  let code = "";
  for (let index = 0; index < LENGTH; index++) {
    code += ALPHABET[hash % ALPHABET.length];
    hash = Math.floor(hash / ALPHABET.length);
  }
  return code;
}
