#!/bin/bash
# Builds the Windows installer with Tauri's own bundler, from this folder's NSIS
# files and tauri.conf.json, around a desktop app and an Agent that are already
# built: those of a published release, taken out of its installer. The public
# repository has no desktop screens to build the app from, so this is how its
# CI tries the installer (.github/workflows/desktop-installer.yml). It also runs
# on Linux and macOS with makensis installed.
#   $1 apps/desktop/src-tauri   $2 folder with remote-arc-desktop.exe and remotelink.exe
#   $3 an empty work folder     $4 the tauri command, of the version apps/desktop uses
# The installer ends up in $3/src-tauri/target/x86_64-pc-windows-msvc/release/bundle/nsis.
set -euo pipefail
src=$(cd "$1" && pwd); exes=$(cd "$2" && pwd); out=$3; tauri=$4
rm -rf "$out"; mkdir -p "$out/src-tauri/src" "$out/dist"
cp -r "$src/windows" "$src/icons" "$out/src-tauri/"
node -e '
const fs = require("node:fs");
const config = JSON.parse(fs.readFileSync(process.argv[1], "utf8"));
// Nothing to build: the app is already there
config.build = { frontendDist: "../dist" };
fs.writeFileSync(process.argv[2], JSON.stringify(config, null, 2));
' "$src/tauri.conf.json" "$out/src-tauri/tauri.conf.json"
cat > "$out/src-tauri/Cargo.toml" <<'T'
[package]
name = "remote-arc-desktop"
version = "0.0.0"
edition = "2021"
[[bin]]
name = "remote-arc-desktop"
path = "src/main.rs"
T
echo 'fn main(){}' > "$out/src-tauri/src/main.rs"
echo '<html></html>' > "$out/dist/index.html"
t="$out/src-tauri/target/x86_64-pc-windows-msvc/release"; mkdir -p "$t" "$out/src-tauri/binaries"
cp "$exes/remote-arc-desktop.exe" "$t/"
cp "$exes/remotelink.exe" "$out/src-tauri/binaries/remotelink-x86_64-pc-windows-msvc.exe"
# $tauri may be a command and its arguments, such as npx and a package
cd "$out/src-tauri" && $tauri bundle --bundles nsis --target x86_64-pc-windows-msvc
