# The Agent's npm package: remotearc

From 0.9.1, the Agent's npm package is `remotearc`. Every release up to 0.9.0
was published only as `remotelink`, so each new release is published under
both names, from the same build, by `.github/workflows/publish-remotelink.yml`.

| What                                        | Name                                                              |
| ------------------------------------------- | ----------------------------------------------------------------- |
| npm package that people install             | `remotearc` (command `remotearc`)                                 |
| npm package kept for commands people saved  | `remotelink` (commands `remotelink`, `remote-link`, `remote-arc`) |
| Native binary, Homebrew formulas, installer | `remotelink`, unchanged                                           |
| GitHub release tags and assets              | `remotelink-v<version>`, unchanged                                |

## Why the tags and the binary keep their name

Agents already installed find updates by the tag and asset names
`remotelink-v<version>` (`apps/agent/internal/agent/update.go`), and the npm
launcher downloads the native binary from the same release. Renaming them
would strand every Agent before 0.9.1. The Homebrew formula and the native
installer install a binary named `remotelink`, and MCP client configurations
written by earlier Agents start it by that name.

## Which name a command uses

- A command for the newest release uses `npx remotearc@latest`.
- A command for an exact release asks `agentPackageAt(version)`
  (`packages/protocol/src/agent-package.ts`) in TypeScript and
  `release.NPMPackage(version)` in the Agent: releases before 0.9.1 exist only
  as `remotelink`.
- The Agent recognizes both packages in an MCP client's configuration
  (`apps/agent/internal/mcpregistration`).

`remotearc` declares only its own command, so `npm install -g remotearc` works
next to an older global `remotelink` without a command conflict.

## Publishing

Each name needs its own trusted publisher on npm. The workflow publishes
`remotearc` first, then rewrites `packages/cli/package.json` as `remotelink`
(`scripts/cli-legacy-package.mjs`) and publishes again. A version already on
npm under one name is skipped, so a rerun publishes only the missing one.

Before the first release as `remotearc`, an owner of the npm account:

1. Publishes the first version of `remotearc` from their own account, since
   npm configures trusted publishing only for a package that exists.
2. Adds the trusted publisher, with npm 11.15.0 or later and two-factor
   authentication:

   ```bash
   npm trust github remotearc --file publish-remotelink.yml \
     --repo Remote-Arc/remote-arc --env production --allow-publish
   ```

3. Checks that `remotelink` still has the same trusted publisher
   (`npm trust list remotelink`).

`scripts/public-device-smoke.mjs` runs both packages after a release from
0.9.1 on.
