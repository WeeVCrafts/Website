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


test('homepage keeps seller pricing and checkout shows the full delivery fee', async ({ page }) => {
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
  for (const address of ['guest', 'unavailable', 'available', '']) {
    await page.goto('/?fixture_delivery=live&fixture_address=' + address);
    await card.scrollIntoViewIfNeeded();
    await expect(card.locator('[data-card-base-price]')).toHaveText('₹500');
    await expect(card.locator('del')).toBeVisible();
    await expect(card.getByText('Provisional price')).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2)).toBe(true);
  }
  expect(productChecks).toHaveLength(0);

  await page.goto('/cart?fixture_delivery=live');
  await page.getByLabel('Delivery PIN code').fill('500079');
  await page.getByRole('button', { name: 'Check delivery', exact: true }).press('Enter');
  await expect(page.locator('[data-cart-delivery-cost]')).toHaveText('₹99.01');
  await expect(page.locator('[data-cart-delivery-total]')).toHaveText('₹599.01');
  await page.getByLabel('Delivery PIN code').fill('400001');
  await expect(page.locator('[data-cart-delivery-total]')).toHaveText('—');

  await page.goto('/checkout?fixture_delivery=live&fixture_address=available');
  const checkoutPIN = page.locator('#checkout-address-form [name="postal_code"]');
  await expect(checkoutPIN).toHaveValue('500079');
  await page.getByRole('button', { name: 'Check delivery', exact: true }).press('Enter');
  const summary = page.locator('.checkout-summary-disclosure');
  if (!(await summary.evaluate(element => element.open))) await summary.locator('summary').click();
  await expect(summary.locator('[data-quote-subtotal-label]')).toHaveText('Subtotal');
  await expect(summary.locator('[data-quote-subtotal]')).toHaveText('₹500');
  await expect(summary.locator('[data-quote-shipping-label]')).toHaveText('Delivery');
  await expect(summary.locator('[data-quote-shipping]')).toHaveText('₹99.01');
  await expect(summary.locator('[data-quote-shipping]')).toHaveAttribute('data-cents', '9901');
  await expect(summary.locator('strong[data-quote-total]')).toHaveText('₹599.01');
  await checkoutPIN.fill('400001');
  await expect(summary.locator('[data-quote-subtotal]')).toHaveText('₹500');
  await expect(summary.locator('[data-quote-shipping]')).toHaveText('Calculated with your PIN');
  await page.getByRole('button', { name: 'Check delivery', exact: true }).press('Enter');
  await expect(summary.locator('[data-quote-shipping]')).toHaveText('₹160.02');
  await expect(summary.locator('strong[data-quote-total]')).toHaveText('₹660.02');
  expect(checkoutChecks).toEqual(['500079', '500079', '400001']);
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(summary.locator('[data-quote-shipping]')).toHaveText('₹160.02');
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

test('checkout supports keyboard delivery selection and keeps merchandise separate', async ({ page }) => {
  const requests = [];
  let placement;
  await page.route('**/api/v1/**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/checkout') && route.request().method() === 'POST') {
      placement = route.request().postDataJSON();
      return route.fulfill({ json: { data: { status: 'paid', order_number: 'QA-PAYMENT' } } });
    }
    if (!url.pathname.endsWith('/checkout/quote')) return route.fulfill({ json: { data: [] } });
    const faster = url.searchParams.get('delivery_speed') === 'faster';
    requests.push(url.searchParams.get('delivery_speed'));
    const fee = faster ? 15400 : 13000;
    return route.fulfill({ json: { data: {
      subtotal_cents: 13900, shipping_cents: fee, discount_cents: 0, total_cents: 13900 + fee,
      cash_due_cents: 13900 + fee, item_count: 1, policy_revision: 1, delivery_state: 'confirmed',
      delivery_plan_key: (faster ? 'b' : 'a').repeat(64), delivery_transit_days: faster ? 2 : 4,
      delivery_options: [
        { speed: 'standard', shipping_cents: 13000, transit_days: 4 },
        { speed: 'faster', shipping_cents: 15400, transit_days: 2 },
      ],
      delivery_shipments: [{ variant_id: 101, shipping_cents: fee, transit_days: faster ? 2 : 4, parcel_count: 2 }],
    } } });
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/checkout?fixture_delivery=live&fixture_address=available');
  const address = { recipient_name: 'Fixture buyer', phone: '9876543210', line1: '11 Fixture Street', city: 'Hyderabad', state: 'Telangana' };
  for (const [name, value] of Object.entries(address)) await page.locator('#checkout-address-form [name="' + name + '"]').fill(value);
  await page.getByRole('button', { name: 'Continue to review' }).press('Enter');
  const speed = page.getByLabel('Delivery option');
  await expect(speed).toBeVisible();
  await expect(speed).toHaveValue('standard');
  await speed.focus();
  await speed.press('ArrowDown');
  await speed.press('Enter');
  await expect(speed).toHaveValue('faster');
  await expect(page.locator('[data-checkout-pay-label]')).toHaveText('Pay ₹293');
  await expect(page.locator('[data-quote-subtotal]').first()).toHaveText('₹139');
  expect(requests).toContain('standard');
  expect(requests).toContain('faster');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2)).toBe(true);
  await page.locator('[data-backend-action="checkout"]').press('Enter');
  await expect.poll(() => placement?.delivery_speed).toBe('faster');
  expect(placement.expected_delivery_plan_key).toBe('b'.repeat(64));
  expect(placement.expected_shipping_cents).toBe(15400);
  expect(placement.expected_total_cents).toBe(29300);
});

test('seller reviews both parcels and reaches the confirmation by keyboard', async ({ page }) => {
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto('/qa/seller-packing?review');
    await expect(page.getByRole('heading', { name: 'Parcels for this order' })).toBeVisible();
    await expect(page.getByText('Small carton', { exact: true })).toHaveCount(2);
    await expect(page.getByText(/Reviewed parcel.*470 g.*₹63.00/)).toBeVisible();
    const edit = page.getByText('Edit parcel 2 measurements');
    await edit.press('Enter');
    const parcel = page.locator('details').filter({ has: edit });
    await expect(parcel.getByRole('spinbutton', {name:'Sealed weight (g)'})).toHaveValue('450');
    const confirm = page.getByRole('button', { name: 'Confirm stock and parcels' });
    await confirm.focus();
    await expect(confirm).toBeFocused();
    await expect(page.locator('input[name="packing_review_key"]')).toHaveValue('reviewed-fixture');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2)).toBe(true);
  }
});
