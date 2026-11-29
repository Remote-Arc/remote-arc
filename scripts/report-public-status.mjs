#!/usr/bin/env node
// Reports a public workflow's result to the private commit it was exported from,
// as a commit status on the private repository. A sync/pr-<number> branch mirrors a
// private pull request, and each exported commit names its source in a
// `Source-Commit: <sha>` line, so the private pull request shows the result.
//
//   node scripts/report-public-status.mjs --context public-client-mcp \
//     --passed "Real MCP clients qualified" --failed "Real MCP client qualification failed"
//
// Environment: MESSAGE (head commit message), FAILED ("true" when any needed job
// failed or was cancelled), PRIVATE_REPOSITORY, GITHUB_REPOSITORY_OWNER and
// TARGET_URL. `gh` must be signed in with the export App's token. When NEEDS
// holds the workflow's toJSON(needs), it decides the result instead of FAILED,
// and the failure description names the failed jobs.
//
// The private repository cannot read the public run's logs, so with RUN_TOKEN
// (the public run's own token, allowed to read Actions), GITHUB_REPOSITORY and
// GITHUB_RUN_ID, a failure description instead names the failed job, its failed
// step and the line that says why, read from that job's log. If the log cannot be
// read, the description falls back to naming the failed jobs.
import { execFileSync } from "node:child_process";
import { pathToFileURL } from "node:url";

const SOURCE_COMMIT = /^Source-Commit: ([0-9a-f]{40})$/gm;
// GitHub refuses a commit status description longer than this.
const DESCRIPTION_LIMIT = 140;
const TIMESTAMP = /^\uFEFF?\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z ?/;
// eslint-disable-next-line no-control-regex -- Terminal escape sequences are control characters.
const TERMINAL_ESCAPES = /\u001b\[[0-9;?]*[A-Za-z]|\u001b\][^\u0007]*\u0007/g;

/** The status to report, or null when the commit names no source commit. */
export function publicStatus({ message = "", failed, context, passed, failedText }) {
  const sources = [...message.matchAll(SOURCE_COMMIT)];
  if (sources.length === 0) return null;
  return {
    source: sources.at(-1)[1],
    state: failed ? "failure" : "success",
    context,
    description: failed ? failedText : passed,
  };
}

/** Names of needed jobs that failed or were cancelled, from toJSON(needs). */
export function failedNeeds(needsJson) {
  const needs = JSON.parse(needsJson);
  return Object.keys(needs).filter((name) =>
    ["failure", "cancelled"].includes(needs[name]?.result),
  );
}

/** Failed jobs of a run, from the run's jobs API, with each one's failed step. */
export function failedJobSteps(payload) {
  return (payload?.jobs ?? [])
    .filter((job) => job.conclusion === "failure")
    .map((job) => ({
      id: job.id,
      job: job.name,
      step: job.steps?.find((step) => step.conclusion === "failure")?.name ?? "",
    }));
}

/** A job log's lines, without timestamps or terminal escape sequences. */
export function logLines(text) {
  return text
    .split(/\r?\n/)
    .map((line) => line.replace(TIMESTAMP, "").replace(TERMINAL_ESCAPES, "").trimEnd());
}

/**
 * The line of a failed job's log that best says why it failed: a failed Go test's
 * message (`file_test.go:line: message`), a panic, an assertion or error, else the
 * step's last line.
 * Only the failed step's output is read: from the last `##[group]Run` before the
 * first `##[error]`, past the echoed command and its environment.
 */
export function failureLine(text) {
  const lines = logLines(text);
  const errorAt = lines.findIndex((line) => line.startsWith("##[error]"));
  const end = errorAt < 0 ? lines.length : errorAt;
  let start = end;
  while (start > 0 && !lines[start - 1].startsWith("##[group]Run ")) start--;
  const echoEnd = lines.indexOf("##[endgroup]", start);
  if (echoEnd >= 0 && echoEnd < end) start = echoEnd + 1;
  const output = lines.slice(start, end).filter((line) => line.trim() && !line.startsWith("##["));
  const failAt = output.findIndex((line) => /^\s*--- FAIL: \S/.test(line));
  if (failAt >= 0) {
    const name = /--- FAIL: (\S+)/.exec(output[failAt])[1];
    const message = (line) => /^\s+\S+_test\.go:\d+: \S/.test(line);
    const runAt = output.findLastIndex(
      (line, index) =>
        index < failAt && /^=== (?:RUN|CONT) /.test(line) && line.endsWith(" " + name),
    );
    const before = output.slice(runAt + 1, failAt).findLast(message);
    const after = output.slice(failAt + 1).find(message);
    // The file and line name the test; the message is what the status must keep.
    return (before ?? after ?? output[failAt]).trim();
  }
  const telling = [/^panic: /, /\b(?:AssertionError|Error|FAIL)\b|✖|^not ok \d/];
  for (const pattern of telling) {
    const hit = output.find((line) => pattern.test(line));
    if (hit) return hit.trim();
  }
  return (output.at(-1) ?? lines[errorAt]?.slice("##[error]".length) ?? "").trim();
}

/**
 * One status description for the failures, within GitHub's length limit: the
 * first failed job and why it failed, with its step's name when that still fits.
 */
export function failureDescription(failures, limit = DESCRIPTION_LIMIT) {
  if (failures.length === 0) return null;
  const [first, ...rest] = failures;
  const job = first.job + (rest.length ? ` (+${rest.length} more)` : "");
  const full = [job, first.step, first.line].filter(Boolean).join(" › ");
  if (full.length <= limit) return full;
  const text = [job, first.line || first.step].filter(Boolean).join(" › ");
  return text.length <= limit ? text : text.slice(0, limit - 1) + "…";
}

/** Reads the run's failed jobs and their logs, and describes the first ones. */
export async function readFailureDescription(env, request = fetch) {
  const api = `${env.GITHUB_API_URL || "https://api.github.com"}/repos/${env.GITHUB_REPOSITORY}/actions`;
  const headers = {
    accept: "application/vnd.github+json",
    authorization: `Bearer ${env.RUN_TOKEN}`,
  };
  const read = async (url) => {
    const response = await request(url, { headers });
    if (!response.ok) throw new Error(`${url} answered ${response.status}`);
    return response;
  };
  const jobs = await (
    await read(`${api}/runs/${env.GITHUB_RUN_ID}/jobs?filter=latest&per_page=100`)
  ).json();
  const failures = failedJobSteps(jobs).slice(0, 3);
  for (const failure of failures)
    failure.line = failureLine(await (await read(`${api}/jobs/${failure.id}/logs`)).text());
  return failureDescription(failures);
}

function option(args, name) {
  const index = args.indexOf(name);
  if (index < 0 || !args[index + 1]) throw new Error(`Missing ${name}`);
  return args[index + 1];
}

/**
 * The failure description: why the first failed job failed when its log can be
 * read, else the failure text naming the failed jobs.
 */
export async function failureText({ failedText, failedJobs, env, request = fetch }) {
  if (!failedJobs?.length) return failedText;
  const named = `${failedText}: ${failedJobs.join(", ")}`;
  if (!env.RUN_TOKEN || !env.GITHUB_REPOSITORY || !env.GITHUB_RUN_ID) return named;
  try {
    return (await readFailureDescription(env, request)) ?? named;
  } catch (error) {
    console.warn(`Could not read the failed steps, so only the jobs are named: ${error.message}`);
    return named;
  }
}

async function main(args, env) {
  const failedJobs = env.NEEDS ? failedNeeds(env.NEEDS) : null;
  const failedText = await failureText({ failedText: option(args, "--failed"), failedJobs, env });
  const status = publicStatus({
    message: env.MESSAGE,
    failed: failedJobs ? failedJobs.length > 0 : env.FAILED === "true",
    context: option(args, "--context"),
    passed: option(args, "--passed"),
    failedText,
  });
  if (!status) {
    console.log("No Source-Commit line in the head commit; nothing to report.");
    return;
  }
  for (const name of ["PRIVATE_REPOSITORY", "GITHUB_REPOSITORY_OWNER", "TARGET_URL"])
    if (!env[name]) throw new Error(`Missing ${name}`);
  execFileSync(
    "gh",
    [
      "api",
      `repos/${env.GITHUB_REPOSITORY_OWNER}/${env.PRIVATE_REPOSITORY}/statuses/${status.source}`,
      "-f",
      `state=${status.state}`,
      "-f",
      `context=${status.context}`,
      "-f",
      `description=${status.description}`,
      "-f",
      `target_url=${env.TARGET_URL}`,
    ],
    { stdio: "inherit" },
  );
  console.log(`Reported ${status.context}=${status.state} on ${status.source}.`);
}

if (import.meta.url === pathToFileURL(process.argv[1]).href)
  await main(process.argv.slice(2), process.env);
