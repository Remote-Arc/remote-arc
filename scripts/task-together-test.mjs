import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawn, spawnSync } from "node:child_process";
import { test } from "node:test";
import { setTimeout } from "node:timers/promises";
import { pathToFileURL } from "node:url";
import { loadTask } from "./task-manifest.mjs";
import { localTaskJobs, taskJobs } from "./task-together.mjs";

const together = pathToFileURL(path.join(import.meta.dirname, "task-together.mjs")).href;

/** Runs runTask in a process of its own, whose output is what it printed. */
function run(task, options) {
  const result = spawnSync(
    process.execPath,
    [
      "--input-type=module",
      "-e",
      `const { runTask } = await import(${JSON.stringify(together)});
       process.exitCode = await runTask(...JSON.parse(process.argv[1]));`,
      JSON.stringify([task, options]),
    ],
    { encoding: "utf8" },
  );
  return { code: result.status, output: result.stdout + result.stderr };
}

/** A command that notes when it started and ended in log.jsonl, after `ms`. */
const note = (name, ms = 0, exit = 0) => [
  "node",
  "-e",
  `const fs = require("node:fs"), at = (event) => fs.appendFileSync("log.jsonl", JSON.stringify({ name: ${JSON.stringify(name)}, event, at: Date.now(), args: process.argv.slice(1) }) + "\\n");  at("start"); console.log("output of ${name}"); setTimeout(() => { at("end"); process.exit(${exit}); }, ${ms});`,
];

/** A command that ends only once `count` of `names` have started, however
 * busy the machine is: it notes its start, then waits to see the others in
 * log.jsonl instead of guessing from a fixed delay, and stays a further
 * 300ms so a fourth starting late is still counted running. One line, as
 * the output
 * checks read the command back. */
const noteTogether = (name, names, count) => [
  "node",
  "-e",
  `const fs = require("node:fs"), at = (event) => fs.appendFileSync("log.jsonl", JSON.stringify({ name: ${JSON.stringify(name)}, event, at: Date.now(), args: process.argv.slice(1) }) + "\\n"); at("start"); console.log("output of ${name}"); const names = ${JSON.stringify(names)}, until = Date.now() + 30000; let seenAt = 0; const wait = () => { let started = 0; try { started = fs.readFileSync("log.jsonl", "utf8").trim().split("\\n").map((line) => JSON.parse(line)).filter((e) => e.event === "start" && names.includes(e.name)).length; } catch {} if (started >= ${count} && !seenAt) seenAt = Date.now(); if ((seenAt && Date.now() - seenAt >= 300) || Date.now() > until) { at("end"); process.exit(0); } setTimeout(wait, 10); }; wait();`,
];

function folder(body) {
  const cwd = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "ra-task-together-")));
  try {
    const log = () =>
      fs.existsSync(path.join(cwd, "log.jsonl"))
        ? fs
            .readFileSync(path.join(cwd, "log.jsonl"), "utf8")
            .trim()
            .split("\n")
            .map((line) => JSON.parse(line))
        : [];
    body(cwd, log);
  } finally {
    fs.rmSync(cwd, { recursive: true, force: true });
  }
}

test("how many run at a time: TASK_JOBS, else one; on this machine, cores less one, at most four", () => {
  assert.equal(taskJobs({}), 1);
  assert.equal(taskJobs({ TASK_JOBS: "3" }), 3);
  for (const wrong of ["0", "-2", "2.5", "x", ""]) assert.equal(taskJobs({ TASK_JOBS: wrong }), 1);
  assert.deepEqual([1, 2, 3, 4, 5, 16].map(localTaskJobs), [1, 1, 2, 3, 4, 4]);
});

test("a list names the commands that run alone, each once and with its reason", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ra-task-together-manifest-"));
  try {
    fs.mkdirSync(path.join(root, "scripts/tasks"), { recursive: true });
    const write = (alone) =>
      fs.writeFileSync(
        path.join(root, "scripts/tasks/sample.json"),
        JSON.stringify({
          cwd: ".",
          tasks: { test: [["a"], ["b"], ["c"], ["b"]], other: [["a"]] },
          together: { test: { alone } },
        }),
      );
    write([
      { command: ["c"], why: "it waits on a real clock" },
      { command: ["a"], why: "it listens on a fixed port" },
    ]);
    assert.deepEqual(loadTask(root, "sample", "test").together, { alone: [0, 2] });
    assert.equal(loadTask(root, "sample", "other").together, undefined, "others stay one by one");
    write([{ command: ["b"], why: "it is in the list twice" }]);
    assert.throws(() => loadTask(root, "sample", "test"), /in the list 2 times/);
    write([{ command: ["d"], why: "it is not in the list" }]);
    assert.throws(() => loadTask(root, "sample", "test"), /in the list 0 times/);
    write([{ command: ["a"] }]);
    assert.throws(() => loadTask(root, "sample", "test"), /say why/);
    write([
      { command: ["a"], why: "named once for this reason" },
      { command: ["a"], why: "and once more for another" },
    ]);
    assert.throws(() => loadTask(root, "sample", "test"), /alone twice/);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test("one at a time, a list runs as it always did, even where it may run together", () =>
  folder((cwd, log) => {
    const task = { cwd, commands: [note("a"), note("b"), note("c")], together: { alone: [1] } };
    const { code, output } = run(task, { jobs: 1, extraArgs: ["last"] });
    assert.equal(code, 0);
    assert.deepEqual(
      log().map(({ name, event }) => name + " " + event),
      ["a start", "a end", "b start", "b end", "c start", "c end"],
    );
    assert.deepEqual(log().at(-1).args, ["last"]);
    assert.match(output, /\[1\/3\] node -e/);
    assert.doesNotMatch(output, /at a time/);
  }));

test("together, each runs once, no more than the limit at a time, and those alone after, one by one", () =>
  folder((cwd, log) => {
    // The ones together wait until three of them are really running, so a
    // busy machine starting them slowly cannot end the first before the
    // third starts, then stay 300ms more so a fourth would be caught.
    // Those alone just take their time.
    const commands = ["a", "b", "c", "d", "e", "f"].map((name) =>
      ["b", "e"].includes(name) ? note(name, 300) : noteTogether(name, ["a", "c", "d", "f"], 3),
    );
    const task = { cwd, commands, together: { alone: [1, 4] } };
    const { code, output } = run(task, { jobs: 3, extraArgs: ["last"] });
    assert.equal(code, 0, output);
    const events = log();
    const starts = events.filter(({ event }) => event === "start").map(({ name }) => name);
    assert.deepEqual([...starts].sort(), ["a", "b", "c", "d", "e", "f"], "every one, once");
    let now = 0,
      most = 0;
    for (const { name, event } of events.filter(({ name }) => !["b", "e"].includes(name))) {
      now += event === "start" ? 1 : -1;
      most = Math.max(most, now);
      assert.ok(name);
    }
    assert.equal(most, 3, "three ran at once, and never more");
    const lastTogether = Math.max(
      ...events.filter(({ name }) => !["b", "e"].includes(name)).map(({ at }) => at),
    );
    const alone = events.filter(({ name }) => ["b", "e"].includes(name));
    assert.deepEqual(
      alone.map(({ name, event }) => name + " " + event),
      ["b start", "b end", "e start", "e end"],
      "those alone run in the list's order, one after another",
    );
    assert.ok(alone[0].at >= lastTogether, "and only after all the others ended");
    assert.deepEqual(events.find(({ name }) => name === "f").args, ["last"]);
    // Each one's output is printed whole under its own place in the list.
    for (const [index, name] of ["a", "c", "d", "f"].entries())
      assert.match(
        output,
        new RegExp(`\\[${[1, 3, 4, 6][index]}/6\\] node -e[^\\n]*\\noutput of ${name}\\n`),
      );
    assert.match(output, /\[2\/6\] node -e.* \(alone\)/);
    assert.match(output, /4 of 6 commands run 3 at a time; 2 run alone after them/);
  }));

test("after a failure nothing new starts, those running end, and the first failed one's code is the exit code", () =>
  folder((cwd, log) => {
    const task = {
      cwd,
      commands: [note("slow", 600), note("broken", 0, 7), note("never"), note("alone")],
      together: { alone: [3] },
    };
    const { code, output } = run(task, { jobs: 2 });
    assert.equal(code, 7);
    const events = log().map(({ name, event }) => name + " " + event);
    assert.deepEqual(
      [...events].sort(),
      ["broken end", "broken start", "slow end", "slow start"],
      "the one running ends; neither the next nor the one alone starts",
    );
    assert.equal(events.at(-1), "slow end");
    assert.match(output, /Did not pass:\n {2}\[2\/4\] node -e/);
    assert.match(output, /exit 7 in/);
  }));

test("when several fail, the exit code is that of the first in the list", () =>
  folder((cwd) => {
    const task = {
      cwd,
      commands: [note("late", 300, 3), note("early", 0, 5)],
      together: { alone: [] },
    };
    assert.equal(run(task, { jobs: 2 }).code, 3);
  }));

test("a failure among those alone stops the rest and gives its code", () =>
  folder((cwd, log) => {
    const task = {
      cwd,
      commands: [note("a"), note("first alone", 0, 4), note("second alone")],
      together: { alone: [1, 2] },
    };
    const { code, output } = run(task, { jobs: 2 });
    assert.equal(code, 4);
    assert.ok(!log().some(({ name }) => name === "second alone"));
    assert.match(output, /Did not pass:\n {2}\[2\/3\]/);
  }));

test("with keepGoing the rest run after a failure, and the exit code still tells of it", () =>
  folder((cwd, log) => {
    const names = ["broken", "next", "last", "alone", "second alone"];
    const task = {
      cwd,
      commands: names.map((name) => note(name, 0, name === "broken" ? 7 : 0)),
      together: { alone: [3, 4], keepGoing: true },
    };
    const { code, output } = run(task, { jobs: 2 });
    assert.equal(code, 7);
    const ended = log().filter(({ event }) => event === "end");
    assert.deepEqual(ended.map(({ name }) => name).sort(), [...names].sort());
    assert.match(output, /Did not pass:\n {2}\[1\/5\]/);
  }));

test("a stopped list prints what those running had said, and stops them", async () => {
  const cwd = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "ra-task-together-")));
  try {
    const task = { cwd, commands: [note("held", 60_000)], together: { alone: [] } };
    const child = spawn(
      process.execPath,
      [
        "--input-type=module",
        "-e",
        `const { runTask } = await import(${JSON.stringify(together)});
         process.exitCode = await runTask(...JSON.parse(process.argv[1]));`,
        JSON.stringify([task, { jobs: 2 }]),
      ],
      { stdio: ["ignore", "pipe", "inherit"] },
    );
    let output = "";
    child.stdout.on("data", (chunk) => (output += chunk));
    const closed = new Promise((resolve) => child.on("close", resolve));
    // Its first line is written just after it notes its start.
    while (!fs.existsSync(path.join(cwd, "log.jsonl"))) await setTimeout(50);
    await setTimeout(500);
    child.kill("SIGTERM");
    assert.equal(await closed, 143);
    assert.match(output, /\[1\/1\] node -e.* \(stopped\)\noutput of held\n/);
    assert.ok(!fs.readFileSync(path.join(cwd, "log.jsonl"), "utf8").includes('"end"'));
  } finally {
    fs.rmSync(cwd, { recursive: true, force: true });
  }
});

test("one at a time with keepGoing, every command runs and the failures are listed together", () =>
  folder((cwd, log) => {
    const names = ["broken", "next", "also broken", "last"];
    const task = {
      cwd,
      commands: names.map((name) =>
        note(name, 0, name === "broken" ? 7 : name === "also broken" ? 3 : 0),
      ),
      keepGoing: true,
    };
    const { code, output } = run(task, { jobs: 1 });
    assert.equal(code, 7, "the first failure's code, as one at a time gives it");
    assert.deepEqual(
      log()
        .filter(({ event }) => event === "end")
        .map(({ name }) => name),
      names,
      "a failure does not stop the commands after it",
    );
    assert.match(output, /Did not pass:\n {2}\[1\/4\] node -e[^\n]*\n {2}\[3\/4\] node -e/);
  }));

test("a manifest names the lists that keep going, and only lists it has", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ra-task-keep-going-"));
  try {
    fs.mkdirSync(path.join(root, "scripts/tasks"), { recursive: true });
    const write = (keepGoing) =>
      fs.writeFileSync(
        path.join(root, "scripts/tasks/sample.json"),
        JSON.stringify({
          cwd: ".",
          tasks: { test: [["a"]], other: [["b"]] },
          keepGoing,
        }),
      );
    write(["test"]);
    assert.equal(loadTask(root, "sample", "test").keepGoing, true);
    assert.equal(loadTask(root, "sample", "other").keepGoing, undefined);
    write(["missing"]);
    assert.throws(() => loadTask(root, "sample", "test"), /keepGoing.*missing/);
    write("test");
    assert.throws(() => loadTask(root, "sample", "test"), /keepGoing/);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});
