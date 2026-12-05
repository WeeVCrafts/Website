const base = require('./customer-layout.config');
const fixtureURL = process.env.WEEVCRAFTS_DELIVERY_FIXTURE_URL;

module.exports = {
  ...base,
  testMatch: ['product-delivery.spec.js'],
  use: { ...base.use, baseURL: fixtureURL || 'http://127.0.0.1:18086' },
  webServer: fixtureURL ? undefined : base.webServer,
  projects: [{ name: 'chromium', use: { browserName: 'chromium' } }],
};
