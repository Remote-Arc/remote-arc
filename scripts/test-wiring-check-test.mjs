import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { findUnwiredTests } from "./test-wiring-check.mjs";

const root = fs.mkdtempSync(path.join(os.tmpdir(), "ra-test-wiring-"));
const write = (name, text = "") => {
  fs.mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
  fs.writeFileSync(path.join(root, name), text);
};
const none = new Map();

try {
  write(
    "package.json",
    JSON.stringify({
      scripts: {
        test: "node scripts/direct-test.mjs && node scripts/runner.mjs && node scripts/my-suffix-test.mjs",
      },
    }),
  );
  write(
    "apps/service/package.json",
    JSON.stringify({ scripts: { test: "tsx scripts/workspace-test.ts" } }),
  );
  write(
    ".github/workflows/ci.yml",
    "steps:\n  - run: python3 scripts/workflow-test.py\n  - run: node scripts/glob-*.mjs\n",
  );
  write("docs/testing.md", "Run `node scripts/documented-test.mjs` by hand.\n");
  write("scripts/direct-test.mjs");
  write("apps/service/scripts/workspace-test.ts");
  write("scripts/workflow-test.py");
  // Runners build paths in code, and they can start other runners.
  write(
    "scripts/runner.mjs",
    'spawn(join(root, "scripts", "built-path-test.py"));\nrun("packages/cli/scripts/helper.mjs");\n',
  );
  write("packages/cli/scripts/helper.mjs", 'run("scripts/two-hops-test.ts");\n');
  write("scripts/built-path-test.py");
  write("scripts/two-hops-test.ts");
  write("scripts/my-suffix-test.mjs");

  assert.deepEqual(
    findUnwiredTests(root, none),
    { unwired: [], stale: [], tests: 6 },
    "Direct, workspace, workflow and indirect tests are wired",
  );

  write("scripts/suffix-test.mjs");
  write("scripts/documented-test.mjs");
  write("scripts/glob-test.mjs");
  write("scripts/first-loop-test.mjs", 'run("second-loop-test.mjs");\n');
  write("scripts/second-loop-test.mjs", 'run("first-loop-test.mjs");\n');
  write("apps/example/scripts/unreferenced-test.ts");
  write("scripts/fixture.mjs");
  const { unwired } = findUnwiredTests(root, none);
  assert.deepEqual(
    unwired.sort(),
    [
      "apps/example/scripts/unreferenced-test.ts",
      "scripts/documented-test.mjs",
      "scripts/first-loop-test.mjs",
      "scripts/glob-test.mjs",
      "scripts/second-loop-test.mjs",
      "scripts/suffix-test.mjs",
    ],
    "A longer file name, a doc, a glob or a loop of unreached files does not count, and helpers are ignored",
  );

  // Exceptions hide a file, and a stale one is reported instead of lingering.
  const known = new Map(unwired.map((file) => [file, "reason"]));
  assert.deepEqual(findUnwiredTests(root, known).unwired, []);
  known.set("scripts/direct-test.mjs", "now wired");
  known.set("scripts/deleted-test.mjs", "gone");
  assert.deepEqual(findUnwiredTests(root, known).stale, [
    "scripts/direct-test.mjs",
    "scripts/deleted-test.mjs",
  ]);

  // Declarative suites only reach the selected task, not orphaned definitions.
  const manifest = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
  manifest.scripts.suite = "node scripts/run-task.mjs sample selected";
  write("package.json", JSON.stringify(manifest));
  write("scripts/run-task.mjs");
  write(
    "scripts/tasks/sample.json",
    JSON.stringify({
      cwd: ".",
      tasks: {
        selected: [["node", "scripts/selected-task-test.mjs"]],
        orphaned: [["node", "scripts/orphaned-task-test.mjs"]],
      },
    }),
  );
  write("scripts/selected-task-test.mjs");
  write("scripts/orphaned-task-test.mjs");
  const taskReachability = findUnwiredTests(root, none).unwired;
  assert(!taskReachability.includes("scripts/selected-task-test.mjs"));
  assert(
    taskReachability.includes("scripts/orphaned-task-test.mjs"),
    "Unused suite definitions must not hide an unwired test",
  );

  // Two packages can hold tests with the same name. Each one is wired only by a
  // command that runs in its own package: a package script, `pnpm --filter`, a
  // `cd`, a task's cwd or a workflow step's working-directory.
  const same = ["filter", "cd", "task", "step"].map((how) => how + "-same-test.mjs");
  for (const name of ["own-same-test.mjs", ...same]) {
    write("apps/phone/scripts/" + name);
    write("apps/desk/scripts/" + name);
  }
  const wiredIn = () => {
    const unwired = findUnwiredTests(root, none).unwired;
    return (name) =>
      ["phone", "desk"].filter((app) => !unwired.includes(`apps/${app}/scripts/${name}`));
  };
  write(
    "apps/phone/package.json",
    JSON.stringify({ name: "@x/phone", scripts: { test: "node scripts/own-same-test.mjs" } }),
  );
  write("apps/desk/package.json", JSON.stringify({ name: "@x/desk", scripts: {} }));
  let wired = wiredIn();
  assert.deepEqual(same.map(wired), [[], [], [], []], "Nothing names these in either package yet");
  assert.deepEqual(wired("own-same-test.mjs"), ["phone"], "A package script runs in its package");

  manifest.scripts.same =
    "pnpm --filter @x/desk exec node scripts/filter-same-test.mjs && cd apps/phone && node scripts/cd-same-test.mjs && node ../../scripts/run-task.mjs desk same";
  write("package.json", JSON.stringify(manifest));
  write(
    "scripts/tasks/desk.json",
    JSON.stringify({ cwd: "apps/desk", tasks: { same: [["node", "scripts/task-same-test.mjs"]] } }),
  );
  write(
    ".github/workflows/same.yml",
    "steps:\n  - run: node scripts/step-same-test.mjs\n    working-directory: apps/phone\n",
  );
  wired = wiredIn();
  assert.deepEqual(
    same.map(wired),
    [["desk"], ["phone"], ["desk"], ["phone"]],
    "--filter, cd, a task's cwd and working-directory each pick one package",
  );

  // Dropping either one of a pair leaves only that one unwired.
  write("apps/phone/package.json", JSON.stringify({ name: "@x/phone", scripts: {} }));
  write(
    "apps/desk/package.json",
    JSON.stringify({ name: "@x/desk", scripts: { test: "node scripts/own-same-test.mjs" } }),
  );
  assert.deepEqual(wiredIn()("own-same-test.mjs"), ["desk"]);
  write(
    "apps/phone/package.json",
    JSON.stringify({ name: "@x/phone", scripts: { test: "node scripts/own-same-test.mjs" } }),
  );
  assert.deepEqual(wiredIn()("own-same-test.mjs"), ["phone", "desk"]);

  // The real repository is clean, so a new unwired test fails on its own.
  const real = findUnwiredTests(fileURLToPath(new URL("../", import.meta.url)));
  assert.deepEqual([real.unwired, real.stale], [[], []]);
  // The private repository has about 200 test files and its public export 16.
  assert(real.tests > 10, "The check must still find the repository's tests");
  console.log(
    "PASS: direct, workspace, workflow and indirect references, same-name tests told apart by package, unreached files, exceptions, stale exceptions and the real repository",
  );
} finally {
  fs.rmSync(root, { recursive: true, force: true });
}
