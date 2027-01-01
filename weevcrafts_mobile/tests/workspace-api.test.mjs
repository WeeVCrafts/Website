import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readSession, requiresSignIn, workspaceRequest } from '../src/api/workspace.ts';
import { canOpenSection, isCompanyRole, workspaceFor } from '../src/features/workspace/roles.ts';
import { cleanDisplayText, formatDisplayBrand, formatINR, localizedSectionTitle, supportedLanguages, translate } from '../src/i18n/index.ts';

const roles = {
  customer: [
    'cart',
    'checkout',
    'orders',
    'wishlist',
    'following',
    'addresses',
    'returns',
    'reviews',
    'payments',
    'customerSupport',
    'profile',
    'notifications',
    'sessions',
    'privacy',
  ],
  seller: [
    'sellerOverview',
    'fulfillment',
    'packaging',
    'sellerCatalog',
    'sellerInternational',
    'sellerInventory',
    'sellerConfirmations',
    'sellerReturns',
    'sellerEarnings',
    'sellerAnalytics',
    'sellerSupport',
    'sellerSetup',
    'profile',
    'notifications',
    'sessions',
    'privacy',
  ],
  shipping_support: [
    'overview',
    'support',
    'confirmations',
    'profile',
    'notifications',
    'sessions',
  ],
  admin: [
    'overview',
    'marketplaceOrders',
    'support',
    'confirmations',
    'deliveryExceptions',
    'opsReturns',
    'sellers',
    'catalogModeration',
    'reviewsModeration',
    'opsInventory',
    'finance',
    'paymentReviews',
    'settlements',
    'brands',
    'coupons',
    'customers',
    'profile',
    'notifications',
    'sessions',
  ],
  super_admin: [
    'overview',
    'marketplaceOrders',
    'support',
    'confirmations',
    'deliveryExceptions',
    'opsReturns',
    'sellers',
    'catalogModeration',
    'reviewsModeration',
    'opsInventory',
    'finance',
    'paymentReviews',
    'settlements',
    'brands',
    'coupons',
    'customers',
    'insights',
    'users',
    'categories',
    'commissions',
    'payoutControls',
    'fulfillmentSetup',
    'shippingReadiness',
    'readiness',
    'settings',
    'emails',
    'audit',
    'systemHealth',
    'internationalCommerce',
    'profile',
    'notifications',
    'sessions',
  ],
};

function session(role) {
  return {
    authenticated: true,
    token: 'test-token',
    expires_at: new Date(Date.now() + 30_000).toISOString(),
    capabilities: { role },
    user: { id: 7, display_name: 'Test Account', roles: [role] },
  };
}

test('each verified login role receives exactly its workspace and protected sections', () => {
  const allSections = new Set(Object.values(roles).flat());
  for (const [role, sections] of Object.entries(roles)) {
    assert.equal(readSession(session(role))?.role, role);
    assert.deepEqual(workspaceFor(role)?.sections, sections);
    for (const section of allSections) {
      assert.equal(canOpenSection(role, section), sections.includes(section), `${role} -> ${section}`);
    }
    assert.equal(canOpenSection(role, 'unknown'), false);
  }
});

test('strict RBAC cross-role denial boundaries hold across all roles', () => {
  // Customers cannot open seller, ops, or super_admin workspaces
  assert.equal(canOpenSection('customer', 'sellerCatalog'), false);
  assert.equal(canOpenSection('customer', 'overview'), false);
  assert.equal(canOpenSection('customer', 'users'), false);

  // Sellers cannot open customer checkout or ops tools
  assert.equal(canOpenSection('seller', 'checkout'), false);
  assert.equal(canOpenSection('seller', 'settlements'), false);
  assert.equal(canOpenSection('seller', 'users'), false);

  // Shipping support cannot touch finance, sellers, or super admin governance
  assert.equal(canOpenSection('shipping_support', 'overview'), true);
  assert.equal(canOpenSection('shipping_support', 'marketplaceOrders'), false);
  assert.equal(canOpenSection('shipping_support', 'finance'), false);
  assert.equal(canOpenSection('shipping_support', 'users'), false);

  // Admin cannot access super_admin governance sections
  assert.equal(canOpenSection('admin', 'settlements'), true);
  assert.equal(canOpenSection('admin', 'users'), false);
  assert.equal(canOpenSection('admin', 'categories'), false);
  assert.equal(canOpenSection('admin', 'commissions'), false);
  assert.equal(canOpenSection('admin', 'settings'), false);
  assert.equal(canOpenSection('admin', 'audit'), false);

  assert.equal(isCompanyRole('shipping_support'), true);
  assert.equal(isCompanyRole('admin'), true);
  assert.equal(isCompanyRole('super_admin'), true);
  assert.equal(isCompanyRole('seller'), false);
  assert.equal(isCompanyRole('customer'), false);
});

test('ambiguous, mismatched, expired and unknown sessions are rejected', () => {
  const customer = session('customer');
  assert.equal(readSession({ ...customer, user: { ...customer.user, roles: ['customer', 'admin'] } }), null);
  assert.equal(readSession({ ...customer, capabilities: { role: 'admin' } }), null);
  assert.equal(readSession({ ...customer, expires_at: '2020-01-01T00:00:00Z' }), null);
  assert.equal(readSession(session('guest')), null);
  assert.equal(readSession(session('constructor')), null);
});

test('mobile requests use the configured shared origin and explicit bearer without cookies', async (t) => {
  const apiOrigin = process.env.EXPO_PUBLIC_API_URL;
  process.env.EXPO_PUBLIC_API_URL = 'https://weevcrafts.example';
  t.after(() => {
    if (apiOrigin === undefined) delete process.env.EXPO_PUBLIC_API_URL;
    else process.env.EXPO_PUBLIC_API_URL = apiOrigin;
  });
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    assert.equal(url, 'https://weevcrafts.example/api/v1/mobile/cart/items');
    assert.equal(options.method, 'PATCH');
    assert.equal(options.credentials, 'omit');
    assert.equal(options.headers.Authorization, 'Bearer test-token');
    assert.deepEqual(JSON.parse(options.body), { variant_id: 15, quantity: 2 });
    return Response.json({ error: { code: 'ROLE_CHANGED', message: 'Sign in again.' } }, { status: 403 });
  });
  await assert.rejects(
    workspaceRequest('/cart/items', {
      token: 'test-token',
      method: 'PATCH',
      body: { variant_id: 15, quantity: 2 },
    }),
    (error) => requiresSignIn(error) && error.message === 'Sign in again.',
  );
});

test('regional language catalog keeps navigation, currency and fallback text usable', () => {
  assert.deepEqual(supportedLanguages.map((language) => language.value), ['en', 'hi', 'te']);
  for (const language of ['en', 'hi', 'te']) {
    assert.notEqual(translate('language', language), 'language');
    assert.match(formatINR(125050, language), /1,250|१,२५०|1,250/);
    for (const sec of ['orders', 'cart', 'returns', 'reviews', 'following', 'payments', 'profile', 'sessions', 'privacy']) {
      assert.notEqual(localizedSectionTitle(sec, language), sec);
    }
  }
  assert.equal(localizedSectionTitle('payments', 'en'), 'Payments');
  assert.equal(localizedSectionTitle('profile', 'en'), 'Profile & security');
  assert.equal(cleanDisplayText('Royal Burgundy Floral Elegance Bouquet ❤️'), 'Royal Burgundy Floral Elegance Bouquet');
  assert.equal(cleanDisplayText('Forever Love Red Rose 🌹'), 'Forever Love Red Rose');
  assert.equal(cleanDisplayText('हस्तनिर्मित दीया ❤️'), 'हस्तनिर्मित दीया');
  assert.equal(formatDisplayBrand('Sari blooms'), 'Sari Blooms');
  assert.equal(formatDisplayBrand("Weaver's Touch"), "Weaver's Touch");
  assert.equal(formatDisplayBrand('WeevCrafts'), 'Weevcrafts');
  assert.equal(translate('missing_key', 'te'), 'missing_key');
});
