const { test, expect } = require('@playwright/test');

// Run against the phase0 Docker gateway. Read-only, with or without US listings.
test.beforeEach(({ baseURL }) => {
  test.skip(baseURL !== 'http://127.0.0.1:19080', 'Local phase0 gateway only');
});

for (const width of [390, 1440]) {
  test('Google entry, manual preference and automatic reset at ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.setExtraHTTPHeaders({ 'CF-IPCountry': 'US' });
    await page.goto('/', { referer: 'https://www.google.com/' });
    await expect(page.locator('body')).toHaveAttribute('data-market', 'US');
    await expect(page.getByRole('heading', { name: 'Available for US delivery' })).toBeVisible();
    const menu = page.locator('.destination-menu:visible');
    await expect(menu).toHaveCount(1);
    await menu.locator('summary').press('Enter');
    await menu.getByText('India · INR', { exact: true }).last().press('Enter');
    await page.waitForURL('**/?country_code=IN');
    await page.goto('/products');
    await expect(page.locator('body')).toHaveAttribute('data-market', 'IN');
    await expect(page.locator('main')).toContainText('INR');
    await menu.locator('summary').press('Enter');
    await menu.getByText('Detect automatically').press('Enter');
    await page.waitForURL('**/?country_code=auto');
    await page.goto('/products');
    await expect(page.locator('body')).toHaveAttribute('data-market', 'US');
    await expect(page.locator('body')).not.toContainText(/Domestic Delivery|Under INR/);
    await expect(page.locator('main')).not.toContainText(/INR|₹/);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
  });
}

test('simultaneous anonymous catalogue requests stay in their respective markets', async ({ request }) => {
  await Promise.all(['IN', 'US', 'US', 'IN'].map(async country => {
    const headers = { 'CF-IPCountry': country };
    const html = await (await request.get('/products', { headers })).text();
    expect(html).toContain('data-market="' + country + '"');
    const response = await request.get('/api/v1/products', { headers });
    expect(response.ok()).toBeTruthy();
    const { data } = await response.json();
    for (const product of data) {
      expect(product.currency).toBe(country === 'US' ? 'USD' : 'INR');
      if (country === 'US') expect(product.price_cents).toBeGreaterThan(0);
    }
  }));
});
