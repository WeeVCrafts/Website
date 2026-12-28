// Node 24. Only target the isolated, loopback-bound Compose project.
import assert from 'node:assert/strict';
import { readFileSync, mkdirSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { chromium, webkit } from 'playwright';
import { getCatalogPage } from '../weevcrafts_mobile/src/api/catalog.ts';
import { readSession, workspaceRequest } from '../weevcrafts_mobile/src/api/workspace.ts';

const origin = 'http://127.0.0.1:19080';
globalThis.__DEV__ = true;
process.env.EXPO_PUBLIC_API_URL = origin;
const port = execFileSync('docker', ['port','weevqa-gateway-1','8080/tcp'], {encoding:'utf8'}).trim();
assert.equal(port, '127.0.0.1:19080');
const revision = execFileSync('git', ['rev-parse','HEAD'], {encoding:'utf8'}).trim();
const running = execFileSync('docker', ['exec','weevqa-app-1','printenv','SOURCE_COMMIT'], {encoding:'utf8'}).trim();
assert.equal(running,revision,'QA revision changed. Rebuild with bash scripts/phase0.sh up');
const dir = '.tmp/phase0/run-' + Date.now();
mkdirSync(dir, {recursive:true});
const engine = process.argv.includes('--webkit') ? webkit : chromium;
const browser = await engine.launch({timeout:180000});
const evidence = [];
console.log('Engine',engine.name());
try {
  const page = await browser.newPage({reducedMotion:'reduce'});
  await page.route('**/*', route => new URL(route.request().url()).origin === origin ? route.continue() : route.abort());
  const catalog = await getCatalogPage('',undefined,0,AbortSignal.timeout(30000));
  assert.ok(catalog.total > 0, 'Run the QA fixture seed first');
  const product = catalog.products.find(p=>p.available>1);
  assert.ok(product);
  for (const [name, path] of Object.entries({home:'/',list:'/products',detail:'/products/'+product.slug,cart:'/cart',login:'/login',empty:'/products?category=phase0-empty'})) {
    await page.setViewportSize({width:390,height:844});
    const start=Date.now();
    const response=await page.goto(origin+path,{timeout:60000});
    assert.equal(response.status(),name === 'empty' ? 404 : 200,path);
    await page.evaluate(()=>document.fonts.ready);
    const elapsed=Date.now()-start;
    if(name==='empty') assert.match(await page.locator('body').innerText(),/no matching|no products|no results|0 handmade/i);
    for(const width of [320,390,768,1440]){
      await page.setViewportSize({width,height:844});
      await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
      const overflow=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth);
      if (name === 'detail' && width <= 390) {
        const visible = await page.locator('[data-selected-variant-badge]').evaluate(el => {
          const box = el.getBoundingClientRect();
          const bar = document.querySelector('.mobile-buy-bar').getBoundingClientRect();
          const photo = document.querySelector('.gallery-main').getBoundingClientRect();
          return box.height > 0 && box.top >= photo.top && box.bottom <= Math.min(bar.top, photo.bottom)
            && box.left >= photo.left && box.right <= photo.right - 48;
        });
        assert.ok(visible, 'Stock badge must clear purchase bar and wishlist at '+width);
      }
      await page.screenshot({path:dir+'/'+name+'-'+width+'.jpg',quality:80,animations:'disabled'});
      evidence.push({revision,engine:engine.name(),name,width,overflow,loadWithFontsAt390Ms:elapsed});
      assert.ok(overflow<=1,name+' overflows at '+width);
    }
    if (name === 'detail') {
      await page.setViewportSize({width:320,height:690});
      await page.locator('.detail-copy h1').first().evaluate(el => {
        el.textContent = 'Handwoven'.repeat(16);
        el.style.fontSize = '200%';
      });
      assert.ok(await page.locator('.detail-copy h1').first().evaluate(el =>
        el.scrollWidth <= el.clientWidth + 1 && document.documentElement.scrollWidth <= innerWidth + 1
      ),'Long product name should wrap at large text size');
      await page.locator('.detail-copy h1').first().evaluate(el => el.scrollIntoView({block:'center'}));
      await page.screenshot({path:dir+'/detail-long-320.jpg',quality:80,animations:'disabled'});
    }
    assert.equal(await page.locator('a[href="#page"]').count(),1,'One skip link per page');
    await page.keyboard.press('Tab');
    assert.ok(await page.evaluate(()=>document.activeElement!==document.body));
    console.log(name,'PASS',elapsed,'ms including fonts');
  }

  await page.setViewportSize({width:390,height:844});
  await page.goto(origin+'/products',{waitUntil:'domcontentloaded',timeout:60000});
  await page.locator('[data-filter-open]').click();
  for (const slug of ['crafts','wellness']) {
    await page.locator(`[data-filter-panel] input[name="category"][value="${slug}"]`).waitFor({state:'visible'});
  }
  await page.locator('[data-filter-panel] input[name="category"][value="crafts"]').check();
  await page.waitForURL(/category=crafts/);
  assert.ok(await page.locator('.product-card').count() > 0, 'Public stocked category filter should return products');
  await page.keyboard.press('Escape');
  console.log('Public populated category filters PASS');

  const password=readFileSync('cmd/seed-demo/main.go','utf8').match(/const demoPassword = "([^"]+)"/)[1];
  const credentials={email:'demo.customer02@weevcrafts.local', password};
  const session=readSession(await workspaceRequest('/auth/login',{method:'POST',body:credentials}));
  assert.equal(session?.role,'customer');
  const web=await page.request.post(origin+'/api/v1/auth/login',{data:credentials,maxRedirects:0});
  assert.ok(web.ok(),'web login '+web.status());
  const token=session.token;
  const before=await workspaceRequest('/cart',{token});
  const prior=before.items.find(x=>x.variant_id===product.variant_id)?.quantity??0;
  const setQuantity=quantity=>workspaceRequest('/cart/items',{method:'PATCH',token,body:{variant_id:product.variant_id,quantity}});
  try {
    const cart=await workspaceRequest('/cart/items',{method:'POST',token,body:{variant_id:product.variant_id,quantity:1}});
    const webCart=await page.request.get(origin+'/api/v1/cart');
    assert.ok(webCart.ok());
    const data=(await webCart.json()).data;
    assert.equal(data.id,cart.id);
    assert.equal(data.subtotal_cents,cart.subtotal_cents);
    assert.equal(data.items.find(x=>x.variant_id===product.variant_id)?.quantity,prior+1);
    await page.goto(origin+'/cart',{waitUntil:'domcontentloaded',timeout:60000});
    await page.getByText(product.name,{exact:false}).first().waitFor({timeout:15000});
    await page.screenshot({path:dir+'/signed-cart.jpg',quality:80});
    console.log('Mobile API to signed-in web cart PASS');
  } finally {
    await setQuantity(prior);
    const restored = await workspaceRequest('/cart',{token});
    assert.equal(restored.items.find(x=>x.variant_id===product.variant_id)?.quantity??0,prior);
  }
} finally {
  writeFileSync(dir+'/results.json', JSON.stringify(evidence,null,2));
  console.log(dir);
  await browser.close();
}
