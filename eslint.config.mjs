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
    // The shared button is type="button" unless told otherwise, so one that
    // replaces a form's plain <button> would look right and send nothing.
    files: ["apps/ui/src/**/*.tsx"],
    rules: {
      "no-restricted-syntax": [
        "error",
        {
          selector:
            'JSXOpeningElement[name.name=/^(Icon)?Button$/]:not(:has(JSXAttribute[name.name="onClick"])):not(:has(JSXAttribute[name.name="type"])):not(:has(JSXSpreadAttribute))',
          message: 'This button does nothing: give it onClick, or type="submit" in a form.',
        },
      ],
    },
  },
  // Formatting has one owner: Prettier. Semantic ESLint rules stay enabled.
  prettier,
);
