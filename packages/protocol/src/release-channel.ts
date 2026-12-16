// RemoteArc's releases as Node.js keeps its own, for the Agent and the desktop
// app, which share their versions:
// - Latest: the newest release, out as soon as it is published.
// - LTS: a release an admin promotes once it has run for a while without
//   serious problems. The newest LTS is the stable channel.
// - Archived: a release that is no longer supported. A computer running one
//   is asked to update whatever its channel.
// People follow the stable channel unless they choose latest in Settings >
// Devices, and are reminded to update only when their channel offers a newer
// release than the one they run. The Relay keeps each release's status, as
// admins mark it, and publishes the channels at RELEASE_CHANNELS_PATH.
import { isOlderRelease, newestFirst } from "./release-order.js";

/** Where the Relay publishes the channels, for the website and the desktop app. */
export const RELEASE_CHANNELS_PATH = "/api/downloads/release/channels.json";

export const RELEASE_CHANNELS = ["stable", "latest"] as const;
export type ReleaseChannel = (typeof RELEASE_CHANNELS)[number];

/** The channel of anyone who has not chosen one. */
export const DEFAULT_RELEASE_CHANNEL: ReleaseChannel = "stable";

export const isReleaseChannel = (value: unknown): value is ReleaseChannel =>
  (RELEASE_CHANNELS as readonly unknown[]).includes(value);

/** What an admin marks a release as; a release with neither is a plain release. */
export const RELEASE_STATUSES = ["lts", "archived"] as const;
export type ReleaseStatus = (typeof RELEASE_STATUSES)[number];

export const isReleaseStatus = (value: unknown): value is ReleaseStatus =>
  (RELEASE_STATUSES as readonly unknown[]).includes(value);

/** A plain published release, such as 0.9.3; never a release candidate. */
export const isStableVersion = (value: unknown): value is string =>
  typeof value === "string" && /^(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})$/.test(value);

export type MarkedRelease = { version: string; status: ReleaseStatus; note: string };

export type ReleaseChannels = {
  /** The newest release that is not archived. */
  latest: string;
  /** The newest LTS release; the latest one while none is marked. */
  stable: string;
  /** Every marked release up to `latest`, newest first. */
  releases: MarkedRelease[];
};

/**
 * The channels, from the newest published release and the releases an admin
 * marked. Marks on releases newer than `newest` (not published by this Relay)
 * are left out. A newest release that is archived, or a release candidate,
 * hands Latest to the newest LTS.
 */
export function releaseChannels(newest: string, marked: MarkedRelease[]): ReleaseChannels {
  const releases = marked
    .filter((release) => isStableVersion(release.version) && isReleaseStatus(release.status))
    .filter((release) => !isOlderRelease(newest, release.version))
    .sort((a, b) => newestFirst(a.version, b.version));
  const lts = releases.find((release) => release.status === "lts")?.version;
  const archived = releases.some(
    (release) => release.version === newest && release.status === "archived",
  );
  const latest = (archived || !isStableVersion(newest)) && lts ? lts : newest;
  return { latest, stable: lts ?? latest, releases };
}

/** How the page and the apps label a running release: null for a plain one. */
export function releaseStatusOf(
  channels: ReleaseChannels,
  version: string | null | undefined,
): "latest" | ReleaseStatus | null {
  const marked = channels.releases.find((release) => release.version === version)?.status;
  if (marked) return marked;
  return version && version === channels.latest ? "latest" : null;
}

/**
 * The release a computer running `running` is asked to update to on
 * `channel`, or null when it runs that release or a newer one, or its version
 * is unknown. A computer on an archived release is offered the newest release
 * when its channel has nothing newer; an archived release is never offered.
 */
export function updateTarget(
  channels: ReleaseChannels,
  channel: ReleaseChannel,
  running: string | null | undefined,
): string | null {
  const archived = (version: string | null | undefined) =>
    releaseStatusOf(channels, version) === "archived";
  let target = channel === "latest" ? channels.latest : channels.stable;
  if (archived(running) && !isOlderRelease(running, target)) target = channels.latest;
  if (archived(target)) return null;
  return isOlderRelease(running, target) ? target : null;
}

/** The Relay's published channels, or null when the answer is not one. */
export function parseReleaseChannels(value: unknown): ReleaseChannels | null {
  if (typeof value !== "object" || value === null) return null;
  const body = value as Partial<Record<keyof ReleaseChannels, unknown>>;
  if (!isStableVersion(body.latest) || !isStableVersion(body.stable)) return null;
  if (!Array.isArray(body.releases)) return null;
  const releases: MarkedRelease[] = [];
  for (const item of body.releases as unknown[]) {
    const release = (item ?? {}) as Partial<Record<keyof MarkedRelease, unknown>>;
    if (!isStableVersion(release.version) || !isReleaseStatus(release.status)) continue;
    releases.push({
      version: release.version,
      status: release.status,
      note: typeof release.note === "string" ? release.note : "",
    });
  }
  return { latest: body.latest, stable: body.stable, releases };
}
