module.exports = {
  preset: '@react-native/jest-preset',
  setupFiles: ['<rootDir>/jest.setup.js'],
  // Heavy full-screen suites (HQScreen, DetailView) can exceed Jest's 5s default
  // on initial module load under parallel workers.
  testTimeout: 15000,
  // e2e/ has its own runner (e2e/jest.config.e2e.js, Appium/Node); keep it out
  // of the RN unit-test pass.
  // The Appium-driven suites under e2e/__tests__ need a simulator and are run by
  // jest.config.e2e.js. Everything else under e2e/ is ordinary code — the harness's own
  // helpers — and is covered here: it had neither tests nor lint when it leaked a
  // WebDriverAgent for 25 hours (see e2e/setup/reclaim.ts).
  testPathIgnorePatterns: ['/node_modules/', '/e2e/__tests__/', '/e2e/diagnostics/', '/e2e/capture/'],
  // Transform the RN ecosystem + community/navigation packages (they ship ESM/Flow).
  transformIgnorePatterns: [
    // Execute the self-contained browser artifact as shipped. RN Babel would
    // inject helpers outside mobileapp and change the artifact under test.
    '/internal/server/web/trace-model\\.js$',
    'node_modules/(?!(?:jest-)?@?react-native|@react-native-community|@react-native-async-storage|@react-navigation|react-native-.*)/',
  ],
};
