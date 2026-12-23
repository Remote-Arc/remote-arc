import path from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import { spawnSync } from "node:child_process";
import { mkdtempSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { runTogether } from "./task-manifest.mjs";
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
const formatted = spawnSync("gofmt", ["-l", "cmd", "internal"], {
  cwd: directory,
  encoding: "utf8",
  windowsHide: true,
});
if (formatted.error || formatted.status !== 0 || formatted.stdout.trim())
  throw formatted.error ?? new Error("Go files need gofmt: " + formatted.stdout);
const coreDirectory = path.join(root, "packages/execution-core");
const coreFormat = spawnSync("gofmt", ["-l", "config", "policy", "protocol", "execution"], {
  cwd: coreDirectory,
  encoding: "utf8",
  windowsHide: true,
});
if (coreFormat.error || coreFormat.status !== 0 || coreFormat.stdout.trim()) {
  throw coreFormat.error ?? new Error("Go core files need gofmt: " + coreFormat.stdout);
}
run("go", ["vet", "./..."], { cwd: coreDirectory });
run("go", ["vet", "./..."], { cwd: directory });
// The Core's and the Agent's race tests mostly wait (on timers, processes and
// browsers), so they run at the same time: the job takes as long as the Agent's.
// The Agent's, the longer, prints as it goes, so a job stopped at its time limit
// still shows how far it got; the Core's is printed whole when it ends, so the
// two never mix. Both run to the end and both failures are told.
await runTogether([
  {
    name: "Go Core tests",
    command: "go",
    quiet: true,
    args: ["test", "-race", "-count=1", "./..."],
    options: { cwd: coreDirectory, env: { ...process.env, CGO_ENABLED: "1" } },
  },
  {
    name: "Go Agent tests",
    command: "go",
    quiet: false,
    // -timeout limits how long each package's tests take in all, not any one
    // test's wait. Go's default of 10 minutes is too close for browserrunner,
    // which took 574 seconds on macOS; the job's own 20-minute limit stays.
    args: ["test", "-race", "-count=1", "-timeout=15m", "./..."],
    options: {
      cwd: directory,
      env: {
        ...process.env,
        CGO_ENABLED: "1",
        ...(process.env.REMOTEARC_TEST_CC ? { CC: process.env.REMOTEARC_TEST_CC } : {}),
      },
    },
  },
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
