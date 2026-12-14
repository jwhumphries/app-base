import eslintReact from '@eslint-react/eslint-plugin';
import eslint from '@eslint/js';
import pluginQuery from '@tanstack/eslint-plugin-query';
import vitest from '@vitest/eslint-plugin';
import {defineConfig, globalIgnores} from 'eslint/config';
import prettierConfig from 'eslint-config-prettier/flat';
import jsxA11y from 'eslint-plugin-jsx-a11y-x';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import globals from 'globals';
import tseslint from 'typescript-eslint';

const apiOnlyImports = {
  name: '@tanstack/react-query',
  importNames: ['useQuery', 'useMutation', 'useSuspenseQuery'],
  message: 'Server data goes through the query hooks in src/api/.',
};
// eslint-react ports the react-hooks rules; react-hooks keeps them.
const hookRulesOwnedByReactHooks = Object.fromEntries(
  Object.keys(
    eslintReact.configs['disable-conflict-eslint-plugin-react-hooks'].rules,
  ).map(rule => [rule.replace('react-hooks/', '@eslint-react/'), 'off']),
);
const routerDom = {
  name: 'react-router-dom',
  message: 'Import from react-router.',
};

export default defineConfig(
  globalIgnores(['dist/', 'coverage/', '**/*.gen.ts']),

  eslint.configs.recommended,
  tseslint.configs.strictTypeChecked,
  tseslint.configs.stylisticTypeChecked,
  {
    languageOptions: {
      parserOptions: {
        projectService: {
          allowDefaultProject: ['*.config.js', '*.config.ts'],
          defaultProject: 'tsconfig.node.json',
        },
        tsconfigRootDir: import.meta.dirname,
      },
    },
    linterOptions: {
      reportUnusedDisableDirectives: 'error',
    },
    rules: {
      eqeqeq: 'error',
      'no-console': ['error', {allow: ['warn', 'error']}],
      'prefer-arrow-callback': 'error',
      'no-restricted-exports': [
        'error',
        {
          restrictDefaultExports: {
            direct: true,
            named: true,
            defaultFrom: true,
            namedFrom: true,
            namespaceFrom: true,
          },
        },
      ],
      'no-restricted-syntax': [
        'error',
        {
          selector: 'TSEnumDeclaration',
          message: 'Use a string-literal union instead of an enum.',
        },
      ],

      '@typescript-eslint/array-type': ['error', {default: 'array-simple'}],
      '@typescript-eslint/consistent-type-definitions': ['error', 'interface'],
      '@typescript-eslint/consistent-type-imports': [
        'error',
        {fixStyle: 'separate-type-imports'},
      ],
      '@typescript-eslint/no-import-type-side-effects': 'error',
      '@typescript-eslint/switch-exhaustiveness-check': 'error',
      '@typescript-eslint/no-misused-promises': [
        'error',
        {checksVoidReturn: {attributes: false}},
      ],
      '@typescript-eslint/restrict-template-expressions': [
        'error',
        {allowNumber: true},
      ],
      '@typescript-eslint/no-unused-vars': [
        'error',
        {argsIgnorePattern: '^_', varsIgnorePattern: '^_'},
      ],
      '@typescript-eslint/no-non-null-assertion': 'off',
      '@typescript-eslint/no-confusing-void-expression': 'off',
      '@typescript-eslint/non-nullable-type-assertion-style': 'off',
      '@typescript-eslint/no-empty-function': 'off',
      '@typescript-eslint/no-invalid-void-type': 'off',
    },
  },

  {
    files: ['src/**/*.{ts,tsx}'],
    extends: [
      eslintReact.configs['recommended-type-checked'],
      reactHooks.configs.flat['recommended-latest'],
      reactRefresh.configs.vite,
      jsxA11y.configs.recommended,
      pluginQuery.configs['flat/recommended'],
    ],
    languageOptions: {globals: globals.browser},
    rules: {
      ...hookRulesOwnedByReactHooks,
      '@eslint-react/no-array-index-key': 'error',
      '@eslint-react/jsx-no-useless-fragment': 'error',
      '@eslint-react/dom-no-missing-button-type': 'error',
      'no-restricted-globals': [
        'error',
        {name: 'fetch', message: 'Call the API through src/api/client.ts.'},
      ],
      'no-restricted-imports': ['error', {paths: [apiOnlyImports, routerDom]}],
    },
  },
  {
    files: ['src/api/**'],
    rules: {
      'no-restricted-globals': 'off',
      'no-restricted-imports': ['error', {paths: [routerDom]}],
    },
  },
  {
    files: ['src/**/*.test.{ts,tsx}', 'src/test/**'],
    extends: [vitest.configs.recommended],
    rules: {
      'vitest/no-focused-tests': 'error',
      'vitest/no-disabled-tests': 'error',
      'no-restricted-globals': 'off',
      '@typescript-eslint/no-non-null-assertion': 'off',
      '@typescript-eslint/unbound-method': 'off',
      '@typescript-eslint/no-base-to-string': 'off',
      'react-refresh/only-export-components': 'off',
    },
  },

  {
    files: ['*.config.{js,ts}', 'src/**/*.d.ts'],
    rules: {
      'no-restricted-exports': 'off',
    },
  },
  {
    files: ['*.config.{js,ts}'],
    languageOptions: {globals: globals.node},
  },

  prettierConfig,
);
