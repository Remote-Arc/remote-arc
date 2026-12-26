// The cloud service is the Dashboard, the website and the hosted service behind
// the AI clients, which reach production together from master. Its public
// history is one line on /releases: this number, with no dates and no list of
// changes. The Agent and the desktop apps keep their own versions, with notes,
// in CHANGELOG.md.
//
// Raise the second number once for each production release, in the last pull
// request that goes into it. A change to the product raises nothing by itself.
export const CLOUD_VERSION = "1.11";

/** The day /releases last changed for it, for the sitemap only: never shown. */
export const CLOUD_VERSION_DAY = "2026-12-27";
