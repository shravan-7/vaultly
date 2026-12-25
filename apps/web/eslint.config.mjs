import { defineConfig, globalIgnores } from "eslint/config";
import jsxA11y from "eslint-plugin-jsx-a11y";
import reactHooks from "eslint-plugin-react-hooks";
import tseslint from "typescript-eslint";
import prettier from "eslint-config-prettier/flat";

const eslintConfig = defineConfig([
  ...tseslint.configs.recommended,
  reactHooks.configs.flat["recommended-latest"],
  jsxA11y.flatConfigs.recommended,
  {
    rules: {
      // A dialog opens on its first field, and a list that scrolls sideways
      // takes focus so the arrow keys reach it.
      "jsx-a11y/no-autofocus": "off",
      "jsx-a11y/no-noninteractive-tabindex": "off",
      // A table laid out as a grid loses its roles, so they're spelled out.
      "jsx-a11y/no-redundant-roles": "off",
      "jsx-a11y/no-interactive-element-to-noninteractive-role": "off",
      "jsx-a11y/label-has-associated-control": ["error", { depth: 3 }],
      // Menus render their item as a link whose content comes from the item.
      "jsx-a11y/anchor-has-content": "off",
    },
  },

  {
    files: ["**/*.ts", "**/*.tsx"],

    languageOptions: {
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },

    rules: {
      "@typescript-eslint/no-explicit-any": "error",

      "@typescript-eslint/no-floating-promises": "error",

      "@typescript-eslint/consistent-type-imports": [
        "warn",
        { prefer: "type-imports", fixStyle: "inline-type-imports" },
      ],

      "@typescript-eslint/no-non-null-assertion": "error",

      "@typescript-eslint/no-unused-vars": [
        "warn",
        { argsIgnorePattern: "^_", varsIgnorePattern: "^_" },
      ],

      "@typescript-eslint/consistent-type-definitions": ["warn", "interface"],
    },
  },

  {
    rules: {
      "no-console": ["warn", { allow: ["warn", "error"] }],

      "no-unreachable": "error",

      eqeqeq: ["error", "always", { null: "ignore" }],
    },
  },

  {
    ignores: ["lib/zod.ts"],
    rules: {
      "no-restricted-imports": [
        "error",
        { name: "zod", message: "Import z from @/lib/zod, which keeps it within our CSP." },
      ],
    },
  },

  {
    files: ["*.config.mjs", "*.config.js", "*.config.ts", "tailwind.config.*", "postcss.config.*"],
    rules: {
      "no-console": "off",
      "@typescript-eslint/no-require-imports": "off",
    },
  },

  prettier,

  globalIgnores([
    "test-results/**",
    "playwright-report/**",
    "dist/**",
    "dist-e2e/**",
    // Left from when this was a Next.js app (ADR-104).
    ".next*/**",
    // Local audit tooling and throwaway scripts (gitignored).
    "scratch/**",
    "node_modules/**",
    "public/**",
  ]),
]);

export default eslintConfig;
