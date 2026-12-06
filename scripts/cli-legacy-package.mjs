#!/usr/bin/env node
// Rewrites packages/cli/package.json as remotelink, the npm name of every
// release before 0.9.1. Each release is also published under that name
// (.github/workflows/publish-remotelink.yml), with the commands remotelink
// always had. remotearc has only its own command, so both packages can be
// installed globally side by side. `git checkout packages/cli/package.json`
// puts remotearc back.
import fs from "node:fs";
import { fileURLToPath } from "node:url";

const file = fileURLToPath(new URL("../packages/cli/package.json", import.meta.url));
const pkg = JSON.parse(fs.readFileSync(file, "utf8"));
if (pkg.name !== "remotearc") throw new Error(`Expected the remotearc package, found ${pkg.name}`);
const entry = pkg.bin.remotearc;
pkg.name = "remotelink";
pkg.bin = { remotelink: entry, "remote-link": entry, "remote-arc": entry };
fs.writeFileSync(file, JSON.stringify(pkg, null, 2) + "\n");
console.log(`packages/cli/package.json is now remotelink ${pkg.version}`);
