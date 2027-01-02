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
  const keepGoing = keepGoingTask(manifest, name);
  const together = manifest.together?.[name];
  if (!together) return keepGoing ? { cwd, commands, keepGoing: true } : { cwd, commands };
  const alone = aloneCommands(commands, together, scope + " " + name);
  // `keepGoing`: a failure does not stop the commands that have not started yet.
  return {
    cwd,
    commands,
    ...(keepGoing ? { keepGoing: true } : {}),
    together: together.keepGoing ? { alone, keepGoing: true } : { alone },
  };
}

/** Whether this list runs every command and lists the failures together at the
 * end, however many run at a time. The manifest's `keepGoing` names such lists
 * (the phone preview checks: one red check should not hide the rest); a list
 * that may also run together can say so in its `together` entry instead. */
function keepGoingTask(manifest, name) {
  const lists = manifest.keepGoing ?? [];
  if (!Array.isArray(lists) || lists.some((each) => typeof each !== "string"))
    throw Error("Invalid keepGoing: name the lists that keep going");
  for (const each of lists)
    if (!manifest.tasks?.[each])
      throw Error(`keepGoing names ${each}, which is not a task list here`);
  return lists.includes(name);
}

/** Where a list may run several commands at a time (`together` in its manifest), the
 * positions of those that must still run alone, each with the reason it gives. Each
 * one names exactly one command of the list, so none is left out or run twice. */
function aloneCommands(commands, together, task) {
  const alone = together.alone ?? [];
  if (!Array.isArray(alone)) throw Error(`Invalid together for ${task}`);
  const at = alone.map(({ command, why } = {}) => {
    if (typeof why !== "string" || why.trim().length < 10)
      throw Error(`${task}: say why ${JSON.stringify(command)} runs alone`);
    const found = commands.flatMap((each, index) =>
      JSON.stringify(each) === JSON.stringify(command) ? [index] : [],
    );
    if (found.length !== 1)
      throw Error(`${task}: ${JSON.stringify(command)} is in the list ${found.length} times`);
    return found[0];
  });
  if (new Set(at).size !== at.length) throw Error(`${task}: a command is named alone twice`);
  return at.sort((x, y) => x - y);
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
  const keepGoing = task.keepGoing || task.together?.keepGoing;
  const failed = [];
  for (const [index, command] of task.commands.entries()) {
    const planned = resolveCommand(command, pnpmEntry);
    if (index === task.commands.length - 1) planned.push(...extraArgs);
    console.log(`\n[${index + 1}/${task.commands.length}] ${command.join(" ")}`);
    const result = spawnSync(planned[0], planned.slice(1), { cwd: task.cwd, stdio, env });
    if (result.error) throw result.error;
    const code = result.status ?? (result.signal === "SIGINT" ? 130 : 1);
    if (code) {
      if (!keepGoing) return code;
      failed.push([index, code]);
    }
  }
  if (!failed.length) return 0;
  console.log(
    `\nDid not pass:\n${failed
      .map(
        ([index]) => `  [${index + 1}/${task.commands.length}] ${task.commands[index].join(" ")}`,
      )
      .join("\n")}`,
  );
  return failed[0][1];
}

/** Writes to standard output without going through process.stdout. Where the
 * output is a pipe, process.stdout makes it non-blocking, and the commands still
 * running share it: a large write of theirs, such as go test printing a failed
 * package, then stops at what the pipe holds and the rest is lost. */
export function writeAll(buffer) {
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

/** Starts one command; held output (quiet) is printed whole when it ends. */
export function startCommand({ command, args, quiet, options }) {
  const child = spawn(command, args, {
    windowsHide: true,
    // Its own process group, so that stopping it stops the tests it started.
    detached: process.platform !== "win32",
    stdio: quiet ? ["ignore", "pipe", "pipe"] : ["ignore", "inherit", "inherit"],
    ...options,
  });
  const held = [];
  child.stdout?.on("data", (chunk) => held.push(chunk));
  child.stderr?.on("data", (chunk) => held.push(chunk));
  const ended = new Promise((resolve) => {
    child.on("error", (error) => resolve({ error, output: Buffer.concat(held) }));
    child.on("close", (status, signal) => {
      const output = Buffer.concat(held);
      if (quiet !== "kept" && output.length) writeAll(output);
      resolve({ status, signal, output });
    });
  });
  return { ended, stop: () => stopTree(child), said: () => Buffer.concat(held) };
}

/** Runs each command at once and fails, after all have ended, if any did. A
 * quiet one's output is held and printed whole when it ends; the others write
 * straight to this process's own output as they go. A run may instead give
 * start(), which returns { ended, stop } as startCommand does. */
export async function runTogether(runs) {
  const started = runs.map((each) => ({
    ...each,
    ...(each.start ? each.start() : startCommand(each)),
  }));
  const stopAll = () => started.forEach(({ stop }) => stop());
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

/** The tests each _test.go file of one Go package defines, and whether any
 * of them may show a browser window on screen: requireHandoffWindow is what a
 * test that needs one calls first. One that calls foreground() watches which
 * window has the keyboard, on Windows, so it runs alone. */
export function goTestFiles(directory) {
  return fs
    .readdirSync(directory)
    .filter((name) => name.endsWith("_test.go"))
    .sort()
    .map((file) => {
      const source = fs.readFileSync(path.join(directory, file), "utf8");
      const tests = [...source.matchAll(/^func ((?:Test|Fuzz|Example)\w*)\(/gm)].map((m) => m[1]);
      const window =
        /"headless":\s*false|REMOTEARC_E2E_REQUIRE_WINDOW|\brequireHandoffWindow\(/.test(source);
      const alone = /\bforeground\(\)/.test(source);
      return { file, tests, window, alone, size: source.length };
    });
}

/** Splits the tests the compiled binary lists (this system's build) into one
 * part per file. Every listed test is in exactly one part, or this throws. */
export function planGoTestParts(files, listed) {
  const wanted = new Set(listed);
  const parts = files
    .map((each) => ({ ...each, tests: each.tests.filter((name) => wanted.has(name)) }))
    .filter((each) => each.tests.length);
  const planned = parts.flatMap((each) => each.tests);
  const missing = listed.filter((name) => !planned.includes(name));
  const twice = planned.filter((name, index) => planned.indexOf(name) !== index);
  if (missing.length || twice.length || planned.length !== wanted.size)
    throw new Error(
      "Go test parts do not cover each test once: missing " +
        (missing.join(", ") || "none") +
        "; twice " +
        (twice.join(", ") || "none"),
    );
  // Largest first, so the longest files do not start last.
  return parts.sort((a, b) => b.size - a.size || a.file.localeCompare(b.file));
}

/** The Core's tests that test-device.mjs runs without the race detector: they only read
 * text, a great deal of it, in one goroutine. */
export const raceFreeCoreTests = [
  "TestDeleteGuardAnswersDamagedCommands",
  "TestDeleteGuardReadsLongCommandsInTime",
  "TestPlainShellTextReadsTheSameTwice",
  "FuzzDeleteGuard",
];

/** What went wrong in one part's go test -v output, or "" when each of its
 * tests passed or was skipped exactly once and nothing else ran. */
export function goTestPartProblem(output, tests, status) {
  const ended = [...output.matchAll(/^--- (PASS|FAIL|SKIP): (\S+) \(/gm)];
  const problems = [];
  for (const name of tests) {
    const lines = ended.filter((m) => m[2] === name);
    if (lines.length !== 1) problems.push(`${name} ended ${lines.length} times`);
    else if (lines[0][1] === "FAIL") problems.push(`${name} failed`);
  }
  const extra = ended.filter((m) => !tests.includes(m[2])).map((m) => m[2]);
  if (extra.length) problems.push("ran tests outside the part: " + extra.join(", "));
  if (status !== 0 && !problems.length) problems.push("exit " + status);
  return problems.join("; ");
}

/** How many parts of the browser tests run at a time. GitHub's Macs are its
 * smallest machines: with four browsers beside the other Go tests, everything
 * there took two to three times as long and tests ran out of time. */
export const goTestWorkers = (platform = process.platform) => (platform === "darwin" ? 1 : 4);

/** Runs a compiled Go test binary's parts in `workers` processes at a time.
 * Parts that may show a window on screen all run in the first worker, one
 * after another, so two never take the screen's focus from each other. A part
 * that runs alone waits for all others: on Windows any browser that starts has a
 * window, if only a minimized one, and can take the focus. Each part prints one
 * line, or its whole output when it fails. */
export function runGoTestParts({ name, command, args = [], parts, workers, options }) {
  const alone = parts.filter((each) => each.alone);
  const windowed = parts.filter((each) => each.window && !each.alone);
  const rest = parts.filter((each) => !each.window && !each.alone);
  const running = new Set();
  let stopped = false;
  const problems = [];
  const runPart = async (part) => {
    const pattern = "^(" + part.tests.join("|") + ")$";
    const started = Date.now();
    const run = startCommand({
      command,
      args: [...args, "-test.run", pattern, "-test.count=1", "-test.v"],
      quiet: "kept",
      options,
    });
    running.add(run);
    const { status, signal, error, output = Buffer.alloc(0) } = await run.ended;
    running.delete(run);
    const text = output.toString("utf8");
    const problem = error
      ? error.message
      : signal
        ? "stopped by " + signal
        : goTestPartProblem(text, part.tests, status);
    const seconds = ((Date.now() - started) / 1000).toFixed(1);
    if (problem) {
      writeAll(Buffer.from(text + `\nFAIL ${name}: ${part.file}: ${problem}\n`));
      problems.push(part.file + ": " + problem);
    } else
      writeAll(
        Buffer.from(`ok   ${name}: ${part.file} (${part.tests.length} tests) ${seconds}s\n`),
      );
  };
  const worker = async (queues) => {
    for (const queue of queues)
      for (let part; !stopped && (part = queue.shift());) await runPart(part);
  };
  const lanes = Array.from({ length: workers }, (_, index) =>
    worker(index === 0 ? [windowed, rest] : [rest]),
  );
  const ended = Promise.all(lanes)
    .then(() => worker([alone]))
    .then(() =>
      problems.length
        ? { error: new Error(problems.length + " part(s) failed: " + problems.join(" | ")) }
        : { status: 0 },
    );
  return {
    ended,
    stop: () => {
      stopped = true;
      running.forEach((run) => run.stop());
    },
  };
}
