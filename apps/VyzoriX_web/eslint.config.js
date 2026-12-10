import { dirname, resolve } from "path";
import { fileURLToPath } from "url";
import js from "@eslint/js";
import tseslint from "typescript-eslint";
import reactHooks from "eslint-plugin-react-hooks";
import { vyzo } from "../../tooling/eslint/architecture.mjs";

const __filename = fileURLToPath(import.meta.url);
const __dirname = dirname(__filename);
const projectRoot = resolve(__filename, "..");

export default tseslint.config(
  { ignores: ["dist", "node_modules", ".tsbuildinfo", "mocks/**"] },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ["src/**/*.ts", "src/**/*.tsx"],
    languageOptions: {
      ecmaVersion: 2020,
      sourceType: "module",
      parserOptions: {
        project: "./tsconfig.json",
        tsconfigRootDir: projectRoot,
      },
    },
    plugins: {
      vyzo,
      "react-hooks": reactHooks,
    },
    rules: {
      "vyzo/layer-imports": "error",
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "warn",
      "vyzo/no-react-in-api-client": "error",
      "@typescript-eslint/no-unused-vars": ["error", { argsIgnorePattern: "^_", caughtErrorsIgnorePattern: "^_" }],
      "@typescript-eslint/explicit-function-return-type": "off",
      "@typescript-eslint/no-explicit-any": "warn",
      "no-unused-vars": "off",
      // The comment stripper removes the explanatory comment from a deliberate
      // `catch {}`, so an empty catch is a normal outcome of a build here.
      "no-empty": ["error", { allowEmptyCatch: true }],
    },
  },
);
