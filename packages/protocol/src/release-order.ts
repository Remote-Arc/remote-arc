// How RemoteArc releases compare, shared by the Relay (which computers run an
// older Agent) and the desktop app (whether a newer app is out).

type Release = [number, number, number, number, number];

/** Stable releases rank above their alpha, beta and rc builds. Null when unparsable. */
function parseRelease(value: string | null | undefined): Release | null {
  const match = String(value || "")
    .trim()
    .match(/^(\d+)\.(\d+)\.(\d+)(?:-(alpha|beta|rc)\.(\d+))?$/);
  if (!match) return null;
  const stage = { alpha: 0, beta: 1, rc: 2 }[match[4] as "alpha"] ?? 3;
  return [Number(match[1]), Number(match[2]), Number(match[3]), stage, Number(match[5] || 0)];
}

/** Whether `running` is an older release than `target`; false when either is unparsable. */
export function isOlderRelease(running: string | null | undefined, target: string) {
  const a = parseRelease(running),
    b = parseRelease(target);
  if (!a || !b) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return a[i]! < b[i]!;
  return false;
}

/** Sorts versions newest first; unparsable ones keep their order. */
export const newestFirst = (a: string, b: string) =>
  isOlderRelease(a, b) ? 1 : isOlderRelease(b, a) ? -1 : 0;
