// The time zone every test runs in, on every machine. A page shows a date in
// the reader's own time zone, so a test that gives noon in UTC and expects
// "December 28" passes on a machine in UTC and fails on one in New Zealand,
// where that is the 29th. Master runs on such a machine and pull requests did
// not, so those tests turned master red after they were merged (four times on
// 22 December 2026). In New Zealand's zone they fail where they are written.
// A test about a moment shown as a date gives a local time instead:
// new Date(2026, 11, 28, 12). TEST_TZ=UTC runs the tests in another zone.
export const TEST_TIME_ZONE = "Pacific/Auckland";

/** Whether a task of scripts/tasks runs tests, and not a build or a release. */
export const runsTests = (task) => /^(test|ci|coverage)(:|$)/.test(task);

/** The environment tests run in. A zone the machine sets (TZ) does not count. */
export const testEnvironment = (env = process.env) => ({
  ...env,
  TZ: env.TEST_TZ || TEST_TIME_ZONE,
});
