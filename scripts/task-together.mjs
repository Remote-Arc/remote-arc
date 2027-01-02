// Runs a task list several commands at a time, where its manifest allows it
// (`together`). Without TASK_JOBS, or with 1, a list runs one command after
// another, exactly as executeTask runs it.
import { spawnSync } from "node:child_process";
import os from "node:os";
import { executeTask, resolveCommand, startCommand, writeAll } from "./task-manifest.mjs";

/** The most commands run at a time: TASK_JOBS, or 1 where it is not set or not a
 * whole number above 0. */
export function taskJobs(env = process.env) {
  const value = Number(env.TASK_JOBS);
  return Number.isInteger(value) && value > 0 ? value : 1;
}

/** What ci:local runs at a time on this machine: one core is left for everything
 * else, and four is the most. */
export const localTaskJobs = (cores = os.availableParallelism()) =>
  Math.max(1, Math.min(4, cores - 1));

const seconds = (since) => ((Date.now() - since) / 1000).toFixed(1) + "s";

const write = (text) => writeAll(Buffer.from(text));

/** Runs a loaded task and gives its exit code: that of the first command in the list
 * that failed, as executeTask gives it. Commands that may run together run `jobs` at
 * a time, and each one's output is printed whole when it ends, under its place in the
 * list. Once one fails, no other starts; those running end first. With `keepGoing` the
 * rest run too. The commands that must run alone run last, one after another. When the
 * list is stopped, as by a job's time limit, it prints what those running had said. */
export async function runTask(task, { jobs = taskJobs(), extraArgs = [], pnpmEntry, env } = {}) {
  if (!task.together || jobs <= 1) return executeTask(task, { extraArgs, pnpmEntry, env });
  const { commands } = task;
  const total = commands.length;
  const label = (index) => `[${index + 1}/${total}] ${commands[index].join(" ")}`;
  const planned = (index) => {
    const argv = resolveCommand(commands[index], pnpmEntry);
    return index === total - 1 ? [...argv, ...extraArgs] : argv;
  };
  const keepGoing = task.keepGoing || task.together.keepGoing;
  const alone = new Set(task.together.alone);
  const queue = commands.map((_, index) => index).filter((index) => !alone.has(index));
  const failed = new Map();
  const running = new Map();
  const cancel = (signal) => {
    running.forEach((run, index) => {
      run.stop();
      write(`\n${label(index)} (stopped)\n${run.said().toString("utf8")}\n`);
    });
    process.exit(signal === "SIGINT" ? 130 : 143);
  };
  process.once("SIGINT", cancel);
  process.once("SIGTERM", cancel);
  write(
    `\n${queue.length} of ${total} commands run ${jobs} at a time; ${alone.size} run alone after them.\n`,
  );
  const lane = async () => {
    for (let index; (keepGoing || !failed.size) && (index = queue.shift()) !== undefined;) {
      const [command, ...args] = planned(index);
      const started = Date.now();
      const run = startCommand({ command, args, quiet: "kept", options: { cwd: task.cwd, env } });
      running.set(index, run);
      const { status, signal, error, output } = await run.ended;
      running.delete(index);
      const code = error ? 1 : (status ?? (signal === "SIGINT" ? 130 : 1));
      const end = error ? error.message : code ? `exit ${signal ?? status}` : "passed";
      write(`\n${label(index)}\n${output.toString("utf8")}${output.length ? "\n" : ""}`);
      write(`  ${end} in ${seconds(started)}\n`);
      if (code) failed.set(index, code);
    }
  };
  await Promise.all(Array.from({ length: Math.min(jobs, queue.length) }, lane));
  process.off("SIGINT", cancel);
  process.off("SIGTERM", cancel);
  if (keepGoing || !failed.size)
    for (const index of task.together.alone) {
      write(`\n${label(index)} (alone)\n`);
      const [command, ...args] = planned(index);
      const result = spawnSync(command, args, { cwd: task.cwd, stdio: "inherit", env });
      if (result.error) throw result.error;
      const code = result.status ?? (result.signal === "SIGINT" ? 130 : 1);
      if (code) {
        failed.set(index, code);
        if (!keepGoing) break;
      }
    }
  if (!failed.size) return 0;
  const order = [...failed.keys()].sort((x, y) => x - y);
  write(`\nDid not pass:\n${order.map((index) => "  " + label(index)).join("\n")}\n`);
  return failed.get(order[0]);
}
