/**
 * Where a person started the card-backed trial: the button or link that opened
 * the checkout which started it. Every link into the Dashboard's checkout carries
 * one of these ids in `?from=`, the checkout sends it with the trial checkout,
 * and the Relay keeps it with the trial (docs/trial-entry-points.md).
 *
 * The list is the only source of ids, for the website, the Dashboard, the desktop
 * app, emails, the AI connector, Slack and the Relay. A missing or unknown value
 * is recorded as "other", so no text from a browser is ever stored.
 */
export const TRIAL_ENTRY_POINTS = [
  "website_pricing",
  "website_home",
  "website_product",
  "dashboard_overview",
  "dashboard_usage_limit",
  "dashboard_computer_limit",
  "dashboard_desktop_control",
  "dashboard_agents",
  "dashboard_notifications",
  "dashboard_billing",
  "dashboard_arc",
  "dashboard_arc_teams",
  "dashboard_apps",
  "dashboard_pairing",
  "desktop_arc",
  "email",
  "ai_connector",
  "slack",
  "other",
] as const;

export type TrialEntryPoint = (typeof TRIAL_ENTRY_POINTS)[number];

/** The query parameter a checkout link carries its entry point in. */
export const TRIAL_ENTRY_PARAM = "from";

const KNOWN: ReadonlySet<string> = new Set(TRIAL_ENTRY_POINTS);

/** The entry point a value names, or "other" for anything not on the list. */
export const trialEntryPoint = (value: unknown): TrialEntryPoint =>
  typeof value === "string" && KNOWN.has(value) ? (value as TrialEntryPoint) : "other";

/** A checkout link that records where it was opened from. */
export const withTrialEntry = (href: string, entry: TrialEntryPoint) =>
  href + (href.includes("?") ? "&" : "?") + TRIAL_ENTRY_PARAM + "=" + entry;
