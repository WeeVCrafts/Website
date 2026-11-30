const { test, expect } = require('@playwright/test');
const axe = require('axe-core');

test('product PIN check uses the current option and quantity and announces carrier results', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const requests = [];
  await page.route('**/api/v1/products/layout-mug/delivery?*', async route => {
    const query = new URL(route.request().url()).searchParams;
    requests.push(Object.fromEntries(query));
    await route.fulfill({ json: { state: 'available', transit_days: 4 } });
  });
  await page.goto('/products/layout-mug');
  const form = page.locator('[data-product-delivery]');
  await expect(form).toBeVisible();
  const pin = page.getByLabel('Check delivery', { exact: true });
  const status = form.getByRole('status');
  await pin.fill('050079');
  await form.getByRole('button', { name: 'Check PIN' }).press('Enter');
  await expect(pin).toBeFocused();
  await expect(pin).toHaveAttribute('aria-invalid', 'true');
  expect(requests).toHaveLength(0);
  await page.locator('#detail-variant').selectOption('102');
  await pin.fill('500079');
  await page.getByRole('button', { name: /Increase.*quantity/ }).press('Enter');
  await form.getByRole('button', { name: 'Check PIN' }).press('Enter');
  await expect(status).toContainText('Estimated transit after dispatch: 4 days.');
  expect(requests).toEqual([{ postal_code: '500079', variant_id: '102', quantity: '2' }]);
  await page.getByRole('button', { name: /Decrease.*quantity/ }).press('Enter');
  await expect(status).toBeEmpty();
  await pin.fill('110030');
  await page.unroute('**/api/v1/products/layout-mug/delivery?*');
  await page.route('**/api/v1/products/layout-mug/delivery?*', route => route.fulfill({ json: { state: 'unserviceable' } }));
  await form.getByRole('button', { name: 'Check PIN' }).press('Enter');
  await expect(status).toContainText('No courier currently serves PIN 110030');
  expect(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 2)).toBe(false);
  await page.addScriptTag({ content: axe.source });
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    const failures = await page.evaluate(async () => {
      const result = await axe.run(document.querySelector('.site-header'), { runOnly: ['label-content-name-mismatch', 'link-name', 'button-name'] });
      return result.violations.map(v => ({ id: v.id, targets: v.nodes.map(n => n.target) }));
    });
    expect(failures).toEqual([]);
  }
});

test('changing PIN discards an earlier serviceability response', async ({ page }) => {
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route('**/api/v1/products/layout-mug/delivery?*', async route => {
    await pending;
    await route.fulfill({ json: { state: 'available', transit_days: 2 } }).catch(() => {});
  });
  await page.goto('/products/layout-mug');
  const form = page.locator('[data-product-delivery]');
  const pin = page.getByLabel('Check delivery', { exact: true });
  await pin.fill('500079');
  await form.getByRole('button', { name: 'Check PIN' }).click();
  await expect(form.getByRole('status')).toContainText('Checking delivery');
  await pin.fill('110030');
  release();
  await expect(form.getByRole('status')).toBeEmpty();
  await expect(form.getByRole('button', { name: 'Check PIN' })).toBeEnabled();
});


test('homepage uses saved addresses and checkout recalculates the delivery split', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const productChecks = [];
  const checkoutChecks = [];
  await page.route('**/api/v1/**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/products/layout-mug/delivery')) {
      const params = Object.fromEntries(url.searchParams);
      productChecks.push(params);
      return route.fulfill({ json: params.postal_code === '110030'
        ? { state: 'unserviceable' }
        : { state: 'available', rate_cents: 8000, rate_expires_at: new Date(Date.now() + 120000).toISOString() } });
    }
    if (url.pathname.endsWith('/checkout/quote')) {
      const pin = url.searchParams.get('postal_code');
      checkoutChecks.push(pin);
      const shipping = pin === '500079' ? 9901 : 16002;
      return route.fulfill({ json: { data: {
        subtotal_cents: 50000, shipping_cents: shipping, total_cents: 50000 + shipping,
        cash_due_cents: 50000 + shipping, discount_cents: 0, item_count: 1, delivery_state: 'confirmed',
      } } });
    }
    if (url.pathname.endsWith('/auth/session')) return route.fulfill({ json: { data: { user_id: 42 } } });
    await route.fulfill({ json: { data: [] } });
  });

  const card = page.locator('#page .product-card[data-product="layout-mug"]').first();
  const status = page.locator('[data-home-delivery-status]');
  await page.addInitScript(() => sessionStorage.setItem('weevcrafts_delivery_pin', '400001'));
  await page.goto('/?fixture_delivery=live&fixture_address=guest');
  await expect(page.getByRole('link', { name: 'Sign in to add a delivery address' })).toBeVisible();
  await expect(page.getByLabel('Delivery PIN code')).toHaveCount(0);
  await expect(card.locator('[data-card-provisional-price]')).toHaveText('₹750.00');
  await expect(card.locator('[data-card-base-price]')).toBeHidden();
  await expect(card.locator('[data-card-provisional-detail]')).toBeVisible();
  await card.scrollIntoViewIfNeeded();
  expect(productChecks).toHaveLength(0);

  await page.goto('/?fixture_delivery=live');
  await expect(page.getByRole('link', { name: 'Add a delivery address', exact: true })).toBeVisible();
  await expect(card.locator('[data-card-provisional-price]')).toHaveText('₹750.00');
  await expect(page.locator('[data-home-delivery]')).toHaveCount(0);
  await card.scrollIntoViewIfNeeded();
  expect(productChecks).toHaveLength(0);

  await page.goto('/?fixture_delivery=live&fixture_address=unavailable');
  await expect(card.locator('[data-card-base-price]')).toHaveText('₹500');
  await card.scrollIntoViewIfNeeded();
  await expect(status).toContainText('Delivery could not be estimated');
  await expect(card.locator('[data-card-delivery-price]')).toBeHidden();

  await page.goto('/?fixture_delivery=live&fixture_address=available');
  await expect(page.getByLabel('Delivery PIN code')).toHaveCount(0);
  await card.scrollIntoViewIfNeeded();
  await expect(card.locator('[data-card-delivery-price]')).toHaveText('₹540');
  await expect(card.locator('[data-card-delivery-detail]')).toBeVisible();
  await expect(card.locator('[data-card-delivery-detail]')).toHaveText('Includes ₹40 estimated delivery');
  await expect(card.locator('del')).toBeHidden();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2)).toBe(true);
  expect(productChecks).toEqual([
    { postal_code: '110030', variant_id: '101', quantity: '1' },
    { postal_code: '500079', variant_id: '101', quantity: '1' },
  ]);

  await page.goto('/checkout?fixture_delivery=live&fixture_address=available');
  const checkoutPIN = page.locator('#checkout-address-form [name="postal_code"]');
  await expect(checkoutPIN).toHaveValue('500079');
  await page.getByRole('button', { name: 'Check delivery', exact: true }).press('Enter');
  const summary = page.locator('.checkout-summary-disclosure');
  if (!(await summary.evaluate(element => element.open))) await summary.locator('summary').click();
  await expect(summary.locator('[data-quote-subtotal-label]')).toHaveText('Items + half of delivery');
  await expect(summary.locator('[data-quote-subtotal]')).toHaveText(/₹549\.5(?:0)?/);
  await expect(summary.locator('[data-quote-shipping-label]')).toHaveText('Remaining delivery');
  await expect(summary.locator('[data-quote-shipping]')).toHaveText('₹49.51');
  await expect(summary.locator('[data-quote-shipping]')).toHaveAttribute('data-cents', '9901');
  await expect(summary.locator('[data-quote-delivery-split]')).toContainText('Total delivery is ₹99.01');
  await expect(summary.locator('strong[data-quote-total]')).toHaveText('₹599.01');
  await checkoutPIN.fill('400001');
  await expect(summary.locator('[data-quote-subtotal]')).toHaveText('₹500');
  await expect(summary.locator('[data-quote-delivery-split]')).toBeHidden();
  await expect(summary.locator('[data-quote-shipping]')).toHaveText('Calculated with your PIN');
  await page.getByRole('button', { name: 'Check delivery', exact: true }).press('Enter');
  await expect(summary.locator('[data-quote-shipping]')).toHaveText('₹80.01');
  await expect(summary.locator('strong[data-quote-total]')).toHaveText('₹660.02');
  expect(checkoutChecks).toEqual(['500079', '400001']);
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(summary.locator('[data-quote-delivery-split]')).toBeVisible();
});

test('email delivery history keeps its records and keyboard access on a phone', async ({ page }) => {
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto('/super-admin/support/email');
    await expect(page.getByRole('heading', { name: 'Order emails', exact: true })).toBeVisible();
    await expect(page.getByRole('cell', { name: 'Delivered to mail server' })).toBeVisible();
    await expect(page.getByRole('cell', { name: /Bounced$/ })).toBeVisible();
    const region = page.getByRole('region', { name: 'Order email delivery records' });
    await region.focus();
    await expect(region).toBeFocused();
    expect(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 2)).toBe(false);
  }
});
