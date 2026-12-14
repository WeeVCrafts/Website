const { test, expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const BASE = process.env.WEEVCRAFTS_BASE_URL || 'http://127.0.0.1:8080';
const MAILPIT_BASE = process.env.WEEVCRAFTS_MAILPIT_BASE_URL || 'http://127.0.0.1:8025';
const SCREENSHOT_DIR = process.env.WEEVCRAFTS_SCREENSHOT_DIR || path.join(__dirname, '..', '..', 'test-results', 'seller-studio-screenshots');
test.use({ baseURL: BASE });
test.describe.configure({ mode: 'serial' });

const ONE_PIXEL_PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAoAAAAKCAYAAACNMs+9AAAAFUlEQVR42mP8z8BQz0AEYBxVSF+FABJADveWkH6oAAAAAElFTkSuQmCC',
  'base64',
);

function psql(query) {
  const escaped = query.replace(/'/g, "'\\''");
  const cmd = `docker run --rm -v /var/run/docker.sock:/var/run/docker.sock docker:27-cli docker exec weevcrafts-postgres-1 psql -v ON_ERROR_STOP=1 -U wecratfs -d wecratfs -tAc '${escaped}'`;
  return execFileSync('wsl', ['-e', 'bash', '-c', cmd], { encoding: 'utf8', windowsHide: true }).trim();
}

async function loginAs(page, email, password = 'WeeVCrafts-Demo-2026!') {
  const pageRes = await page.goto('/login');
  expect(pageRes.status()).toBe(200);
  await page.locator('#login-email').fill(email);
  await page.locator('#login-password').fill(password);
  await page.locator('[data-backend-auth=login] button[type=submit]').click();
  await page.waitForURL((u) => !u.pathname.startsWith('/login'));
}

async function assertNoHorizontalOverflow(page, label) {
  const dims = await page.evaluate(() => {
    const culprits = [];
    for (const el of document.querySelectorAll('*')) {
      const r = el.getBoundingClientRect();
      if (r.width > 0 && r.right > window.innerWidth + 1) {
        culprits.push(`${el.tagName}.${String(el.className).replace(/\s+/g, '.')}:${Math.round(r.right)}`);
        if (culprits.length >= 6) break;
      }
    }
    return {
      scrollWidth: document.documentElement.scrollWidth,
      innerWidth: window.innerWidth,
      culprits,
    };
  });
  expect(dims.scrollWidth <= dims.innerWidth + 1, `${label}: scrollWidth=${dims.scrollWidth} > innerWidth=${dims.innerWidth} culprits=${JSON.stringify(dims.culprits)}`).toBe(true);
}


test('seller Account combines settings and personal details on desktop and mobile', async ({ page }) => {
  await loginAs(page, 'demo.owner01@weevcrafts.local');
  await page.goto('/seller-admin');
  const sidebar = page.getByRole('navigation', { name: 'Seller portal navigation' });
  await expect(sidebar.getByRole('link', { name: 'Account', exact: true })).toHaveCount(1);
  await expect(sidebar.getByRole('link', { name: /^(Settings|Account profile)$/ })).toHaveCount(0);
  await sidebar.getByRole('link', { name: 'Account', exact: true }).press('Enter');
  await expect(page.getByRole('heading', { name: 'Account', exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Shop Profile', exact: true })).toBeVisible();

  const sections = page.getByRole('navigation', { name: 'Account sections' });
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 844 });
    await sections.getByRole('link', { name: 'Personal & security', exact: true }).press('Enter');
    await expect(sections.getByRole('link', { name: 'Personal & security', exact: true })).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('heading', { name: 'Personal details', exact: true })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Personal saved addresses' })).toBeVisible();
    await expect(page.locator('form[action="/seller-admin/profile"] [name=return_to]')).toHaveValue('/seller-admin/settings?tab=security');
    await assertNoHorizontalOverflow(page, `seller Account at ${width}px`);
    await sections.getByRole('link', { name: 'Pickup addresses', exact: true }).press('Enter');
    await expect(sections.getByRole('link', { name: 'Pickup addresses', exact: true })).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('heading', { name: 'Personal saved addresses' })).toHaveCount(0);
  }

  await page.goto('/seller-admin/profile?notice=Saved');
  await expect(page).toHaveURL(/\/seller-admin\/settings\?notice=Saved&tab=security$/);
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible();
  const form = page.locator('form[action="/seller-admin/profile"]');
  const rejected = await page.request.post('/seller-admin/profile', {
    form: {
      name: 'X', phone: '+919876543210',
      csrf_token: await form.locator('[name=csrf_token]').inputValue(),
      return_to: await form.locator('[name=return_to]').inputValue(),
    },
    maxRedirects: 0,
  });
  expect(rejected.status()).toBe(303);
  await page.goto(rejected.headers().location);
  await expect(page.getByRole('alert').filter({ hasText: 'Enter a name of 2 to 100 characters' })).toBeVisible();

  await page.goto('/seller-admin/account');
  await expect(page).toHaveURL(/\/seller-admin\/settings$/);
  await expect(page.getByRole('heading', { name: 'Shop Profile', exact: true })).toBeVisible();
});



test('seller notification and business settings are readable and keyboard usable', async ({ page }) => {
  test.setTimeout(120000);
  await loginAs(page, 'demo.owner02@weevcrafts.local');
  const savedForms = [];

  try {
    await page.goto('/seller-admin/settings?tab=notifications');
    const prefs = page.locator('form[action="/seller-admin/settings/notifications"]');
    const news = prefs.getByRole('checkbox', { name: 'WeevCrafts news', exact: true });
    savedForms.push(['/seller-admin/settings/notifications',
      await prefs.evaluate(form => Object.fromEntries(new FormData(form)))]);
    for (const width of [1440, 390, 320]) {
      await page.setViewportSize({ width, height: 844 });
      await expect(news).toHaveCSS('width', '18px');
      await expect(news).toHaveCSS('height', '18px');
      await expect(news).toHaveAccessibleDescription('Craft spotlights, seasonal fairs, and seller tips.');
      await assertNoHorizontalOverflow(page, `seller notifications at ${width}px`);
    }

    const initialNews = await news.isChecked();
    await news.press('Space');
    expect(await news.isChecked()).toBe(!initialNews);
    const businessLink = page.getByRole('navigation', { name: 'Account sections' })
      .getByRole('link', { name: 'Business details', exact: true });
    await businessLink.press('Enter');
    await page.getByRole('button', { name: 'Keep editing', exact: true }).click();
    expect(await news.isChecked()).toBe(!initialNews);

    await page.route('**/seller-admin/settings/notifications', route => route.fulfill({
      status: 503, contentType: 'text/plain', body: 'Could not save notification preferences. Try again.',
    }));
    await prefs.getByRole('button', { name: 'Save preferences' }).press('Enter');
    await expect(prefs.getByRole('alert')).toContainText('Try again');
    expect(await news.isChecked()).toBe(!initialNews);
    await page.unroute('**/seller-admin/settings/notifications');
    await prefs.getByRole('button', { name: 'Save preferences' }).press('Enter');
    await expect(page.getByRole('status').filter({ hasText: 'Notification preferences saved.' })).toBeVisible();
    expect(await news.isChecked()).toBe(!initialNews);

    await businessLink.press('Enter');
    const business = page.locator('form[action="/seller-admin/settings/business"]');
    const gst = business.getByRole('checkbox', { name: 'Registered for GST', exact: true });
    const number = business.getByRole('textbox', { name: 'GSTIN', exact: true });
    const individual = business.getByRole('radio', { name: 'Individual or sole proprietor', exact: true });
    const studio = business.getByRole('radio', { name: 'Studio or business', exact: true });
    await expect(gst).toBeVisible();
    savedForms.push(['/seller-admin/settings/business',
      await business.evaluate(form => Object.fromEntries(new FormData(form)))]);
    for (const width of [1440, 390, 320]) {
      await page.setViewportSize({ width, height: 844 });
      await expect(gst).toHaveCSS('width', '18px');
      await expect(individual).toHaveCSS('width', '18px');
      await assertNoHorizontalOverflow(page, `seller business details at ${width}px`);
    }
    await individual.press('Space');
    await individual.press('ArrowRight');
    await expect(studio).toBeChecked();
    await gst.uncheck();
    await expect(number).toBeHidden();
    await gst.press('Space');
    await expect(number).toBeVisible();
    await expect(number).toHaveAttribute('required', '');
    await number.fill('bad-pin');
    await business.getByRole('button', { name: 'Save business details' }).press('Enter');
    await expect(number).toBeFocused();
    await expect(number).toHaveAttribute('aria-invalid', 'true');
    await number.fill('29abcde1234f1z5');
    await business.getByRole('button', { name: 'Save business details' }).press('Enter');
    await expect(page.getByRole('status').filter({ hasText: 'Business and GST details saved.' })).toBeVisible();
    await expect(number).toHaveValue('29ABCDE1234F1Z5');
    await expect(studio).toBeChecked();
  } finally {
    for (const [url, form] of savedForms) {
      const response = await page.request.post(url, { form, maxRedirects: 0 });
      expect(response.status(), `restore fixture preferences for ${url}`).toBe(303);
    }
  }
});

test('new listings need their own approval and live edits and removal take effect directly', async ({ browser }) => {
  test.setTimeout(120000);
  const seller = await browser.newPage({ baseURL: BASE, viewport: { width: 390, height: 844 } });
  const admin = await browser.newPage({ baseURL: BASE });
  const shopper = await browser.newPage({ baseURL: BASE });
  try {
    await loginAs(seller, 'demo.owner01@weevcrafts.local');
    await loginAs(admin, 'demo.super01@weevcrafts.local');
    const suffix = String(Date.now());
    const name = 'Review workflow mug ' + suffix;
    await seller.goto('/seller-admin/products/new');
    const form = seller.locator('[data-product-builder]');
    await expect(form).toHaveAttribute('data-wizard-ready', 'true');
    await form.getByLabel(/^Title/).fill(name);
    const category = form.getByLabel(/^Category/);
    await category.selectOption((await category.locator('option').nth(1).getAttribute('value')));
    await form.getByRole('tab', { name: /Details/ }).click();
    await form.locator('[name=description]').fill('A handcrafted ceramic piece with a smooth finish.');
    await form.getByRole('tab', { name: /Pricing/ }).click();
    await form.getByLabel(/^Price \(INR\)/).fill('240');
    await form.getByRole('tab', { name: /Review/ }).click();
    await expect(form.getByRole('button', { name: 'Send for review' })).toBeVisible();
    await assertNoHorizontalOverflow(seller, 'seller product editor at 390px');
    await form.getByRole('button', { name: 'Send for review' }).press('Enter');
    await expect(seller).toHaveURL(/tab=review/);
    await expect(seller.getByRole('status').filter({ hasText: 'Product submitted for review' })).toBeVisible();
    const sellerRow = seller.getByRole('row').filter({ hasText: name });
    const editURL = await sellerRow.getByRole('link', { name: 'Edit product' }).getAttribute('href');
    const id = editURL.split('/').at(-2);
    await seller.goto(editURL);
    const publicPath = '/products/' + await form.locator('[name=slug]').inputValue();
    expect((await shopper.goto(publicPath)).status()).toBe(404);
    await admin.goto('/super-admin/products?q=' + encodeURIComponent(name));
    const adminRow = admin.getByRole('row').filter({ hasText: name });
    await expect(adminRow).toBeVisible();
    await adminRow.locator('summary').click();
    const review = adminRow.locator('form[action="/super-admin/products/review"]').filter({ has: admin.getByRole('button', { name: 'Approve', exact: true }) });
    await expect(review.locator('[name=product_id]')).toHaveValue(id);
    const token = await review.locator('[name=csrf_token]').inputValue();
    const reviewNote = 'Please clarify the product finish.';
    const rejected = await admin.request.post('/super-admin/products/review', {
      form: { csrf_token: token, product_id: id, decision: 'reject', reason: reviewNote },
      maxRedirects: 0,
    });
    expect(rejected.status()).toBe(303);
    await seller.goto(editURL + '?step=details');
    await expect(seller.getByText(reviewNote, { exact: true })).toBeVisible();
    await form.locator('[name=description]').fill('Handcrafted ceramic with a smooth matte finish.');
    await form.getByRole('tab', { name: /Review/ }).click();
    await form.getByRole('button', { name: 'Send for review' }).press('Enter');
    await expect(seller.getByRole('status').filter({ hasText: 'Product submitted for review' })).toBeVisible();
    expect((await shopper.goto(publicPath)).status()).toBe(404);

    const approved = await admin.request.post('/super-admin/products/review', {
      form: { csrf_token: token, product_id: id, decision: 'approve', reason: 'Verified in local seller workflow' },
      maxRedirects: 0,
    });
    expect(approved.status()).toBe(303);
    expect((await shopper.goto(publicPath)).status()).toBe(200);

    await seller.goto(editURL + '?step=pricing');
    await expect(form.getByRole('tab', { name: /Pricing/ })).toHaveAttribute('aria-selected', 'true');
    await form.getByLabel(/^Price \(INR\)/).fill('265.50');
    await form.getByRole('button', { name: 'Save changes' }).press('Enter');
    await expect(seller.getByRole('status').filter({ hasText: 'Changes are live' })).toBeVisible();
    await shopper.goto(publicPath);
    await expect(shopper.locator('main')).toContainText(/265\.50|265\.5/);

    const liveRow = seller.getByRole('row').filter({ hasText: name });
    await liveRow.getByLabel('More actions for ' + name, { exact: true }).press('Enter');
    await liveRow.getByRole('button', { name: 'Archive listing' }).click();
    const dialog = seller.locator('dialog[open]');
    await expect(dialog).toContainText(name);
    await dialog.getByRole('button', { name: 'Archive listing' }).click();
    await expect(seller.getByRole('status').filter({ hasText: 'Product archived' })).toBeVisible();
    expect((await shopper.goto(publicPath)).status()).toBe(404);
    await seller.getByRole('link', { name: /^Archived/ }).click();
    await seller.getByRole('row').filter({ hasText: name }).getByRole('button', { name: 'Restore product' }).click();
    await expect(seller.getByRole('status').filter({ hasText: 'Product restored and visible' })).toBeVisible();
    expect((await shopper.goto(publicPath)).status()).toBe(200);
  } finally {
    await Promise.all([seller.close(), admin.close(), shopper.close()]);
  }
});

test('registration supports customer & seller OTP flow while blocking role spoofing', async ({ page, request }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/register');
  await assertNoHorizontalOverflow(page, 'register-390-customer');

  await expect(page.locator('[data-account-role="customer"]')).toBeChecked();
  await expect(page.locator('[data-seller-register-panel]')).toBeHidden();

  // Switch to Seller & check seller + OTP UI reveal cleanly
  await page.locator('[data-account-role="seller"]').click();
  await expect(page.locator('[data-seller-register-panel]')).toBeVisible();
  await expect(page.locator('[data-otp-send]')).toBeVisible();
  await assertNoHorizontalOverflow(page, 'register-390-seller');

  const suffix = String(Date.now()).slice(-6);
  const phone = '98765' + suffix.slice(-5);
  await page.locator('#register-name').fill('Artisan E2E ' + suffix);
  await page.locator('#register-username').fill('artisan_' + suffix);
  await page.locator('#register-email').fill(`artisan-${suffix}@weevcrafts.local`);
  await page.locator('#register-phone').fill(phone);

  // Click Send OTP and capture local preview code cleanly
  const otpWait = page.waitForResponse((r) => r.url().includes('/api/v1/auth/otp/send'));
  await page.locator('[data-otp-send]').click();
  const otpRes = await otpWait;
  expect(otpRes.status()).toBe(200);
  const otpBody = await otpRes.json();
  const devCode = otpBody?.data?.dev_preview_code;
  expect(devCode).toMatch(/^\d{6}$/);

  await page.locator('[data-otp-code]').fill(devCode);
  const verifyWait = page.waitForResponse((r) => r.url().includes('/api/v1/auth/otp/verify'));
  await page.locator('[data-otp-verify]').click();
  expect((await verifyWait).status()).toBe(200);
  await expect(page.locator('[data-otp-status]').first()).toContainText(/verified/i);

  await page.locator('#register-password').fill('WeeVCrafts-Demo-2026!');
  await page.locator('#register-confirm-password').fill('WeeVCrafts-Demo-2026!');
  await page.locator('#register-store-name').fill('Studio E2E ' + suffix);
  await page.locator('#register-wh-line1').fill('42 Kiln Lane, Craft Quarter');
  await page.locator('#register-wh-city').fill('Jaipur');
  await page.locator('#register-wh-state').selectOption('Rajasthan');
  await page.locator('#register-wh-pin').fill('302001');
  await page.locator('[data-backend-auth=register] [name=consent]').check();

  const regWait = page.waitForResponse((r) => r.url().includes('/api/v1/auth/register'));
  await page.locator('[data-backend-auth=register] button[type=submit]:not([name=otp_action])').click();
  const regRes = await regWait;
  expect(regRes.ok()).toBeTruthy();
  await expect(page).toHaveURL(/\/seller-admin/);

  const dbStatus = psql(`SELECT status FROM sellers WHERE owner_user_id = (SELECT id FROM users WHERE email='artisan-${suffix}@weevcrafts.local')`);
  expect(dbStatus).toBe('pending');

  // Role escalation check via direct JSON POST with unknown `role` field
  await page.context().clearCookies();
  await page.goto('/register');
  const csrf = await page.locator('[name=csrf_token]').first().inputValue();
  const spoof = await request.post('/api/v1/auth/register', {
    headers: { 'X-CSRF-Token': csrf },
    data: {
      display_name: 'Spoof Attempt',
      username: 'spoof_' + suffix,
      email: `spoof-${suffix}@weevcrafts.local`,
      phone: '9876500001',
      password: 'WeeVCrafts-Demo-2026!',
      confirm_password: 'WeeVCrafts-Demo-2026!',
      role: 'super_admin',
      accepted_terms: true,
    },
  });
  expect(spoof.status()).toBe(400);
});

test('all 9 Seller Studio screens render cleanly across viewports, pass axe-core, and keyboard navigation works', async ({ page }) => {
  test.setTimeout(180000);
  fs.mkdirSync(SCREENSHOT_DIR, { recursive: true });
  await loginAs(page, 'demo.owner01@weevcrafts.local');

  const pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  const consoleErrors = [];
  page.on('console', (m) => {
    if (m.type() === 'error') consoleErrors.push(m.text());
  });

  const routes = [
    { name: '01-control-center', path: '/seller-admin', marker: '[data-seller-control-center]' },
    { name: '02-add-product', path: '/seller-admin/products/new', marker: '[data-product-builder]' },
    { name: '03-products', path: '/seller-admin/products', marker: '[data-seller-products-page]' },
    { name: '04-orders', path: '/seller-admin/orders', marker: '[data-seller-orders-region]' },
    { name: '05-inventory', path: '/seller-admin/inventory', marker: 'h1' },
    { name: '06-earnings', path: '/seller-admin/earnings', marker: 'text=Transparent 9% Marketplace Fee' },
    { name: '07-analytics', path: '/seller-admin/analytics', marker: '[data-sales-chart]' },
    { name: '08-storefront', path: '/seller-admin/storefront', marker: '[data-seller-storefront]' },
    { name: '09-settings', path: '/seller-admin/settings', marker: '[data-seller-settings]' },
  ];

  // Ensure honest metrics — never fake AI button or synthetic Conversion %
  await page.setViewportSize({ width: 1440, height: 1000 });
  for (const r of routes) {
    const res = await page.goto(r.path, { waitUntil: 'networkidle' });
    expect(res.status(), r.path).toBe(200);
    await expect(page.locator(r.marker).first()).toBeVisible();
    await assertNoHorizontalOverflow(page, `${r.name}-1440`);
    await page.screenshot({ path: path.join(SCREENSHOT_DIR, `${r.name}-desktop.png`), fullPage: true });
    if (r.name === '02-add-product') {
      await expect(page.getByText('Generate with AI')).toHaveCount(0);
    }
    if (r.name === '07-analytics') {
      await expect(page.getByText('Conversion %')).toHaveCount(0);
    }
    // WCAG 2.2 AA audit on key screens
    await page.addScriptTag({ path: require.resolve('axe-core/axe.min.js') });
    const violations = await page.evaluate(async () => {
      const out = await window.axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'] } });
      return out.violations.map((v) => `${v.id}: ${v.nodes.length}`);
    });
    expect(violations, `a11y violations on ${r.path}`).toEqual([]);
  }

  for (const vp of [
    { label: 'tablet-720', width: 720, height: 900 },
    { label: 'mobile-390', width: 390, height: 844 },
    { label: 'small-320', width: 320, height: 700 },
  ]) {
    await page.setViewportSize({ width: vp.width, height: vp.height });
    for (const r of routes) {
      await page.goto(r.path);
      await assertNoHorizontalOverflow(page, `${r.name}-${vp.label}`);
      if (vp.label === 'mobile-390') {
        await page.screenshot({ path: path.join(SCREENSHOT_DIR, `${r.name}-mobile.png`), fullPage: false });
      }
    }
  }

  // Mobile drawer open + Escape close restores focus
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/seller-admin');
  const navBtn = page.getByRole('button', { name: 'Open seller navigation' });
  await navBtn.click();
  await expect(page.locator('#seller-sidebar')).toHaveAttribute('aria-modal', 'true');
  await page.keyboard.press('Escape');
  await expect(navBtn).toBeFocused();

  expect(pageErrors).toEqual([]);
  expect(consoleErrors).toEqual([]);
});

test('craft-aware product builder saves drafts, photo changes, prices and duplicates', async ({ page }) => {
  await loginAs(page, 'demo.owner01@weevcrafts.local');
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto('/seller-admin/products/new');

  const form = page.locator('[data-product-builder]');
  const suffix = Date.now();
  await form.locator('[name=name]').fill('Studio Mug QA ' + suffix);

  // Select Pottery & Ceramics -> verify cascading product type chips appear cleanly, and stock in Step 1 Basics
  await form.locator('[name=category_slug]').selectOption('pottery-ceramics');
  await expect(form.locator('[data-product-type-pills]')).toContainText('Mug');
  await form.locator('[data-product-type-pills] input[value="Mug"]').check({ force: true });
  await form.locator('[name=initial_stock]').fill('14');
  await expect(page.locator('#product-variants')).toBeHidden();

  // Step 2: Craft Details
  await form.locator('[data-product-step-tab="2"]').click();
  await expect(form.locator('[data-product-step="2"]')).toBeVisible();
  await expect(form.locator('[data-craft-attributes-grid]')).toContainText(/Clay|Finish|Dimensions/i);
  const materialInput = form.locator('[data-craft-attributes-grid] input, [data-craft-attributes-grid] textarea').first();
  if (await materialInput.count()) {
    await materialInput.fill('Wheel-thrown stoneware clay');
  }
  await form.locator('[name=description]').fill('Handcrafted stoneware studio mug glazed in sage ash for daily tea and coffee.');

  // Step 3: Variants & SKU (variants manager appears only in Step 3 once saved)
  await form.locator('[data-product-step-tab="3"]').click();
  await expect(form.locator('[data-product-step="3"]')).toBeVisible();
  await form.getByText('Product SKU & identifiers').click();
  await form.locator('[name=sku]').fill('STUDIO-MUG-' + suffix);

  // Step 4: Pricing & live 9% margin calculator
  await form.locator('[data-product-step-tab="4"]').click();
  await form.locator('[name=price_rupees]').fill('1000');
  await form.locator('details.sr-disclosure summary', { hasText: /compare-at|unit cost/i }).click();
  await form.locator('[name=cost_price_rupees]').fill('400');
  await expect(form.locator('[data-margin-preview]')).toContainText(/910|90|510/);

  // Step 5: Shipping
  await form.locator('[data-product-step-tab="5"]').click();
  await form.locator('[name=listing_parcel]').selectOption('custom');
  await form.locator('[name=shipping_weight_g]').fill('350');
  await form.locator('[name=shipping_length_cm]').fill('14');
  await form.locator('[name=shipping_width_cm]').fill('12');
  await form.locator('[name=shipping_height_cm]').fill('11');

  // Step 6: Review & Save draft
  await form.locator('[data-product-step-tab="6"]').click();
  await expect(form.locator('[data-product-review]')).toContainText('Studio Mug QA ' + suffix);
  await form.getByRole('button', { name: 'Save product draft' }).click();
  await expect(page).toHaveURL(/\/seller-admin\/products\/\d+\/edit/);
  await expect(page.locator('.seller-notice[role="status"]')).toContainText('Draft saved');

  // Upload 2 photos via Garage S3 media pipeline & reorder / set cover
  await page.locator('[data-product-step-tab="1"]').click();
  const fileInput = page.locator('[data-media-file]');
  await fileInput.setInputFiles([
    { name: 'mug-1.png', mimeType: 'image/png', buffer: ONE_PIXEL_PNG },
    { name: 'mug-2.png', mimeType: 'image/png', buffer: ONE_PIXEL_PNG },
  ]);
  await expect(page.locator('[data-media-gallery] [data-media-item]')).toHaveCount(2, { timeout: 20000 });

  // Reload to confirm persisted media in Postgres & Garage public route works
  await page.reload();
  await page.locator('[data-product-step-tab="1"]').click();
  await expect(page.locator('[data-media-gallery] [data-media-item]')).toHaveCount(2);

  // Set a new cover and reorder the two uploaded photos.
  const primaryBtn = page.locator('[data-media-primary]').first();
  if (await primaryBtn.count()) {
    await primaryBtn.click();
    await expect(page.locator('[data-media-gallery] .sr-cover-badge')).toHaveCount(1);
  }
  const moveRight = page.locator('[data-media-move="right"]').first();
  if (await moveRight.count()) {
    await moveRight.click();
  }
  await page.locator('[data-product-builder] [name=name]').fill('Studio Mug QA ' + suffix + ' Updated');
  await page.locator('[data-product-step-tab="6"]').click();
  await page.getByRole('button', { name: 'Save product draft' }).click();
  await expect(page).toHaveURL(/\/seller-admin\/products(?:\?|$)/);
  await expect(page.locator('.seller-notice[role="status"]')).toContainText('Product details saved.');

  // Test Duplicate on My Products page & verify price remained 1000.00 (no 100x inflation on edit)
  const updatedRow = page.locator('tr', { hasText: 'Studio Mug QA ' + suffix + ' Updated' }).first();
  await expect(updatedRow).toContainText('INR 1000.00');
  await updatedRow.getByLabel('More actions for ' + 'Studio Mug QA ' + suffix + ' Updated', { exact: true }).click();
  const dupForm = updatedRow.locator('form[action="/seller-admin/products/duplicate"]');
  await expect(dupForm).toBeVisible();
  await dupForm.locator('button').click();
  await expect(page).toHaveURL(/\/seller-admin\/products\/\d+\/edit/);
  await expect(page.locator('h1', { hasText: `Studio Mug QA ${suffix} Updated (Copy)` })).toBeVisible();
});

test('order accept-with-pickup snapshot, order reject, and settings CRUD persist cleanly', async ({ page }) => {
  // Seed two clean paid orders owned by demo.owner01 for accept & reject E2E
  const ts = Date.now();
  const oAccept = `WC-STD-ACC-${ts}`;
  const oReject = `WC-STD-REJ-${ts}`;
  psql(`
    WITH u AS (SELECT id FROM users WHERE email='demo.customer01@weevcrafts.local'),
         o1 AS (INSERT INTO orders(order_number,user_id,status,funding_status,workflow_version,lifecycle_status,subtotal_cents,total_cents,address_snapshot,idempotency_scope,idempotency_key)
                SELECT '${oAccept}', id, 'paid', 'funded', 2, 'confirmed', 89900, 89900, '{"recipient_name":"Priya Sharma","line1":"12 Indiranagar","city":"Bengaluru","state":"Karnataka","postal_code":"560038","country_code":"IN"}', 'studio-e2e', '${oAccept}' FROM u RETURNING id),
         o2 AS (INSERT INTO orders(order_number,user_id,status,funding_status,workflow_version,lifecycle_status,subtotal_cents,total_cents,address_snapshot,idempotency_scope,idempotency_key)
                SELECT '${oReject}', id, 'paid', 'funded', 2, 'confirmed', 89900, 89900, '{"recipient_name":"Priya Sharma","line1":"12 Indiranagar","city":"Bengaluru","state":"Karnataka","postal_code":"560038","country_code":"IN"}', 'studio-e2e', '${oReject}' FROM u RETURNING id),
         v AS (SELECT pv.id, pv.sku, p.seller_id FROM product_variants pv JOIN products p ON p.id=pv.product_id WHERE pv.sku='WT-TOT-006' LIMIT 1)
    INSERT INTO order_items(order_id,seller_id,variant_id,product_name,sku,unit_price_cents,quantity,line_total_cents)
    SELECT o.id, v.seller_id, v.id, 'Indigo Everyday Tote', v.sku, 89900, 1, 89900
    FROM (SELECT id FROM o1 UNION ALL SELECT id FROM o2) o CROSS JOIN v;
    INSERT INTO payment_attempts(order_id,provider,status,amount_cents)
    SELECT id,'local','captured',89900 FROM orders WHERE order_number IN ('${oAccept}','${oReject}');
    INSERT INTO seller_fulfillments(seller_id,order_id,status,lifecycle_status)
    SELECT p.seller_id, o.id, 'pending', 'new' FROM orders o JOIN order_items oi ON oi.order_id=o.id JOIN product_variants pv ON pv.id=oi.variant_id JOIN products p ON p.id=pv.product_id WHERE o.order_number IN ('${oAccept}','${oReject}')
    ON CONFLICT (seller_id,order_id) DO NOTHING;
  `);

  await loginAs(page, 'demo.owner01@weevcrafts.local');

  // 1. Settings CRUD: save pickup address, business details, bank details & check masking
  await page.goto('/seller-admin/settings?tab=addresses');
  const addrForm = page.locator('form[action="/seller-admin/settings/addresses"]');
  await addrForm.locator('[name=label]').fill('Indiranagar Studio ' + ts);
  await addrForm.locator('[name=kind]').selectOption('pickup');
  await addrForm.locator('[name=contact_name]').fill('Aditi Rao');
  await addrForm.locator('[name=phone]').fill('9876543210');
  await addrForm.locator('[name=line1]').fill('100 Feet Road, Block 2');
  await addrForm.locator('[name=city]').fill('Bengaluru');
  await addrForm.locator('[name=state]').fill('Karnataka');
  await addrForm.locator('[name=postal_code]').fill('560038');
  await addrForm.locator('button[type=submit]').click();
  await expect(page.locator('.sr-address-list')).toContainText('Indiranagar Studio ' + ts);

  await page.goto('/seller-admin/settings?tab=business');
  const bizForm = page.locator('form[action="/seller-admin/settings/business"]');
  await bizForm.locator('input[name=seller_type][value=business]').check();
  await bizForm.locator('[name=legal_name]').fill("Weaver's Touch Craft LLP");
  await bizForm.locator('button[type=submit]').click();
  await expect(page.locator('.seller-notice')).toBeVisible();

  await page.goto('/seller-admin/settings?tab=payments');
  const bankForm = page.locator('form[action="/seller-admin/settings/bank"]');
  await bankForm.locator('[name=account_holder_name]').fill('Aditi Rao');
  await bankForm.locator('[name=bank_name]').fill('State Bank of India');
  await bankForm.locator('[name=account_number]').fill('12345678901234');
  await bankForm.locator('[name=ifsc_code]').fill('SBIN0001234');
  await bankForm.locator('button[type=submit]').click();
  await expect(page.locator('.seller-notice')).toContainText('Bank payout account');
  await expect(page.locator('.sr-saved-bank-box')).toContainText('•••• 1234');
  await expect(page.locator('body')).not.toContainText('12345678901234');

  // 2. Accept Order with edited pickup address snapshot & Reject Order
  await page.goto('/seller-admin/orders');
  const rowAccept = page.locator('tr', { hasText: oAccept });
  await expect(rowAccept).toBeVisible();
  await rowAccept.locator('[data-order-accept]').click();
  const pickupDlg = page.locator('#order-pickup-dialog');
  await expect(pickupDlg).toBeVisible();
  await pickupDlg.locator('[data-pickup-custom-toggle]').check();
  await pickupDlg.locator('[name=pickup_label]').fill('Confirmed Pickup Override');
  await pickupDlg.locator('[name=pickup_contact_name]').fill('Aditi Pickup');
  await pickupDlg.locator('[name=pickup_phone]').fill('9876543210');
  await pickupDlg.locator('[name=pickup_line1]').fill('44 Looms Street');
  await pickupDlg.locator('[name=pickup_city]').fill('Jaipur');
  await pickupDlg.locator('[name=pickup_state]').fill('Rajasthan');
  await pickupDlg.locator('[name=pickup_postal_code]').fill('302001');
  await pickupDlg.locator('button[type=submit]').click();

  await expect(page.locator('tr', { hasText: oAccept })).toContainText('302001');
  const snapJSON = psql(`SELECT pickup_address_snapshot->>'postal_code' || '|' || pickup_edited FROM seller_fulfillments WHERE order_id=(SELECT id FROM orders WHERE order_number='${oAccept}')`);
  expect(snapJSON).toBe('302001|true');

  const rowReject = page.locator('tr', { hasText: oReject });
  await rowReject.locator('[data-order-reject]').click();
  const rejectDlg = page.locator('#order-reject-dialog');
  await expect(rejectDlg).toBeVisible();
  await rejectDlg.locator('[name=rejection_reason]').fill('Out of stock due to kiln firing issue');
  await rejectDlg.locator('button[type=submit]').click();
  const rejState = psql(`SELECT lifecycle_status FROM seller_fulfillments WHERE order_id=(SELECT id FROM orders WHERE order_number='${oReject}')`);
  expect(rejState).toBe('cancelled');
});

test('earnings 9% commission ledger, approved-for-payment vs paid payout statuses, CSV export, and Mailpit SMTP work', async ({ page, request }) => {
  const rateBps = psql(`SELECT percentage_basis_points FROM commission_rules WHERE active=true ORDER BY id DESC LIMIT 1`);
  expect(rateBps).toBe('900');

  const ts = Date.now();
  const refAppr = `STL-APPR-${ts}`;
  const refPaid = `STL-PAID-${ts}`;
  psql(`
    WITH s AS (SELECT id FROM sellers WHERE owner_user_id=(SELECT id FROM users WHERE email='demo.owner01@weevcrafts.local') LIMIT 1),
         u AS (SELECT id FROM users WHERE email='demo.customer01@weevcrafts.local' LIMIT 1),
         fin AS (SELECT id FROM users WHERE email='demo.finance01@weevcrafts.local' LIMIT 1),
         sup AS (SELECT id FROM users WHERE email='demo.super01@weevcrafts.local' LIMIT 1),
         v AS (SELECT pv.id, pv.sku, s.id AS seller_id FROM product_variants pv JOIN products p ON p.id=pv.product_id JOIN s ON s.id=p.seller_id WHERE pv.sku='WT-TOT-006' LIMIT 1),
         o1 AS (INSERT INTO orders(order_number,user_id,status,funding_status,workflow_version,lifecycle_status,subtotal_cents,total_cents,address_snapshot,idempotency_scope,idempotency_key)
                SELECT 'WC-PAY-APPR-${ts}', id, 'delivered', 'funded', 2, 'completed', 100000, 100000, '{"recipient_name":"Priya Sharma","line1":"12 Indiranagar","city":"Bengaluru","state":"Karnataka","postal_code":"560038","country_code":"IN"}', 'studio-pay-e2e', 'pay-appr-${ts}' FROM u RETURNING id),
         o2 AS (INSERT INTO orders(order_number,user_id,status,funding_status,workflow_version,lifecycle_status,subtotal_cents,total_cents,address_snapshot,idempotency_scope,idempotency_key)
                SELECT 'WC-PAY-PAID-${ts}', id, 'delivered', 'funded', 2, 'completed', 200000, 200000, '{"recipient_name":"Priya Sharma","line1":"12 Indiranagar","city":"Bengaluru","state":"Karnataka","postal_code":"560038","country_code":"IN"}', 'studio-pay-e2e', 'pay-paid-${ts}' FROM u RETURNING id),
         oi AS (INSERT INTO order_items(order_id,seller_id,variant_id,product_name,sku,unit_price_cents,quantity,line_total_cents)
                SELECT o1.id, v.seller_id, v.id, 'Indigo Everyday Tote', v.sku, 100000, 1, 100000 FROM o1 CROSS JOIN v
                UNION ALL
                SELECT o2.id, v.seller_id, v.id, 'Indigo Everyday Tote', v.sku, 200000, 1, 200000 FROM o2 CROSS JOIN v RETURNING order_id),
         payee AS (INSERT INTO seller_payout_payee_versions(seller_id,version,account_holder,bank_name,account_last4,routing_code,verification_note,evidence_key,evidence_type,evidence_bytes,evidence_sha256,prepared_by,verified_by,verified_at)
                   SELECT s.id, COALESCE((SELECT MAX(version) FROM seller_payout_payee_versions WHERE seller_id=s.id),0)+1, 'Aditi Rao', 'State Bank of India', '1234', 'SBIN0001234', 'Verified studio bank details', 'settlements/payee-${ts}.pdf', 'application/pdf', 128, repeat('a',64), fin.id, sup.id, NOW() FROM s, fin, sup RETURNING id),
         st1 AS (INSERT INTO seller_settlements(seller_id,period_start,period_end,gross_cents,commission_cents,net_cents,status,reference,manual_controls_version,prepared_by,approved_by,payee_version_id,approved_at,approved_ledger_hash)
                 SELECT s.id, CURRENT_DATE-7, CURRENT_DATE, 100000, 9000, 91000, 'approved', '${refAppr}', 1, fin.id, sup.id, payee.id, NOW(), repeat('b',64) FROM s, fin, sup, payee RETURNING id),
         st2 AS (INSERT INTO seller_settlements(seller_id,period_start,period_end,gross_cents,commission_cents,net_cents,status,reference,manual_controls_version,prepared_by,approved_by,paid_by,payee_version_id,approved_at,paid_at,approved_ledger_hash,transfer_amount_cents,transfer_date,bank_reference,transfer_evidence_key,transfer_evidence_type,transfer_evidence_bytes,transfer_evidence_sha256,transfer_submitted_by,transfer_submitted_at)
                 SELECT s.id, CURRENT_DATE-14, CURRENT_DATE-7, 200000, 18000, 182000, 'paid', '${refPaid}', 1, fin.id, sup.id, sup.id, payee.id, NOW(), NOW(), repeat('c',64), 182000, CURRENT_DATE, 'UTR${ts}', 'settlements/paid-${ts}.pdf', 'application/pdf', 256, repeat('d',64), fin.id, NOW() FROM s, fin, sup, payee RETURNING id)
    INSERT INTO seller_ledger(seller_id,order_id,entry_type,gross_cents,commission_cents,net_cents,status,settlement_id,note)
    SELECT s.id, o1.id, 'sale', 100000, 9000, 91000, 'open', st1.id, '9% commission ledger check' FROM s, o1, st1
    UNION ALL
    SELECT s.id, o2.id, 'sale', 200000, 18000, 182000, 'settled', st2.id, 'Paid ledger check' FROM s, o2, st2;
  `);

  await loginAs(page, 'demo.owner01@weevcrafts.local');
  await page.goto('/seller-admin/earnings?period=all');
  await expect(page.locator('body')).toContainText(`WC-PAY-APPR-${ts}`);
  await expect(page.locator('body')).toContainText('Approved for Payment');
  await expect(page.locator('body')).toContainText('₹90');
  await expect(page.locator('body')).toContainText('₹910');
  await expect(page.locator('body')).toContainText(`WC-PAY-PAID-${ts}`);
  await expect(page.locator('body')).toContainText('Paid');

  await page.goto('/seller-admin/earnings?tab=payouts&period=all');
  await expect(page.locator('body')).toContainText(refAppr);
  await expect(page.locator('body')).toContainText('Approved for Payment');
  await expect(page.locator('body')).toContainText(refPaid);
  await expect(page.locator('body')).toContainText('Paid');

  const csvRes = await page.request.get('/seller-admin/earnings/export.csv?period=all');
  expect(csvRes.status()).toBe(200);
  const csvBody = await csvRes.text();
  expect(csvBody).toContain('Platform Fee 9% (INR)');
  expect(csvBody).toContain(`WC-PAY-APPR-${ts}`);
  expect(csvBody).toContain('Approved for Payment');

  const mailRes = await request.get(new URL('/api/v1/messages', MAILPIT_BASE).href);
  expect(mailRes.status()).toBe(200);
  const mailJson = await mailRes.json();
  expect(mailJson.total).toBeGreaterThan(0);
});
