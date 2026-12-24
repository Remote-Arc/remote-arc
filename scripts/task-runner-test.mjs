import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import { spawnSync } from "node:child_process";
import path from "node:path";
import { test } from "node:test";
import { executeTask, loadTask, resolveCommand } from "./task-manifest.mjs";
import { TEST_TIME_ZONE, runsTests, testEnvironment } from "./test-time-zone.mjs";

test("task manifest validates names, definitions and repository-owned working directories", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ra-task-manifest-"));
  try {
    fs.mkdirSync(path.join(root, "scripts/tasks"), { recursive: true });
    const target = path.join(root, "scripts/tasks/sample.json");
    const write = (data) => fs.writeFileSync(target, JSON.stringify(data));
    write({ cwd: ".", tasks: { test: [["node", "--version"]] } });
    assert.deepEqual(loadTask(root, "sample", "test"), {
      cwd: root,
      commands: [["node", "--version"]],
    });
    assert.throws(() => loadTask(root, "../escape", "test"), /scope/);
    assert.throws(() => loadTask(root, "sample", "missing"), /Unknown task/);
    write({ cwd: "..", tasks: { test: [["node", "--version"]] } });
    assert.throws(() => loadTask(root, "sample", "test"), /leaves repository/);
    write({ cwd: ".", tasks: { test: ["node --version"] } });
    assert.throws(() => loadTask(root, "sample", "test"), /Invalid commands/);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test("commands preserve literal arguments, order, cwd and last-step argument forwarding", () => {
  // realpath: on macOS the temporary folder is under /var, a link to /private/var,
  // and the child's process.cwd() reports the resolved path.
  const cwd = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "ra task arguments ")));
  try {
    const capture =
      "require('node:fs').appendFileSync('result.jsonl', JSON.stringify({cwd:process.cwd(),args:process.argv.slice(1)})+'\\n')";
    const task = {
      cwd,
      commands: [
        ["node", "-e", capture, "first & literal"],
        ["node", "-e", capture, "second"],
      ],
    };
    assert.equal(
      executeTask(task, { extraArgs: ["last argument with spaces", "$(no-shell)"], stdio: "pipe" }),
      0,
    );
    const rows = fs
      .readFileSync(path.join(cwd, "result.jsonl"), "utf8")
      .trim()
      .split("\n")
      .map((line) => JSON.parse(line));
    assert.deepEqual(rows, [
      { cwd, args: ["first & literal"] },
      { cwd, args: ["second", "last argument with spaces", "$(no-shell)"] },
    ]);
    const marker = path.join(cwd, "must-not-run");
    assert.equal(
      executeTask(
        {
          cwd,
          commands: [
            ["node", "-e", "process.exit(7)"],
            ["node", "-e", "require('node:fs').writeFileSync(process.argv[1],'bad')", marker],
          ],
        },
        { stdio: "pipe" },
      ),
      7,
    );
    assert.equal(
      fs.existsSync(marker),
      false,
      "Failure stops the suite before another command can run",
    );
  } finally {
    fs.rmSync(cwd, { recursive: true, force: true });
  }
});

test("Node, tsx, pnpm and npm use executable/argument vectors without a shell", () => {
  assert.deepEqual(resolveCommand(["tsx", "scripts/test.ts"]), [
    process.execPath,
    "--import",
    "tsx",
    "scripts/test.ts",
  ]);
  assert.deepEqual(
    resolveCommand(["pnpm", "--filter", "@remotearc/ui", "test"], "C:/path with spaces/pnpm.cjs"),
    [process.execPath, "C:/path with spaces/pnpm.cjs", "--filter", "@remotearc/ui", "test"],
  );
  assert.throws(() => resolveCommand(["pnpm", "test"], "pnpm.cmd"), /through pnpm/);
  assert.throws(() => resolveCommand(["pnpm", "test"], "/node/npm/bin/npm-cli.js"), /through pnpm/);
  assert.deepEqual(resolveCommand(["pnpm", "test"], "/tools/pnpm.exe"), [
    "/tools/pnpm.exe",
    "test",
  ]);
  assert.deepEqual(
    resolveCommand(["npm", "publish", "--dry-run", "--tag", "rc"], "/tools/npm-cli.js"),
    [process.execPath, "/tools/npm-cli.js", "publish", "--dry-run", "--tag", "rc"],
  );
});

test("tests run in one time zone on every machine, builds in the machine's own", () => {
  for (const name of ["test", "test:site", "ci", "ci:relay", "coverage:apps"])
    assert.equal(runsTests(name), true, name);
  for (const name of ["build:ui", "check", "prepublishOnly", "benchmark:core", "testing"])
    assert.equal(runsTests(name), false, name);
  assert.equal(testEnvironment({ TZ: "UTC", PATH: "/bin" }).TZ, TEST_TIME_ZONE);
  assert.equal(testEnvironment({ PATH: "/bin" }).PATH, "/bin");
  assert.equal(testEnvironment({ TEST_TZ: "Asia/Shanghai" }).TZ, "Asia/Shanghai");

  // Through the runner itself: noon in UTC is the next day for a test.
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), "ra-task-zone-"));
  const scripts = path.join(folder, "scripts");
  const day = ["node", "-p", "'day ' + new Date('2026-12-28T12:00:00Z').getDate()"];
  try {
    fs.mkdirSync(path.join(scripts, "tasks"), { recursive: true });
    for (const file of [
      "run-task.mjs",
      "task-manifest.mjs",
      "task-together.mjs",
      "test-time-zone.mjs",
    ])
      fs.copyFileSync(path.join(import.meta.dirname, file), path.join(scripts, file));
    fs.writeFileSync(
      path.join(scripts, "tasks/sample.json"),
      JSON.stringify({ cwd: ".", tasks: { "test:day": [day], "build:day": [day] } }),
    );
    const run = (task) => {
      const { TEST_TZ: _, ...env } = process.env;
      const args = [path.join(scripts, "run-task.mjs"), "sample", task];
      return spawnSync(process.execPath, args, { encoding: "utf8", env: { ...env, TZ: "UTC" } })
        .stdout;
    };
    assert.match(run("test:day"), /^day 29$/m);
    assert.match(run("build:day"), /^day 28$/m);
  } finally {
    fs.rmSync(folder, { recursive: true, force: true });
  }
});
