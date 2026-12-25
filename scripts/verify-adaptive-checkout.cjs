const assert = require('node:assert/strict');
const fs = require('node:fs');
const { execFileSync } = require('node:child_process');
const qaPort = execFileSync('docker', ['port','weevqa-gateway-1','8080/tcp'], { encoding: 'utf8' }).trim();
assert.equal(qaPort, '127.0.0.1:19080', 'Use the isolated weevqa stack');
fs.mkdirSync('.tmp/adaptive-implementation', { recursive: true });
const {expect} = require('@playwright/test');
const {chromium,webkit} = require('playwright');
const origin='http://127.0.0.1:19080';
const product=process.env.QA_PRODUCT || 'blue-tote';
assert.match(product,/^[a-z0-9-]+$/);
const password=fs.readFileSync('cmd/seed-demo/main.go','utf8').match(/const demoPassword = "([^"]+)"/)[1];
(async()=>{
for(const engine of [chromium,webkit]){
 const browser=await engine.launch({timeout:120000});
 try {
 const page=await browser.newPage({baseURL:origin,viewport:{width:390,height:844}});
 await page.route('**/*',route=>new URL(route.request().url()).origin===origin ? route.continue() : route.abort());
 // Exercise a previously shipped browser client against the current Docker API.
 const servedLegacy=new Set();
 if(process.env.QA_LEGACY_WEB==='1'){
   for(const name of ['backend','storefront']){
     const body=execFileSync('git',['show','6fa0cef:web/assets/js/'+name+'.min.js']);
     await page.route(origin+'/assets/js/'+name+'.min.js*',route=>{servedLegacy.add(name);return route.fulfill({contentType:'application/javascript',body})});
   }
   console.log('Cached storefront compatibility run at 6fa0cef');
 }
 page.setDefaultNavigationTimeout(90000);
 page.setDefaultTimeout(30000);
 const errors=[];page.on('pageerror',error=>errors.push(error.message));
 const email=process.env.QA_LEGACY_WEB==='1'?'demo.customer06@weevcrafts.local':'demo.customer04@weevcrafts.local';
 const login=await page.request.post('/api/v1/auth/login',{data:{email,password},maxRedirects:0});
 assert.equal(login.status(),200);
 await page.goto('/products/'+product,{waitUntil:'domcontentloaded'});
 await page.waitForFunction(()=>window.weevcraftsBackend);
 await page.locator('.mobile-buy-bar button').first().click();
 await page.waitForURL('**/cart');
 await expect(page.locator('[data-cart-add-confirmation]')).toBeVisible();
 await expect(page.getByRole('link', { name: 'Proceed to checkout' })).toBeVisible();
 await expect(page.getByRole('link', { name: 'Continue shopping', exact: true })).toBeVisible();
 await page.screenshot({path:'.tmp/adaptive-implementation/'+engine.name()+'-cart-390.png'});
 await page.reload({waitUntil:'domcontentloaded'});
 await expect(page.locator('[data-cart-add-confirmation]')).toBeHidden();
 await page.goto('/products/'+product,{waitUntil:'domcontentloaded'});
 await page.waitForFunction(()=>window.weevcraftsBackend);
 await page.locator('.mobile-buy-bar button').last().click();
 await page.waitForURL('**/checkout?intent=*');
 await expect(page.locator('.adaptive-checkout-header')).toBeVisible();
 const address=page.locator('#checkout-address-form');
 const review=page.locator('[data-checkout-review]');
 const edit=page.getByRole('button',{name:'Edit address'});
 const validSavedAddress=async()=>await page.locator('[data-checkout-returning]').count() && await address.evaluate(form=>form.checkValidity()) && await page.locator('[data-checkout-address-select]').inputValue();
 if(await validSavedAddress()){
   await expect(edit).toBeVisible({timeout:25000});
   await edit.click();
 }
 await expect(address).toBeVisible();
 for(const [name,value] of Object.entries({recipient_name:'Adaptive QA Customer',phone:'9999999999',line1:'24 Sample Craft Road',city:'Bengaluru',state:'Karnataka',postal_code:'560034'})){
    await address.locator('[name='+name+']').fill(value);
 }
 if(process.env.QA_LEGACY_WEB==='1'){
   assert.equal(servedLegacy.size,2);
 }else{
   const destination=page.url();
   await page.context().clearCookies();
   await review.click();
   const dialog=page.locator('#guest-login-dialog');
   await expect(dialog).toBeVisible();
   await expect(address.locator('[name=line1]')).toHaveValue('24 Sample Craft Road');
   await dialog.locator('[name=email]').fill(email);
   await dialog.locator('[name=password]').fill(password);
   await Promise.all([page.waitForNavigation({waitUntil:'domcontentloaded'}),dialog.getByRole('button',{name:'Sign in',exact:true}).click()]);
   assert.equal(page.url(),destination);
   await page.waitForFunction(()=>window.weevcraftsBackend);
   if(await validSavedAddress()) await edit.click();
   for(const [name,value] of Object.entries({recipient_name:'Adaptive QA Customer',phone:'9999999999',line1:'24 Sample Craft Road',city:'Bengaluru',state:'Karnataka',postal_code:'560034'})){
      await address.locator('[name='+name+']').fill(value);
   }
 }
 await page.route('**/api/v1/checkout/quote?**',route=>route.fulfill({status:422,contentType:'application/json',body:JSON.stringify({error:{code:'PIN_UNSERVICEABLE',message:'Delivery unavailable to this PIN.'}})}),{times:1});
 await review.click();
 await expect(page.locator('#checkout-postal-error')).toContainText('Delivery unavailable');
 await expect(address.locator('[name=line1]')).toHaveValue('24 Sample Craft Road');
 await page.locator('[data-checkout-save-address]').click();
 await expect(page.locator('[data-checkout-address-feedback]')).toContainText('Address saved');
 await review.click();
 await expect(edit).toBeVisible({timeout:25000});
 await expect(page.locator('[data-checkout-address-summary]')).toContainText('Adaptive QA Customer');
 await page.reload({waitUntil:'domcontentloaded'});
 await expect(edit).toBeVisible({timeout:25000});
 await expect(page.locator('[data-checkout-address-summary]')).toContainText('Adaptive QA Customer');
 let quoteCalls=0;
 const deliveryRoute = async route => {
   if (++quoteCalls===1 && process.env.QA_LEGACY_WEB!=='1') {
     return route.fulfill({status:503,headers:{'Retry-After':'1'},body:'busy'});
   }
   const response = await route.fetch();
   const payload = await response.json();
   if (response.ok()) payload.data.delivery_options = [
      {speed:'standard',shipping_cents:6000,transit_days:5},
      {speed:'faster',shipping_cents:12000,transit_days:3},
   ];
   await route.fulfill({response,json:payload});
 };
 await page.route('**/api/v1/checkout/quote?**', deliveryRoute);
 await page.reload({waitUntil:'domcontentloaded'});
 const standard = page.getByRole('radio',{name:/Standard delivery/});
 await expect(standard).toBeChecked({timeout:20000});
 await expect(page.getByRole('radio',{name:/Faster delivery/})).toBeVisible();
 if(process.env.QA_LEGACY_WEB!=='1') assert(quoteCalls>=2,'Recover from temporary quote failure');
 await standard.focus();
 await expect(standard).toBeFocused();
 await standard.blur();
 await page.evaluate(()=>scrollTo(0,0));
 await page.unroute('**/api/v1/checkout/quote?**', deliveryRoute);
 const pay=page.locator('[data-backend-action="checkout"]');
 for(const width of [320,390,768,1440]){
   await page.setViewportSize({width,height:844});
   assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),true);
   if(width===390 || width===1440) await page.screenshot({path:'.tmp/adaptive-implementation/'+engine.name()+'-'+width+'.png'});
   if(width<=768){const box=await pay.boundingBox();assert(box && box.y+box.height<=845);}
 }
 await page.getByText('Apply a coupon',{exact:true}).click();
 await page.locator('#checkout-coupon-code').fill('NO-SUCH-QA-COUPON');
 await page.locator('[data-preview-quote]').click();
 await expect(page.locator('#checkout-coupon-error')).toBeVisible();
 await page.locator('#checkout-coupon-code').fill('');
 let writes=0;
 await page.route('**/api/v1/checkout',route=>{if(route.request().method()==='POST')writes++;return route.continue()});
 if (engine === webkit) {
    await page.route('**/api/v1/payments/demo-capture/*', route => route.fulfill({
      status: 503,
      contentType: 'application/json',
      body: JSON.stringify({ error: { message: 'Simulated payment interruption' } }),
    }), { times: 1 });
 }
 await pay.evaluate(button=>{button.click();button.click()});
 await page.waitForURL(/\/orders\/[^/]+\/confirmation/, {timeout:30000});
 await expect(page.locator('.order-confirmation')).toBeVisible();
 assert.equal(writes,1);
 if (engine === webkit) {
   await expect(page.locator('.order-confirmation')).toContainText(/payment pending|continue payment/i);
   const savedOrder = await page.locator('.order-confirmation').getAttribute('data-order-number');
   const resume = page.getByRole('button',{name:'Continue payment',exact:true});
   await resume.click();
   await expect(page.locator('.order-confirmation')).toHaveAttribute('data-order-number', savedOrder);
   await expect(page.getByRole('heading',{name:'Order confirmed',exact:true})).toBeVisible({timeout:25000});
   assert.equal(writes,1);
 }
 await expect(page.getByRole('heading',{name:'Order confirmed',exact:true})).toBeVisible({timeout:25000});
 const number=await page.locator('.order-confirmation').getAttribute('data-order-number');
 assert.match(number,/^[A-Za-z0-9_.-]+$/);
 const ledger=execFileSync('docker',['exec','weevqa-postgres-1','psql','-U','wecratfs','-Atc',
   "select count(*)>0 and bool_and(l.gross_cents-l.commission_cents-l.other_deductions_cents=l.net_cents) from seller_ledger l join orders o on o.id=l.order_id where o.status='paid' and o.order_number='"+number+"' and l.entry_type='sale'"],{encoding:'utf8'}).trim();
 assert.equal(ledger,'t','Paid checkout must produce balanced seller earnings');
 assert.deepEqual(errors,[]);
 console.log(engine.name(),'adaptive first-entry, saved-address fast path, PIN and coupon recovery, responsive dock and duplicate prevention passed');
 }finally{await browser.close()}
}
})().catch(error=>{console.error(error);process.exitCode=1});
