import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require(process.env.WEEVCRAFTS_PLAYWRIGHT || 'playwright');
const origin = process.env.WEEVCRAFTS_EXPO_ORIGIN || 'http://127.0.0.1:8084';
const browser = await chromium.launch({ args: ['--disable-dev-shm-usage'] });
const page = await browser.newPage({ viewport: { width: Number(process.env.WEEV_WIDTH || 390), height: 844 } });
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
let populated = false;
const product = {
  id: 101, variant_id: 201, sku: 'MUG-201', slug: 'woven-mug', name: 'Woven Mug', brand: 'Example Maker',
  description: '', category_slug: 'gifts', category_name: 'Gifts', delivery_label: '', image_url: '',
  price_cents: 50000, compare_at_cents: 0, has_compare_at: false, rating: 0, review_count: 0, available: 4, swatches: null,
};
const order = { id: 30, order_number: 'WC-300', status: 'shipped', total_cents: 106500 };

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

  if (endpoint === '/seller/fulfillment' && new URL(request.url()).searchParams.has('order_number')) {
    return ok({Number:'WC-300', Status:'paid',Sellers:[{SellerID:3,Status:'packing',Revision:1}],
      Lines:[{ID:1,Quantity:2,Cancelled:1,Name:'Mug'}],Packages:[{ID:1,Status:'created',CancellationRequested:true}]});
  }
  if (endpoint === '/ops/delivery-exceptions' && populated) return ok([{OrderNumber:'WC-123',Kind:'pickup_missed',SellerID:4,OrderID:10,CanResolve:true}]);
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
  if (endpoint === '/seller/profile') return ok({display_name:'Clay & Co.',status:'active'});
  if (endpoint === '/seller/analytics') return ok({gross_cents:2468000,orders_count:32,units_sold:40,days:7,top_products:null});
  if (endpoint === '/seller/inventory') return ok([{VariantID:2,ProductName:'Floral mug set',SKU:'MUG-201',AvailableQuantity:2,ReservedQuantity:1,Status:'active'}]);
  if (endpoint === '/seller/earnings') return ok({summary:{GrossSalesCents:10000,UnitsSold:2,DeliveredOrders:1},open_net_cents:5000,settlements:null});
  if (endpoint === '/ops/insights') return ok({revenue_trend:null,role_distribution:null});
  if (endpoint === '/ops/system-health') return ok({jobs:null,probes:{}});
  if (endpoint === '/ops/brands') return ok({Records:null});
  if (endpoint === '/ops/finance') return ok({ledger:null,refunds:null,failed_payments:null});
  if (endpoint === '/ops/categories') return ok({categories:null});
  if (endpoint === '/notifications') return ok({items:null});
  if (request.method()==='GET') return ok(null);
  return deny(404, 'NOT_FOUND', 'Test route is missing.');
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


page.setDefaultTimeout(6000);
const visit = async(section, name, role='button')=>{
  console.log(section);
  await page.getByRole(role,{name,exact:true}).last().click();
  await page.waitForURL(url=>url.pathname.endsWith('/'+section));
  await page.waitForTimeout(420);
  await page.getByText('Loading workspace',{exact:true}).first().waitFor({state:'hidden'});
  assert.doesNotMatch(await page.locator('body').innerText(),/This screen could not load|Uncaught Error|Unmatched Route/);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  if(process.env.WEEV_SHOTS) await page.screenshot({path:process.env.WEEV_SHOTS+'/'+section+'.png'});
  if(section==='deliveryExceptions') await text(populated ? 'WC-123':'No open delivery exceptions.');
  if(section==='fulfillment'){
    await button('View fulfillment WC-300').click();
    await text('Hold handover. A package cancellation is under review.');
    await text('Qty 2 · 1 cancelled');
    assert.equal(await button('Mark ready to ship').count(),0);
    await back();
    await text('Open fulfillment');
  }
  if(section==='sellerSetup'){
    await button('Edit studio profile').press('Enter');
    await text('Save studio profile');
  }
  if(section==='sellerCatalog'){
    await button('New listing').press('Enter');
    await text('Product title');
    await back();
    await text('My listings');
  }
  if (role==='tab') await page.getByRole('tab',{name:'More',exact:true}).last().click(); else await back();
  await page.waitForURL('**/account');
};
try {
  await page.goto(origin+'/account',{waitUntil:'domcontentloaded',timeout:120000});
  if (!process.env.SELLER_ONLY) {
  await signIn('owner_a');
  await text('Super Admin workspace');
  for(const [id,name] of Object.entries({
  "overview": "Operations overview",
  "marketplaceOrders": "Marketplace orders",
  "support": "Support queue",
  "confirmations": "Seller confirmations",
  "deliveryExceptions": "Delivery exceptions",
  "opsReturns": "Returns queue",
  "sellers": "Sellers",
  "catalogModeration": "Approvals",
  "reviewsModeration": "Review moderation",
  "opsInventory": "Marketplace inventory",
  "finance": "Finance",
  "paymentReviews": "Payment reviews",
  "settlements": "Seller settlements",
  "brands": "Brands",
  "coupons": "Coupons & promos",
  "customers": "Customers directory",
  "insights": "Insights & reports",
  "users": "Users & roles",
  "categories": "Categories",
  "commissions": "Commission rules",
  "fulfillmentSetup": "Fulfillment setup reviews",
  "shippingReadiness": "Shipping readiness matrix",
  "readiness": "Checkout readiness",
  "settings": "Platform settings",
  "emails": "Email delivery history",
  "audit": "Audit log",
  "systemHealth": "System health",
  "profile": "Profile & security",
  "notifications": "Notifications",
  "sessions": "Active sessions"
})) await visit(id,name);
  populated=true;
  await visit('deliveryExceptions','Delivery exceptions');
  await signOut(); }
  await signIn('maker_a');
  await text('Studio tools');
  for(const [id,name] of Object.entries({ 'workspace-home':'Studio',fulfillment:'Orders',sellerCatalog:'Products',sellerEarnings:'Earnings'})) await visit(id,name,'tab');
  for(const [id,name] of Object.entries({sellerInventory:'Stock levels',sellerSetup:'Studio profile',sellerConfirmations:'Confirmations',sellerSupport:'Support cases',sellerReturns:'Returns & claims',sellerAnalytics:'Store analytics',profile:'My profile & password',notifications:'Notifications',sessions:'Devices & sessions',privacy:'Privacy centre'})) await visit(id,name);
  await button('Box fit').click();
  await button('Woven Mug · MUG-201').click();
  await button('Woven Mug · MUG-201').click();
  await button('Check box fit').click();
  await text('Outside 20 × 14 × 11 cm · 550 g packed');
  assert.deepEqual(exceptions, []);
  console.log('Passed all staff routes');
} catch (error) {
  console.error(await page.locator('body').innerText(), exceptions);
  throw error;
} finally {
  await browser.close();
}
