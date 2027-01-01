import js from "@eslint/js";
import { defineConfig } from "eslint/config";
import prettier from "eslint-config-prettier/flat";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

const runtimeGlobals = {
  ...globals.node,
  ...globals.browser,
  ...globals.worker,
  ...globals.serviceworker,
  ...globals.webextensions,
};
const unused = {
  argsIgnorePattern: "^_",
  varsIgnorePattern: "^_",
  caughtErrors: "none",
  ignoreRestSiblings: true,
};

// The shared button is type="button" unless told otherwise, so one that
// replaces a form's plain <button> would look right and send nothing.
const idleButton = {
  selector:
    'JSXOpeningElement[name.name=/^(Icon)?Button$/]:not(:has(JSXAttribute[name.name="onClick"])):not(:has(JSXAttribute[name.name="type"])):not(:has(JSXSpreadAttribute))',
  message: 'This button does nothing: give it onClick, or type="submit" in a form.',
};

// React's own lazy() shows an error when a release has taken the view's files away.
const bareLazy = {
  selector: 'CallExpression:matches([callee.name="lazy"], [callee.property.name="lazy"])',
  message: "Use lazyView from lib/lazy-view.ts.",
};

// Arc's chat is built into the desktop app too, with these modules swapped
// for the app's own (apps/desktop/vite.config.ts): a request, a change to the
// address or a page left any other way would skip them there.
/** A request from a page the desktop app builds goes through arcFetch. */
const arcFetchOnly = [
  {
    selector: 'CallExpression[callee.name="fetch"]',
    message: "Use arcFetch from lib/arc-fetch.ts.",
  },
  {
    selector:
      'CallExpression[callee.property.name="fetch"][callee.object.name=/^(window|globalThis|self)$/]',
    message: "Use arcFetch from lib/arc-fetch.ts.",
  },
];

const arcOwnWay = [
  ...arcFetchOnly,
  {
    selector: 'MemberExpression[object.name="history"][property.name=/^(pushState|replaceState)$/]',
    message: "Use writeAddress from lib/arc-address.ts.",
  },
  {
    selector: 'MemberExpression[property.name=/^(assign|replace)$/][object.name="location"]',
    message: "Use leaveFor from lib/arc-address.ts.",
  },
  {
    selector:
      'MemberExpression[property.name=/^(assign|replace)$/][object.property.name="location"]',
    message: "Use leaveFor from lib/arc-address.ts.",
  },
];

const input = (type) =>
  `JSXOpeningElement[name.name="input"]:has(JSXAttribute[name.name="type"][value.value="${type}"])`;
const browserControls = [
  { selector: input("checkbox"), message: "Use Checkbox from components/choice.tsx." },
  { selector: input("radio"), message: "Use Radio from components/choice.tsx." },
  { selector: input("number"), message: "Use NumberField from components/number-field.tsx." },
  { selector: input("date"), message: "Use DateField from components/date-field.tsx." },
  { selector: input("time"), message: "Use TimeField from components/time-field.tsx." },
  {
    selector: input("datetime-local"),
    message: "Use DateTimeField from components/date-time-field.tsx.",
  },
  {
    selector: 'JSXOpeningElement[name.name="select"]',
    message: "Use SelectField from components/select-field.tsx.",
  },
  { selector: input("range"), message: "Use Slider from components/slider.tsx." },
  {
    selector: input("file") + ':not(:has(JSXAttribute[name.name="hidden"]))',
    message:
      "Use FileDrop from components/file-drop.tsx, or hide it behind a button or a line of a menu.",
  },
  {
    selector:
      'JSXElement[openingElement.name.name="summary"]:not(:has(JSXIdentifier[name="FoldArrow"]))',
    message:
      "Use Fold from components/fold.tsx, or end the summary with its FoldArrow in a long document.",
  },
  {
    selector: 'JSXOpeningElement[name.name="video"] > JSXAttribute[name.name="controls"]',
    message: "Use VideoPlayer from components/video-player.tsx.",
  },
  {
    // A frame's title is its name for a screen reader, and shows nothing.
    selector:
      'JSXOpeningElement[name.name=/^[a-z]/]:not([name.name="iframe"]) > JSXAttribute[name.name="title"]',
    message: "Use data-hint (components/hints.tsx), and only for what the page says elsewhere too.",
  },
];

export default defineConfig(
  {
    ignores: [
      "**/node_modules/**",
      "**/dist/**",
      "**/.wrangler/**",
      "work/**",
      "coverage/**",
      "packages/skills/vendor/**",
      ".agents/**",
      ".claude/**",
      ".gemini/**",
      "skills/**",
      "**/*.generated.*",
      "apps/ui/public/downloads/**",
    ],
  },
  {
    files: ["**/*.{js,mjs,cjs}"],
    extends: [js.configs.recommended],
    languageOptions: { globals: runtimeGlobals },
    rules: {
      "no-empty": ["error", { allowEmptyCatch: true }],
      "no-unused-vars": ["error", unused],
    },
  },
  {
    // JavaScript for Automation run by osascript on macOS: ObjC and $ are the
    // bridge, and osascript calls run().
    files: ["apps/agent/internal/desktop/mac_scripts/*.js"],
    languageOptions: { globals: { ObjC: "readonly", $: "readonly" } },
    rules: { "no-unused-vars": ["error", { ...unused, varsIgnorePattern: "^(_|run$)" }] },
  },
  {
    files: ["**/*.{ts,tsx}"],
    extends: [js.configs.recommended, tseslint.configs.recommended],
    languageOptions: { globals: runtimeGlobals },
    rules: {
      // TypeScript resolves Worker/browser types; ESLint handles runtime rules.
      "no-undef": "off",
      "no-empty": ["error", { allowEmptyCatch: true }],
      // Existing provider payloads and fixture adapters are deliberately dynamic.
      "@typescript-eslint/no-explicit-any": "off",
      "@typescript-eslint/no-unused-vars": ["error", unused],
      "@typescript-eslint/no-unused-expressions": [
        "error",
        { allowShortCircuit: true, allowTernary: true },
      ],
    },
  },
  {
    files: ["apps/ui/src/**/*.{ts,tsx}"],
    plugins: { "react-hooks": reactHooks },
    rules: { "react-hooks/rules-of-hooks": "error" },
  },
  {
    files: ["apps/ui/src/**/*.tsx"],
    rules: { "no-restricted-syntax": ["error", idleButton, bareLazy] },
  },
  {
    // One look for every control (docs/design/): the browser's own is drawn in
    // components/ alone, and everything else uses what is there.
    files: ["apps/ui/src/**/*.{ts,tsx}"],
    ignores: ["apps/ui/src/components/**"],
    rules: { "no-restricted-syntax": ["error", idleButton, bareLazy, ...browserControls] },
  },
  {
    files: ["apps/ui/src/features/arc/**/*.{ts,tsx}", "apps/ui/src/hooks/arc/**/*.{ts,tsx}"],
    rules: {
      "no-restricted-syntax": ["error", idleButton, bareLazy, ...browserControls, ...arcOwnWay],
    },
  },
  {
    // The Routines page is built into the desktop app too (apps/desktop/src/features/dashboard-pages),
    // where a request goes with the app's token. Its address works in the app's window as it is.
    files: [
      "apps/ui/src/features/routines/**/*.{ts,tsx}",
      "apps/ui/src/hooks/routines/**/*.{ts,tsx}",
    ],
    rules: {
      "no-restricted-syntax": ["error", idleButton, bareLazy, ...browserControls, ...arcFetchOnly],
    },
  },
  {
    // A question is asked with useConfirm or useAskText (hooks/use-confirm.ts).
    files: ["apps/ui/src/**/*.{ts,tsx}"],
    rules: { "no-alert": "error" },
  },
  // Formatting has one owner: Prettier. Semantic ESLint rules stay enabled.
  prettier,
);
