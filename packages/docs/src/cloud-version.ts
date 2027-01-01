// The cloud service is the Dashboard, the website and the hosted service behind
// the AI clients, which reach production together from master. Its public
// history is one line on /releases: this number, with no dates and no list of
// changes. The Agent and the desktop apps keep their own versions, with notes,
// in CHANGELOG.md.
//
// Raise it once for each production release, in the last pull request that goes
// into it: the third number for a smaller one, such as 2.0.1, and the second for
// a new version. A change to the product raises nothing by itself.
export const CLOUD_VERSION = "2.0.1";

/** The day /releases last changed for it, for the sitemap only: never shown. */
export const CLOUD_VERSION_DAY = "2027-01-02";
