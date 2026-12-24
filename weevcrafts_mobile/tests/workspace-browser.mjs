import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import path from 'node:path';

const require = createRequire(import.meta.url);
const { chromium } = require(process.env.WEEVCRAFTS_PLAYWRIGHT || 'playwright');
const origin = process.env.WEEVCRAFTS_EXPO_ORIGIN || 'http://127.0.0.1:8084';
const browser = await chromium.launch({ args: ['--disable-dev-shm-usage'] });
const viewportWidth = Number(process.env.WEEVCRAFTS_VIEWPORT_WIDTH || 390);
const viewportHeight = Number(process.env.WEEVCRAFTS_VIEWPORT_HEIGHT || 844);
const page = await browser.newPage({ viewport: { width: viewportWidth, height: viewportHeight } });
const exceptions = [];
page.on('pageerror', (error) => exceptions.push(error.message));

const users = {
  shopper_a: ['customer', 1, 'First Shopper'],
  shopper_b: ['customer', 2, 'Second Shopper'],
  maker_a: ['seller', 3, 'Example Maker'],
  courier_a: ['shipping_support', 4, 'Support Operator'],
  staff_a: ['admin', 5, 'Marketplace Operator'],
  owner_a: ['super_admin', 6, 'Platform Owner'],
};
const tokens = new Map();
let roleChanged = false;
let cart = [];
const product = {
  id: 101, variant_id: 201, sku: 'MUG-201', slug: 'woven-mug', name: 'Woven Mug', brand: 'Example Maker',
  description: '', category_slug: 'gifts', category_name: 'Gifts', delivery_label: '', image_url: '/assets/images/customer/ceramic-mugs.webp',
  price_cents: 50000, compare_at_cents: 0, has_compare_at: false, rating: 0, review_count: 0, available: 4, swatches: null,
};
const order = { id: 30, order_number: 'WC-300', status: 'shipped', total_cents: 106500 };
const categories = [
  { slug: 'home', name: 'Home', description: '', image_url: '', display_order: 1, show_in_navigation: true, product_count: 4 },
  { slug: 'fashion', name: 'Fashion', description: '', image_url: '', display_order: 2, show_in_navigation: true, product_count: 3 },
  { slug: 'gifts', name: 'Gifts', description: '', image_url: '', display_order: 3, show_in_navigation: true, product_count: 2 },
];
const makers = [{ id: 11, name: 'Example Maker', location: 'Pune', story: 'Made in small batches.', technique: 'Hand thrown', portrait_url: '/assets/images/customer/maker-mithila.webp', product_count: 4, rating: '4.8', following: false, follower_count: 22 }];
const bootstrap = {
  featured_products: [product],
  categories,
  hero_slides: [{ id: 'textiles', kicker: 'THE TEXTILE EDIT', title: 'Handwoven in India', text: 'Quiet colour, patient hands and pieces made to last.', image: '/assets/images/customer/textiles-banner.webp', alt: 'Handwoven textiles', button: { label: 'Shop textiles', url: '/products?category=fashion' } }],
  hero_motion: { manual: true },
  settings: {},
  config: { firebase_enabled: false, checkout_enabled: true, payment_mode: 'local', razorpay_key_id: '', no_payment_demo: true, local_mode: true },
  session: { authenticated: true, cart_count: 0 },
};
const auditDir = process.env.WEEVCRAFTS_CUSTOMER_AUDIT_DIR;
const capture = async (name) => {
  if (!auditDir) return;
  await page.waitForTimeout(700);
  const outputName = name.replace(/-390(?=\.png$)/, `-${viewportWidth}`);
  await page.screenshot({ path: path.join(auditDir, outputName), fullPage: false });
};

await page.route('**/api/v1/**', async (route) => {
  const request = route.request();
  const path = new URL(request.url()).pathname;
  const token = request.headers().authorization?.replace(/^Bearer /, '');
  const current = tokens.get(token);
  const [role, uid] = current || [];
  const ok = (data) => route.fulfill({ json: { data } });
  const deny = (status, code, message) => route.fulfill({ status, json: { error: { code, message } } });

  if (path === '/api/v1/products') return ok([product]);
  if (path === '/api/v1/products/woven-mug') return ok(product);
  if (path === '/api/v1/search') return route.fulfill({ json: { data: [product], total: 1 } });
  if (path === '/api/v1/mobile/public/bootstrap') return ok(bootstrap);
  if (path === '/api/v1/mobile/public/makers') return ok(makers);
  if (path === '/api/v1/mobile/public/categories') return ok(categories);
  const endpoint = path.replace(/^\/api\/v1\/mobile/, '');
  if (endpoint === '/auth/login') {
    const { identifier, password } = request.postDataJSON();
    const user = Object.hasOwn(users, identifier) && users[identifier];
    if (!user || password !== 'test password') return deny(401, 'INVALID_CREDENTIALS', 'Email/username or password is incorrect.');
    const [role, id, display_name] = user;
    const idToken = 'test-token-' + id;
    tokens.set(idToken, user);
    return ok({
      authenticated: true, token: idToken, expires_at: new Date(Date.now() + 300_000).toISOString(),
      capabilities: { role }, user: { id, roles: [role], display_name },
    });
  }
  if (!role) return deny(401, 'UNAUTHENTICATED', 'Sign in to continue.');
  if (endpoint === '/auth/logout') {
    tokens.delete(token);
    return ok({ status: 'signed_out' });
  }
  if (roleChanged) return deny(403, 'ROLE_CHANGED', 'Sign in again.');

  if (endpoint === '/cart' || endpoint === '/cart/items') {
    assert.equal(role, 'customer');
    if (request.method() !== 'GET') {
      const line = { product_name: product.name, variant_name: '', available: 4, ...request.postDataJSON() };
      line.line_total_cents = 50000 * line.quantity;
      cart = line.quantity ? [line] : [];
    }
    const items = uid === 1 ? cart : [];
    return ok({ items, subtotal_cents: items[0]?.line_total_cents ?? 0 });
  }
  if (endpoint === '/customer/wishlist') return ok([{ product_id: product.id, variant_id: product.variant_id, slug: product.slug, name: product.name, brand: product.brand, image_url: product.image_url, price_cents: product.price_cents, available: product.available }]);
  if (endpoint === '/checkout/quote') {
    assert.equal(uid, 1);
    assert.deepEqual(request.postDataJSON(), { postal_code: '411001', delivery_speed: 'standard' });
    return ok({ subtotal_cents: 100000, shipping_cents: 6500, total_cents: 106500, available: true,
      delivery_shipments: [{ variant_id: 201, included_with_variant_id: 201, shipping_savings_cents: 6500 }] });
  }
  if (endpoint === '/customer/orders') return ok(uid === 1 ? [order] : []);
  if (endpoint === '/customer/orders/WC-300') return ok({ detail: { ...order,
    items: [{ product_name: 'Woven Mug', quantity: 2, sku: product.sku }],
    packages: [{ id: 7, status: 'shipped', courier: 'Example Courier', awb: 'AWB-7' }] } });
  if (endpoint === '/seller/fulfillment') {
    assert.equal(role, 'seller');
    return ok({ Orders: [{ ID: 1, Number: 'WC-300', Status: 'paid', SellerStage: 'packing' }] });
  }
  if (endpoint === '/seller/packaging') {
    assert.equal(role, 'seller');
    return ok({ Options: [{ ID: 201, Product: 'Woven Mug', SKU: 'MUG-201', Measured: true }] });
  }
  if (endpoint === '/seller/packaging/fit') {
    assert.equal(role, 'seller');
    assert.deepEqual(request.postDataJSON(), { first_variant_id: 201, second_variant_id: 201 });
    return ok({ Box: { carton_id: 1, carton_name: 'Small carton', outside_mm: { L: 200, W: 140, H: 110 },
      weight_grams: 550, items: { 201: 2 } }, Pickup: 'Pune shop' });
  }
  if (endpoint === '/ops/dashboard') return ok({ open_tickets: 2, pending_settlements: 1 });
  if (endpoint === '/ops/support') return ok([{ ID: 80, TicketNumber: 'CS-80', Subject: 'Pickup delay', Status: 'open', Priority: 'normal' }]);
  if (endpoint === '/ops/confirmations') return ok([{ ID: 81, CaseNumber: 'CF-81', SellerName: 'Example Maker', Question: 'Did pickup happen?', Status: 'open' }]);
  if (endpoint === '/ops/orders') return ok([{ ID: 30, OrderNumber: order.order_number, Status: 'shipped', PaymentStatus: 'paid', TotalCents: order.total_cents }]);
  if (endpoint === '/ops/users') {
    assert.equal(role, 'super_admin');
    return ok([{ ID: 1, DisplayName: 'First Shopper', Status: 'active', Roles: ['customer'] }]);
  }
  return deny(404, 'NOT_FOUND', 'Test route is missing.');
});

await page.route('**/assets/images/customer/**', async (route) => {
  const fileName = path.basename(new URL(route.request().url()).pathname);
  const asset = path.resolve('..', 'web', 'assets', 'images', 'customer', fileName);
  return route.fulfill({ path: asset });
});
await page.route('**/assets/images/brand/**', async (route) => {
  const fileName = path.basename(new URL(route.request().url()).pathname);
  const asset = path.resolve('..', 'web', 'assets', 'images', 'brand', fileName);
  return route.fulfill({ path: asset });
});

const button = (name) => page.getByRole('button', { name, exact: true });
const text = (value) => page.getByText(value, { exact: true }).filter({ visible: true }).first().waitFor({ state: 'visible', timeout: 15_000 });
const back = () => page.goBack({ waitUntil: 'commit' });
const signIn = async (id, password = 'test password') => {
  await page.getByLabel('Username or email').fill(id);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await button('Sign in').press('Enter');
};
const signOut = async () => {
  await button('Sign out').click();
  await text('Sign in to WeevCrafts');
};

try {
  await page.goto(origin + '/workspace/users', { waitUntil: 'domcontentloaded', timeout: 120_000 });
  await text('Sign in to WeevCrafts');
  await signIn('shopper_a', 'wrong password');
  await text('Email/username or password is incorrect.');
  await signIn('shopper_a');
  await text('Customer account');
  await capture('account-390.png');
  await button('Browse products').click();
  await capture('home-390.png');
  await page.getByLabel('Explore crafts and makers').click();
  await capture('explore-390.png');
  await page.getByRole('button', { name: 'Open filters', exact: true }).click();
  await capture('filters-390.png');
  await page.getByRole('button', { name: 'Show results', exact: true }).click();
  await page.getByLabel('Home and featured crafts').click();
  await page.getByRole('tab', { name: 'Saved crafts', exact: true }).click();
  await capture('saved-390.png');
  await page.getByLabel('Home and featured crafts').click();
  await page.getByRole('tab', { name: 'My orders', exact: true }).click();
  await capture('orders-tab-390.png');
  await page.getByLabel('Home and featured crafts').click();
  await page.getByText(product.name, { exact: true }).first().click();
  await button('Add to bag').click();
  await text('✓ Added to your bag');
  await button('View shopping bag').click();
  await button('Increase quantity of Woven Mug').click();
  await text('Quantity 2 · ₹1,000');
  await button('Delivery estimate and coupon').click();
  await page.getByLabel('Delivery PIN code').fill('411001');
  await button('Check PIN & coupon').click();
  await text('You save ₹65 on delivery by shipping items together.');
  await text('Eligible items ship together at no extra delivery charge.');
  await back();
  await back();
  await page.getByLabel('Account', { exact: true }).click();
  await button('Orders').click();
  await button('View order WC-300').click();
  await text('Example Courier AWB-7');
  await back();
  await page.goto(origin + '/account', { waitUntil: 'domcontentloaded' });
  await signIn('shopper_a');
  await text('Customer account');
  await button('Orders').click();
  await capture('orders-390.png');
  await page.goto(origin + '/account', { waitUntil: 'domcontentloaded' });
  await signIn('shopper_a');
  await signOut();

  await signIn('shopper_b');
  await button('Shopping bag').click();
  await text('Your bag is waiting');
  await back();
  await signOut();

  await signIn('maker_a');
  await text('Studio tools');
  await page.getByRole('tab',{name:'Orders',exact:true}).click();
  await text('WC-300');
  await back();
  await button('Box fit').click();
  await button('Woven Mug · MUG-201').click();
  await button('Woven Mug · MUG-201').click();
  await button('Check box fit').click();
  await text('Outside 20 × 14 × 11 cm · 550 g packed');
  await back();
  await signOut();

  await signIn('courier_a');
  await text('Shipping support');
  assert.equal(await button('Users & roles').count(), 0);
  assert.equal(await button('Marketplace orders').count(), 0);
  await button('Overview').click();
  await text('Open tickets');
  assert.equal(await page.getByText('Pending settlements').count(), 0);
  await back();
  await button('Support queue').click();
  await text('Pickup delay');
  await back();
  await button('Confirmations').click();
  await text('Did pickup happen?');
  await back();
  await signOut();

  await signIn('staff_a');
  await text('Admin workspace');
  assert.equal(await button('Users & roles').count(), 0);
  await button('Orders').click();
  await text('₹1,065 · Paid');
  await back();
  await signOut();

  await signIn('owner_a');
  await text('Super Admin workspace');
  await button('Users & roles').click();
  await text('First Shopper');
  await back();
  roleChanged = true;
  await button('Support queue').click();
  await text('Your session ended. Sign in again.');
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  assert.deepEqual(exceptions, []);
  if (process.env.WEEVCRAFTS_SCREENSHOT) await page.screenshot({ path: process.env.WEEVCRAFTS_SCREENSHOT });
  console.log('Passed Expo browser journeys for all five roles, account isolation, delivery savings, carton fit, and role revocation.');
} catch (error) {
  console.error(await page.locator('body').innerText(), exceptions);
  throw error;
} finally {
  await browser.close();
}
