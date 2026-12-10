const { expect, test } = require('@playwright/test');

test('a newly registered seller sees the approval gate and publishes a first reviewed listing', async ({ browser, baseURL }) => {
  test.setTimeout(180000);
  const origin = new URL(baseURL);
  test.skip(origin.origin !== 'http://127.0.0.1:18080' || process.env.WEEVCRAFTS_QA_DATABASE !== 'seller_workflows_20261017',
    'Requires the disposable local seller QA database.');
  const seller = await browser.newPage({ baseURL, viewport: { width: 390, height: 844 } });
  const administrator = await browser.newPage({ baseURL });
  const shopper = await browser.newPage({ baseURL });
  const password = 'WeeVCrafts-Demo-2026!';
  const suffix = String(Date.now()).slice(-8);
  const shopName = 'Onboarding QA ' + suffix;
  const sellerEmail = 'local-maker-' + suffix + '@weevcrafts.local';
  const listingName = 'First handwoven basket ' + suffix;
  try {
    await seller.goto('/register');
    await seller.locator('[data-account-role="seller"]').check();
    await seller.locator('#register-name').fill('Fixture Maker');
    await seller.locator('#register-username').fill('local_maker_' + suffix);
    await seller.locator('#register-email').fill(sellerEmail);
    await seller.locator('#register-phone').fill('97' + suffix);
    const sent = seller.waitForResponse(r => r.url().includes('/api/v1/auth/otp/send'));
    await seller.locator('[data-otp-send]').click();
    const otpResponse = await sent;
    expect(otpResponse.ok()).toBe(true);
    await seller.locator('[data-otp-code]').fill((await otpResponse.json()).data.dev_preview_code);
    const verified = seller.waitForResponse(r => r.url().includes('/api/v1/auth/otp/verify'));
    await seller.locator('[data-otp-verify]').click();
    expect((await verified).ok()).toBe(true);
    await seller.locator('#register-password').fill(password);
    await seller.locator('#register-confirm-password').fill(password);
    await seller.locator('#register-store-name').fill(shopName);
    await seller.locator('#register-wh-line1').fill('42 Fixture Craft Lane');
    await seller.locator('#register-wh-city').fill('Jaipur');
    await seller.locator('#register-wh-state').selectOption('Rajasthan');
    await seller.locator('#register-wh-pin').fill('302001');
    await seller.locator('[data-backend-auth=register] [name=consent]').check();
    await seller.locator('[data-backend-auth=register] button[type=submit]:not([name=otp_action])').click();
    await expect(seller).toHaveURL(/\/seller-admin/);
    await expect(seller.getByRole('main')).toContainText('awaiting marketplace review');
    await expect(seller.getByRole('banner').getByRole('link', { name: /add product/i })).toHaveCount(0);
    await expect(seller.getByRole('link', { name: 'Contact seller support' })).toBeVisible();
    expect((await seller.request.get('/seller-admin/products/new', { maxRedirects: 0 })).headers().location).toBe('/seller-admin/onboarding');
    expect(await seller.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);

    expect((await administrator.request.post('/api/v1/auth/login', {
      data: { email: 'demo.super01@weevcrafts.local', password },
    })).ok()).toBe(true);
    await administrator.goto('/super-admin/sellers?q=' + encodeURIComponent(shopName));
    const application = administrator.getByRole('row').filter({ hasText: shopName });
    await expect(application.getByRole('cell', { name: 'New', exact: true })).toBeVisible();
    await application.getByText('Manage seller', { exact: true }).click();
    await application.locator('select[name=status]').selectOption('active');
    await application.locator('input[name=reason]').fill('Approved the isolated seller onboarding fixture');
    const approval = administrator.waitForResponse(r => r.url().includes('/sellers/status') && r.request().method() === 'POST');
    await application.getByRole('button', { name: 'Save', exact: true }).click();
    expect((await approval).status()).toBeLessThan(400);

    await seller.goto('/notifications');
    const approvalNotice = seller.getByRole('article').filter({ has: seller.getByRole('heading', { name: 'Seller application approved', exact: true }) });
    await expect(approvalNotice).toHaveCount(1);
    await approvalNotice.getByRole('button').click();
    await expect(seller).toHaveURL('/seller-admin');
    const mailpitBase = process.env.WEEVCRAFTS_MAILPIT_BASE_URL || 'http://127.0.0.1:18025';
    const mailpitSearch = new URL('/api/v1/search', mailpitBase);
    mailpitSearch.searchParams.set('query', 'to:' + sellerEmail);
    await expect.poll(async () => {
      const response = await seller.request.get(mailpitSearch.href);
      if (!response.ok()) return 0;
      const { messages } = await response.json();
      return (messages || []).filter(message => message.Subject === 'Seller application approved').length;
    }, { timeout: 35_000 }).toBe(1);

    await expect(seller.getByText('Your first listing', { exact: true })).toBeVisible();
    const setup = await seller.getByRole('link', { name: 'Check checkout setup' }).getAttribute('href');
    expect((await seller.request.get(setup)).ok()).toBe(true);
    await seller.getByRole('link', { name: 'Create your first draft' }).press('Enter');
    const form = seller.locator('[data-product-builder]');
    await expect(form).toHaveAttribute('data-wizard-ready', 'true');
    await form.locator('[name=name]').fill(listingName);
    await form.locator('[name=category_slug]').selectOption({ index: 1 });
    await form.getByRole('tab', { name: /details/i }).click();
    await form.locator('[name=description]').fill('A handwoven basket made from natural fibre for this local verification.');
    await form.getByRole('tab', { name: /pricing/i }).click();
    await form.locator('[name=price_rupees]').fill('499.50');
    await form.getByRole('tab', { name: /review/i }).click();
    await form.getByRole('button', { name: 'Send for review' }).press('Enter');
    await expect(seller).toHaveURL(/tab=review/);
    const listing = seller.getByRole('row').filter({ hasText: listingName });
    const editURL = await listing.getByRole('link', { name: 'Edit product' }).getAttribute('href');
    await seller.goto(editURL);
    const productURL = '/products/' + await form.locator('[name=slug]').inputValue();
    expect((await shopper.goto(productURL)).status()).toBe(404);

    await administrator.goto('/super-admin/products?q=' + encodeURIComponent(listingName));
    const review = administrator.getByRole('row').filter({ hasText: listingName });
    await review.locator('summary').click();
    const published = administrator.waitForResponse(r => r.url().includes('/products/review') && r.request().method() === 'POST');
    await review.getByRole('button', { name: 'Approve', exact: true }).click();
    expect((await published).status()).toBeLessThan(400);
    expect((await shopper.goto(productURL)).status()).toBe(200);
    await expect(shopper.getByRole('heading', { name: listingName, exact: true })).toBeVisible();
  } finally {
    await Promise.all([seller.close(), administrator.close(), shopper.close()]);
  }
});
