module.exports = {
  root: true,
  parser: '@typescript-eslint/parser',
  parserOptions: {project: './e2e/tsconfig.json', tsconfigRootDir: __dirname},
  plugins: ['@typescript-eslint'],
  rules: {
    '@typescript-eslint/no-floating-promises': 'error',
    '@typescript-eslint/no-misused-promises': 'error',
  },
};
