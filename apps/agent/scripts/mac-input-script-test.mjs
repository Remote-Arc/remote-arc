// The Agent's Mac input script (apps/agent/internal/desktop/mac_scripts/input.js),
// run with a stand-in for CoreGraphics and the clipboard that records each
// event it posts. A key that carries a modifier's flag leaves macOS holding
// that modifier until the modifier's own key comes up, so every modifier
// pressed here must be released, and nothing posted after may carry a flag:
// otherwise Return after a pasted address is Command-Return.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";

const source = readFileSync(
  new URL("../internal/desktop/mac_scripts/input.js", import.meta.url),
  "utf8",
);

const COMMAND = 0x100000;
const SHIFT = 0x20000;
const MODIFIER_KEYS = new Set([55, 56, 58, 59]);

/** Runs one batch of operations; returns the posted events in order. */
function runBatch(ops) {
  const posted = [];
  const made = (kind, fields) => ({ kind, flags: undefined, ...fields });
  const items = [];
  const board = {
    get pasteboardItems() {
      return { count: items.length, objectAtIndex: (i) => items[i] };
    },
    get clearContents() {
      items.length = 0;
      return true;
    },
    setStringForType() {},
    writeObjects() {},
  };
  const $ = (value) => value;
  Object.assign($, {
    CGEventCreate: () => made("probe", {}),
    CGEventGetLocation: () => ({ x: 0, y: 0 }),
    CGEventCreateKeyboardEvent: (_source, code, down) => made("key", { code, down }),
    CGEventCreateMouseEvent: (_source, type, at) => made("mouse", { type, at }),
    CGEventCreateScrollWheelEvent2: () => made("wheel", {}),
    CGEventSetIntegerValueField() {},
    CGEventSetFlags(event, flags) {
      event.flags = flags;
    },
    CGEventPost(_tap, event) {
      posted.push(event);
    },
    NSThread: { sleepForTimeInterval() {} },
    NSPasteboard: { generalPasteboard: board },
    NSPasteboardTypeString: "public.utf8-plain-text",
    NSPasteboardItem: { alloc: { init: {} } },
  });
  const context = vm.createContext({ ObjC: { import() {} }, $, JSON });
  vm.runInContext(source, context);
  const printed = JSON.parse(context.run([JSON.stringify(ops), ""]));
  assert.equal(printed.done, ops.length, "every operation ran");
  return posted;
}

/** Replays the events as macOS tracks modifiers. */
function replay(events) {
  const held = new Set();
  let lastRelease = -1;
  events.forEach((event, i) => {
    assert.notEqual(event.flags, undefined, `event ${i} has its flags set, 0 included`);
    if (event.kind !== "key" || !MODIFIER_KEYS.has(event.code)) return;
    if (event.down) held.add(event.code);
    else {
      assert.ok(held.has(event.code), `the modifier ${event.code} is released after it is pressed`);
      held.delete(event.code);
      lastRelease = i;
    }
  });
  return { held, after: events.slice(lastRelease + 1) };
}

// Pasting text: Command is pressed as its key, V carries it, and Command is
// released before Return goes.
{
  const events = runBatch([
    { op: "text", text: "example.com" },
    { op: "key", code: 36 },
  ]);
  const { held, after } = replay(events);
  assert.equal(held.size, 0, "nothing is held after the paste");
  const v = events.find((e) => e.kind === "key" && e.code === 9 && e.down);
  assert.equal(v.flags, COMMAND, "V carries Command");
  assert.deepEqual(
    after.map((e) => [e.code, e.down, e.flags]),
    [
      [36, true, 0],
      [36, false, 0],
    ],
    "Return after the paste is Return, with no modifier",
  );
}

// A shortcut the Agent turned into press, key and release operations
// (mac_logic.go), then a click and a scroll.
{
  const events = runBatch([
    { op: "press", code: 55, flags: COMMAND },
    { op: "press", code: 56, flags: COMMAND | SHIFT },
    { op: "key", code: 1, flags: COMMAND | SHIFT },
    { op: "release", code: 56, flags: COMMAND },
    { op: "release", code: 55 },
    { op: "key", code: 36 },
    { op: "down", x: 5, y: 5, button: "left", clicks: 1 },
    { op: "up", x: 5, y: 5, button: "left", clicks: 1 },
    { op: "wheel", dy: -2 },
  ]);
  const { held, after } = replay(events);
  assert.equal(held.size, 0, "both modifiers are released");
  assert.equal(after.length, 5, "Return, the click and the scroll come after the release");
  for (const event of after) assert.equal(event.flags, 0, "nothing after carries a modifier");
  const s = events.find((e) => e.kind === "key" && e.code === 1 && e.down);
  assert.equal(s.flags, COMMAND | SHIFT, "the shortcut's key carries its modifiers");
}

console.log(
  "PASS: the Mac input script releases every modifier it presses, including around a paste, and sets every event's flags",
);
