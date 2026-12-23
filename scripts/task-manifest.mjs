import fs from "node:fs";
import path from "node:path";
import { spawn, spawnSync } from "node:child_process";

export function loadTask(root, scope, name) {
  if (!/^[a-z][a-z0-9-]*$/.test(scope)) throw Error("Invalid task scope");
  const manifest = JSON.parse(
    fs.readFileSync(path.join(root, "scripts/tasks", scope + ".json"), "utf8"),
  );
  const commands = manifest.tasks?.[name];
  if (!Array.isArray(commands) || !commands.length) throw Error(`Unknown task: ${scope} ${name}`);
  if (
    commands.some(
      (command) =>
        !Array.isArray(command) ||
        !command.length ||
        command.some((arg) => typeof arg !== "string" || !arg.length),
    )
  ) {
    throw Error(`Invalid commands for ${scope} ${name}`);
  }
  const cwd = path.resolve(root, manifest.cwd);
  const relative = path.relative(root, cwd);
  if (relative.startsWith("..") || path.isAbsolute(relative))
    throw Error("Task cwd leaves repository");
  return { cwd, commands };
}

/** Executable + argument vectors preserve quoting on Windows and Unix. */
export function resolveCommand(command, pnpmEntry = process.env.npm_execpath) {
  const [executable, ...args] = command;
  if (executable === "node") return [process.execPath, ...args];
  if (executable === "tsx") return [process.execPath, "--import", "tsx", ...args];
  if (executable === "npm") {
    const npmName = /(?:^|[\\/])npm-cli\.(?:c?js|mjs)$/;
    if (pnpmEntry && npmName.test(pnpmEntry)) return [process.execPath, pnpmEntry, ...args];
    const bin = path.dirname(process.execPath);
    const candidates = [
      path.join(bin, "node_modules/npm/bin/npm-cli.js"),
      path.join(bin, "../lib/node_modules/npm/bin/npm-cli.js"),
    ];
    for (const directory of (process.env.PATH || "").split(path.delimiter)) {
      candidates.push(path.join(directory, "node_modules/npm/bin/npm-cli.js"));
      try {
        candidates.push(fs.realpathSync(path.join(directory, "npm")));
      } catch {
        /* Not every PATH entry provides npm. */
      }
    }
    const cli = candidates.find((candidate) => npmName.test(candidate) && fs.existsSync(candidate));
    if (!cli)
      throw Error(
        "Could not locate npm's JavaScript CLI; install the standard Node.js/npm distribution.",
      );
    return [process.execPath, cli, ...args];
  }
  if (executable === "pnpm") {
    if (pnpmEntry && /(?:^|[\\/])pnpm(?:\.exe)?$/.test(pnpmEntry)) return [pnpmEntry, ...args];
    if (!pnpmEntry || !/(?:^|[\\/])pnpm\.(?:c?js|mjs)$/.test(pnpmEntry)) {
      throw Error(
        "Run this task through pnpm so its pinned package-manager entry point is available.",
      );
    }
    return [process.execPath, pnpmEntry, ...args];
  }
  return command;
}

export function executeTask(
  task,
  { extraArgs = [], stdio = "inherit", pnpmEntry, env = process.env } = {},
) {
  for (const [index, command] of task.commands.entries()) {
    const planned = resolveCommand(command, pnpmEntry);
    if (index === task.commands.length - 1) planned.push(...extraArgs);
    console.log(`\n[${index + 1}/${task.commands.length}] ${command.join(" ")}`);
    const result = spawnSync(planned[0], planned.slice(1), { cwd: task.cwd, stdio, env });
    if (result.error) throw result.error;
    if (result.status !== 0) return result.status ?? (result.signal === "SIGINT" ? 130 : 1);
  }
  return 0;
}

/** Writes to standard output without going through process.stdout. Where the
 * output is a pipe, process.stdout makes it non-blocking, and the commands still
 * running share it: a large write of theirs, such as go test printing a failed
 * package, then stops at what the pipe holds and the rest is lost. */
function writeAll(buffer) {
  for (let offset = 0; offset < buffer.length;) {
    try {
      offset += fs.writeSync(1, buffer, offset);
    } catch (error) {
      // Something else made the pipe non-blocking; wait for room instead.
      if (error.code !== "EAGAIN") throw error;
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 10);
    }
  }
}

/** Stops a run and what it started: go test runs each package as a process of its own. */
function stopTree(child) {
  if (child.exitCode !== null || child.signalCode !== null) return;
  if (process.platform === "win32")
    spawnSync("taskkill", ["/pid", String(child.pid), "/T", "/F"], { windowsHide: true });
  else {
    try {
      process.kill(-child.pid, "SIGKILL");
    } catch {
      child.kill("SIGKILL");
    }
  }
}

/** Runs each command at once and fails, after all have ended, if any did. A
 * quiet one's output is held and printed whole when it ends; the others write
 * straight to this process's own output as they go. */
export async function runTogether(runs) {
  const started = runs.map((each) => {
    const child = spawn(each.command, each.args, {
      windowsHide: true,
      // Its own process group, so that stopping it stops the tests it started.
      detached: process.platform !== "win32",
      stdio: each.quiet ? ["ignore", "pipe", "pipe"] : ["ignore", "inherit", "inherit"],
      ...each.options,
    });
    const held = [];
    child.stdout?.on("data", (chunk) => held.push(chunk));
    child.stderr?.on("data", (chunk) => held.push(chunk));
    const ended = new Promise((resolve) => {
      child.on("error", (error) => resolve({ error }));
      child.on("close", (status, signal) => {
        if (held.length) writeAll(Buffer.concat(held));
        resolve({ status, signal });
      });
    });
    return { ...each, child, ended };
  });
  const stopAll = () => started.forEach(({ child }) => stopTree(child));
  // A cancelled job stops both, and so does this script ending any other way.
  const cancel = (signal) => {
    stopAll();
    process.exit(signal === "SIGINT" ? 130 : 143);
  };
  process.once("SIGINT", cancel);
  process.once("SIGTERM", cancel);
  process.once("exit", stopAll);
  const results = await Promise.all(started.map(({ ended }) => ended));
  process.off("SIGINT", cancel);
  process.off("SIGTERM", cancel);
  process.off("exit", stopAll);
  const failed = started
    .map(({ name }, index) => ({ name, ...results[index] }))
    .filter(({ error, status }) => error || status !== 0);
  if (failed.length)
    throw new Error(
      failed
        .map(({ name, error, status, signal }) =>
          error
            ? name + ": " + error.message
            : name + " failed with " + (signal ?? "exit " + status),
        )
        .join("; "),
    );
}
