const {test,expect}=require('@playwright/test');
const fs=require('node:fs');
const fixture=process.env.MARKETPLACE_UI_FIXTURE_FILE;
const preview=process.env.MARKETPLACE_PREVIEW_URL_FILE;
test.skip(!fixture || !preview,'Dedicated marketplace fixture required');
for(const width of [390,1440]) {
 test('Super Admin freight controls and seller packing at '+width,async({browser})=>{
  const base=fs.readFileSync(preview,'utf8').trim();
  expect(new URL(base).hostname).toBe('127.0.0.1');
  const roles=JSON.parse(fs.readFileSync(fixture,'utf8')).Roles;
  for(const role of ['super_admin','seller']){
   const context=await browser.newContext({viewport:{width,height:960}});
   await context.addCookies([{name:'wecratfs_session',value:roles[role].Token,url:base,httpOnly:true,sameSite:'Lax'}]);
   const page=await context.newPage();
   await page.route('**/*',route=>new URL(route.request().url()).origin===base?route.continue():route.abort());
   const admin=role==='super_admin';
   const res=await page.goto(base+(admin?'/super-admin/fulfillment?tab=analytics':'/seller-admin/setup?kind=parcel'));
   expect(res.status()).toBe(200);
   const section=page.locator(admin?'section[aria-labelledby="shipping-costs"]':'#packaging-boxes');
   await expect(section).toBeVisible();
   const summary=section.locator('summary').first();
   await summary.focus();
   await page.keyboard.press('Enter');
   await page.keyboard.press('Tab');
   await expect(section.locator(':focus')).toHaveCount(1);
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBeTruthy();
   await section.scrollIntoViewIfNeeded();
   await page.screenshot({path:'.tmp/shipping-'+role+'-'+width+'.png'});
   await context.close();
  }
 });
}

test('Customer can expedite only one maker and switch back by keyboard', async ({page}) => {
  const base = fs.readFileSync(preview,'utf8').trim();
  expect(new URL(base).hostname).toBe('127.0.0.1');
  await page.setViewportSize({width:390,height:830});
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== base) return route.abort();
    if (url.pathname === '/fixture') return route.fulfill({contentType:'text/html',body:`
      <meta charset="utf-8"><form id="checkout-address-form"><input name="postal_code" value="411001"></form>
      <button data-checkout-check-pin>Check PIN</button><span data-checkout-delivery-feedback></span>
      ${[1,2].map(id=>`<div class="checkout-maker-group"><span data-checkout-delivery-variant="${id}"></span><div data-checkout-maker-delivery></div></div>`).join('')}
      <span data-quote-shipping></span><p data-shipping-support hidden><b></b></p><span data-quote-discount></span><span data-quote-total></span>`});
    if (url.pathname !== '/api/v1/checkout/quote') return route.abort();
    const selected = url.searchParams.get('expedited_makers');
    expect([null,'1']).toContain(selected);
    return route.fulfill({json:{delivery_state:'confirmed',shipping_cents:selected?13000:10000,subtotal_cents:100000,shipping_support_cents:6000,discount_cents:6000,total_cents:selected?107000:104000,
      delivery_shipments:[1,2].map(id=>{
        const fast = selected===String(id);
        return {variant_id:id,maker:'Maker '+id,expedited:fast,shipping_cents:fast?8000:5000,
          transit_days:fast?2:4,alternative:{shipping_cents:fast?5000:8000,transit_days:fast?4:2}};
      })}});
  });
  await page.goto(base+'/fixture');
  await page.addScriptTag({path:"web/assets/js/backend.js"});
  await page.addScriptTag({path:'web/assets/js/storefront.js'});
  await page.getByText('Check PIN').click();
  const fast = page.getByRole('button',{name:/Maker 1 .*Get faster/});
  await expect(page.locator('[data-shipping-support]')).toContainText('60');
  await expect(page.locator('[data-quote-total]')).toHaveAttribute('data-cents','104000');
  await fast.focus({timeout:5000});
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button',{name:/Maker 1 .*Use standard/})).toBeFocused();
  await expect(page.locator('[data-quote-total]')).toHaveAttribute('data-cents','107000');
  await expect(page.getByRole('button',{name:/Maker 2 .*Get faster/})).toBeVisible();
  await expect(page.locator('[data-quote-shipping]')).toHaveAttribute('data-cents','13000');
  await page.keyboard.press('Enter');
  await expect(fast).toBeFocused();
  await expect(page.locator('[data-quote-shipping]')).toHaveAttribute('data-cents','10000');
});
