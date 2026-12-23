#!/usr/bin/env node
// Fails when a test file can never run. A test counts as wired when a package script,
// task or CI workflow names it, directly or through scripts that those start. A name
// is read from the folder its command runs in, so two packages' tests with the same
// file name are told apart. Inside a reached script, where runners build paths in
// code, a name may be relative to the script's folder, its package or the repository.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { loadTask } from "./task-manifest.mjs";

const WORKSPACES = ["apps", "packages"];
// Every workspace's scripts/ folder is found, not listed, so the check covers the
// same tests in the private repository and in its public export.
const ROOT_SCRIPT_DIRECTORIES = ["scripts", "tools/saas", ".github/scripts"];
const scriptDirectories = (root) => [
  ...WORKSPACES.flatMap((parent) => {
    const full = path.join(root, parent);
    return fs.existsSync(full)
      ? fs
          .readdirSync(full, { withFileTypes: true })
          .filter((entry) => entry.isDirectory())
          .map((entry) => parent + "/" + entry.name + "/scripts")
      : [];
  }),
  ...ROOT_SCRIPT_DIRECTORIES,
];
// A file name, with the folders written before it.
const SCRIPT_PATH = /(?:[\w.@-]+\/)*[\w.@-]+\.(?:mjs|cjs|js|ts|py|sh)\b/g;
const TEST_FILE = /(?:-test|\.test)\.(?:mjs|cjs|js|ts|py)$/;

// Keep a reason beside each entry. An entry that becomes wired fails the check.
export const KNOWN_UNWIRED = new Map([
  [
    "scripts/automatic-client-mcp-job-test.py",
    "Fails intermittently on Windows: its temp directory can still be in use after the job reports no active processes.",
  ],
]);

const posix = (file) => file.split(path.sep).join("/");
const files = (root, directory) => {
  const full = path.join(root, directory);
  return fs.existsSync(full)
    ? fs
        .readdirSync(full, { withFileTypes: true })
        .filter((entry) => entry.isFile())
        .map((entry) => directory + "/" + entry.name)
    : [];
};

/** Workspace folders, by package name where there is one, so `pnpm --filter <name>` resolves. */
function packageFolders(root) {
  const folders = new Map();
  for (const parent of WORKSPACES) {
    const full = path.join(root, parent);
    if (!fs.existsSync(full)) continue;
    for (const name of fs.readdirSync(full)) {
      const manifest = path.join(full, name, "package.json");
      if (!fs.existsSync(manifest)) continue;
      const folder = parent + "/" + name;
      folders.set(JSON.parse(fs.readFileSync(manifest, "utf8")).name || folder, folder);
    }
  }
  return folders;
}

/**
 * A command line names files relative to the folder it runs in. Each part of a
 * `&&` chain runs where the line started, in a folder a `cd` before it moved
 * to, or in the package `pnpm --filter`, `--dir` or `-C` points at.
 */
function commandReferences(text, folder, packages) {
  const references = [];
  let cwd = folder;
  for (const part of text.split(/&&|\|\||;|\||\n/)) {
    const words = part.trim().split(/\s+/);
    if (words[0] === "cd" && words[1]) {
      cwd = path.posix.join(cwd, words[1]);
      continue;
    }
    let base = cwd;
    const pnpm = words.indexOf("pnpm");
    if (pnpm >= 0) {
      for (let i = pnpm + 1; i < words.length - 1; i++) {
        if ((words[i] === "--filter" || words[i] === "-F") && packages.has(words[i + 1]))
          base = packages.get(words[i + 1]);
        if (words[i] === "--dir" || words[i] === "-C") base = path.posix.join(cwd, words[i + 1]);
      }
    }
    for (const name of part.match(SCRIPT_PATH) ?? []) references.push([[base], name]);
  }
  return references;
}

/** The steps of a workflow, each with the folder its `run` starts in. */
function workflowSteps(text) {
  const steps = text.split(/\n(?=\s*- )/);
  return steps.map((step) => ({
    folder: step.match(/^\s*working-directory:\s*["']?([^"'\s]+)/m)?.[1] ?? ".",
    text: step,
  }));
}

function entryPoints(root, packages) {
  const manifests = [
    ["package.json", "."],
    ...[...packages.values()].map((folder) => [folder + "/package.json", folder]),
  ];
  const references = [];
  const tasks = [];
  const addCommands = (text, folder) => {
    references.push(...commandReferences(text, folder, packages));
    for (const [, scope, name] of text.matchAll(
      /(?:run-task\.mjs|pnpm --dir \.\.\/\.\. task)\s+([a-z][a-z0-9-]*)\s+([\w:-]+)/g,
    ))
      tasks.push([scope, name]);
  };
  for (const [file, folder] of manifests)
    for (const script of Object.values(
      JSON.parse(fs.readFileSync(path.join(root, file), "utf8")).scripts ?? {},
    ))
      addCommands(script, folder);
  for (const file of files(root, ".github/workflows"))
    for (const step of workflowSteps(fs.readFileSync(path.join(root, file), "utf8")))
      addCommands(step.text, step.folder);
  const seen = new Set();
  while (tasks.length) {
    const [scope, name] = tasks.pop();
    if (seen.has(scope + " " + name)) continue;
    seen.add(scope + " " + name);
    const task = loadTask(root, scope, name);
    const folder = posix(path.relative(root, task.cwd)) || ".";
    for (const command of task.commands) addCommands(command.join(" "), folder);
  }
  return references;
}

/** Inside a script, a name is relative to its own folder, its package or the repository. */
function fileReferences(root, file, text, packages) {
  const folder = path.posix.dirname(file);
  const owner = [...packages.values()].find((p) => file.startsWith(p + "/")) ?? ".";
  return text
    .split("\n")
    .flatMap((line) =>
      commandReferences(line, folder, packages).map(([[base], name]) => [
        [...new Set([base, owner, "."])],
        name,
      ]),
    );
}

export function findUnwiredTests(root, known = KNOWN_UNWIRED) {
  const packages = packageFolders(root);
  const candidates = scriptDirectories(root).flatMap((directory) => files(root, directory));
  const byPath = new Set(candidates);
  const reached = new Set(),
    pending = entryPoints(root, packages);
  while (pending.length) {
    const [bases, name] = pending.pop();
    for (const base of bases) {
      const file = path.posix.normalize(path.posix.join(base, name));
      if (!byPath.has(file) || reached.has(file)) continue;
      reached.add(file);
      // This file names its exceptions, which must not count as references to them.
      if (file !== "scripts/test-wiring-check.mjs")
        pending.push(
          ...fileReferences(root, file, fs.readFileSync(path.join(root, file), "utf8"), packages),
        );
    }
  }
  const unwired = candidates.filter((file) => TEST_FILE.test(file) && !reached.has(file));
  return {
    unwired: unwired.filter((file) => !known.has(file)),
    stale: [...known.keys()].filter((file) => !unwired.includes(file)),
    tests: candidates.filter((file) => TEST_FILE.test(file)).length,
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const { unwired, stale, tests } = findUnwiredTests(
    fileURLToPath(new URL("../", import.meta.url)),
  );
  for (const file of unwired) console.error("Not run by any package script or workflow: " + file);
  for (const file of stale)
    console.error("Remove from KNOWN_UNWIRED, it is now wired or gone: " + file);
  if (unwired.length || stale.length) process.exit(1);
  console.log(
    `PASS: ${tests - KNOWN_UNWIRED.size} of ${tests} test files are reached from a package script or workflow; ${KNOWN_UNWIRED.size} known exception`,
  );
}
