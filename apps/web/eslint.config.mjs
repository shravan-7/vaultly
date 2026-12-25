import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import prettier from "eslint-config-prettier/flat";

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,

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
    ".next/**",
    ".next-e2e/**",
    "test-results/**",
    "playwright-report/**",
    "out/**",
    "build/**",
    "next-env.d.ts",
    // Local audit tooling and throwaway scripts (gitignored).
    "scratch/**",
    "node_modules/**",
    "public/**",
  ]),
]);

export default eslintConfig;
