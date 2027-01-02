import path from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import { spawnSync } from "node:child_process";
import { mkdtempSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import {
  goTestFiles,
  goTestWorkers,
  planGoTestParts,
  raceFreeCoreTests,
  runGoTestParts,
  runTogether,
  startCommand,
} from "./task-manifest.mjs";
const root = fileURLToPath(new URL("../", import.meta.url));
// Distribution tests start the ordinary Agent entry point, whose optional
// integrations must never register into the developer's real client profiles.
const clientTempRoot = realpathSync(tmpdir());
const clientProfiles = realpathSync(
  mkdtempSync(path.join(clientTempRoot, "remotearc-device-clients-")),
);
process.env.CODEX_HOME = path.join(clientProfiles, "codex");
process.env.CLAUDE_CONFIG_DIR = path.join(clientProfiles, "claude");
for (const key of [
  "OPENAI_API_KEY",
  "CODEX_API_KEY",
  "CHATGPT_AUTH_TOKEN",
  "ANTHROPIC_API_KEY",
  "CLAUDE_CODE_OAUTH_TOKEN",
  "CLAUDECODE",
])
  delete process.env[key];
process.on("exit", () => {
  if (
    path.dirname(clientProfiles) !== clientTempRoot ||
    !path.basename(clientProfiles).startsWith("remotearc-device-clients-")
  )
    throw new Error("Refusing to clean a client fixture outside its temporary root.");
  rmSync(clientProfiles, { recursive: true, force: true });
});
function run(command, args, options = {}) {
  const r = spawnSync(command, args, {
    cwd: root,
    stdio: "inherit",
    windowsHide: true,
    ...options,
  });
  if (r.error || r.status !== 0)
    throw r.error ?? new Error(command + " failed with exit " + r.status);
}
const directory = path.join(root, "apps/agent");
const coreDirectory = path.join(root, "packages/execution-core");
/** By the project's own Go: another one on this computer may lay out the same line differently. */
function requireFormatted(cwd, folders) {
  const go = spawnSync("go", ["env", "GOROOT"], { cwd, encoding: "utf8", windowsHide: true });
  if (go.error || go.status !== 0) throw go.error ?? new Error("go env failed: " + go.stderr);
  const formatted = spawnSync(path.join(go.stdout.trim(), "bin", "gofmt"), ["-l", ...folders], {
    cwd,
    encoding: "utf8",
    windowsHide: true,
  });
  if (formatted.error || formatted.status !== 0 || formatted.stdout.trim())
    throw formatted.error ?? new Error("Go files need gofmt: " + formatted.stdout);
}
requireFormatted(directory, ["cmd", "internal"]);
requireFormatted(coreDirectory, ["config", "policy", "protocol", "execution"]);
run("go", ["vet", "./..."], { cwd: coreDirectory });
run("go", ["vet", "./..."], { cwd: directory });
// The Core's and the Agent's race tests mostly wait (on timers, processes and
// browsers), so they run at the same time: the job takes as long as the Agent's.
// The Agent's, the longer, prints as it goes, so a job stopped at its time limit
// still shows how far it got; the Core's is printed whole when it ends, so the
// two never mix. All run to the end and every failure is told.
//
// Four of the Core's tests have the delete guard read many thousands of commands
// (raceFreeCoreTests in task-manifest.mjs). All of that is one goroutine reading text,
// with nothing in it for the race detector to find, and the detector makes it 18 times
// slower. They took most of the 10 minutes that Go gives a package, so they run without
// it, every command of them, and every other test runs with it.
//
// browserrunner's tests take most of the Agent's time, nearly all of it waiting
// on a browser, and they run one after another in one process. Its test binary
// is built once and run as one process per test file, four at a time and on a
// Mac one after another (planGoTestParts, goTestWorkers and runGoTestParts in
// task-manifest.mjs). Every test the binary lists runs once, and each part's
// output must show it, or the job fails.
const agentEnv = {
  ...process.env,
  CGO_ENABLED: "1",
  ...(process.env.REMOTEARC_TEST_CC ? { CC: process.env.REMOTEARC_TEST_CC } : {}),
};
const browserRunner = "./internal/browserrunner";
const listed = spawnSync("go", ["list", "./..."], {
  cwd: directory,
  encoding: "utf8",
  windowsHide: true,
});
if (listed.error || listed.status !== 0)
  throw listed.error ?? new Error("go list failed: " + listed.stderr);
const browserRunnerPackage = spawnSync("go", ["list", browserRunner], {
  cwd: directory,
  encoding: "utf8",
  windowsHide: true,
}).stdout.trim();
const agentPackages = listed.stdout
  .split(/\r?\n/)
  .filter((name) => name && name !== browserRunnerPackage);
if (!browserRunnerPackage || agentPackages.length === listed.stdout.trim().split(/\r?\n/).length)
  throw new Error("browserrunner is not among the Agent's packages: " + browserRunnerPackage);
const browserRunnerDirectory = path.join(directory, "internal/browserrunner");
const browserRunnerBinary = path.join(
  clientProfiles,
  process.platform === "win32" ? "browserrunner.test.exe" : "browserrunner.test",
);
function startBrowserRunnerParts() {
  let current = null;
  let stopped = false;
  // Build and list without blocking: the other runs' output is read meanwhile.
  const step = async (command, args, cwd) => {
    current = startCommand({
      command,
      args,
      quiet: "kept",
      options: { cwd, env: agentEnv },
    });
    const { status, error, output } = await current.ended;
    if (error || status !== 0)
      throw error ?? new Error(command + " " + args.join(" ") + ":\n" + output);
    return output.toString("utf8");
  };
  const ended = (async () => {
    await step("go", ["test", "-race", "-c", "-o", browserRunnerBinary, browserRunner], directory);
    const tests = (await step(browserRunnerBinary, ["-test.list", ".*"], browserRunnerDirectory))
      .split(/\r?\n/)
      .filter((name) => /^(Test|Fuzz|Example)/.test(name));
    const parts = planGoTestParts(goTestFiles(browserRunnerDirectory), tests);
    if (stopped) return { status: 1 };
    current = runGoTestParts({
      name: "browserrunner",
      command: browserRunnerBinary,
      // The same limit as the Agent's other packages, for each part.
      args: ["-test.timeout=15m"],
      parts,
      workers: goTestWorkers(),
      options: { cwd: browserRunnerDirectory, env: agentEnv },
    });
    return current.ended;
  })().catch((error) => ({ error }));
  return {
    ended,
    stop: () => {
      stopped = true;
      current?.stop();
    },
  };
}
const raceFree = "^(" + raceFreeCoreTests.join("|") + ")$";
await runTogether([
  {
    name: "Go Core tests",
    command: "go",
    quiet: true,
    args: ["test", "-race", "-count=1", "-skip", raceFree, "./..."],
    options: { cwd: coreDirectory, env: { ...process.env, CGO_ENABLED: "1" } },
  },
  {
    name: "Go Core tests without the race detector",
    command: "go",
    quiet: true,
    args: ["test", "-count=1", "-run", raceFree, "./..."],
    options: { cwd: coreDirectory },
  },
  {
    name: "Go Agent tests",
    command: "go",
    quiet: false,
    // -timeout limits how long each package's tests take in all, not any one
    // test's wait. Go's default of 10 minutes is close for the larger ones.
    args: ["test", "-race", "-count=1", "-timeout=15m", ...agentPackages],
    options: { cwd: directory, env: agentEnv },
  },
  { name: "Go browserrunner tests", start: startBrowserRunnerParts },
]);
const require = createRequire(path.join(root, "packages/cli/package.json"));
run(process.execPath, [
  require.resolve("tsx/cli"),
  path.join(root, "packages/cli/scripts/go-agent-test.ts"),
]);
run(process.execPath, [
  require.resolve("tsx/cli"),
  path.join(root, "packages/cli/scripts/attached-terminal-test.ts"),
]);
run(process.execPath, [
  require.resolve("tsx/cli"),
  path.join(root, "apps/mcp/scripts/go-smoke.ts"),
]);
run(process.execPath, [path.join(root, "scripts/go-device-recovery-test.mjs")]);
run(process.execPath, [path.join(root, "apps/agent/scripts/mac-input-script-test.mjs")]);
