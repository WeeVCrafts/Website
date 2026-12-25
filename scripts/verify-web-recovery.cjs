const {chromium,webkit,expect}=require('@playwright/test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {execFileSync}=require('node:child_process');
const run=(cmd,...args)=>execFileSync(cmd,args,{encoding:'utf8'}).trim();
const origin='http://127.0.0.1:19080';
assert.equal(run('docker','port','weevqa-gateway-1','8080/tcp'),'127.0.0.1:19080');
assert.equal(run('docker','exec','weevqa-app-1','printenv','WECRATFS_PAYMENT_MODE'),'local');
const password=fs.readFileSync('cmd/seed-demo/main.go','utf8').match(/const demoPassword = "([^"]+)"/)[1];
fs.mkdirSync('.tmp/web-review',{recursive:true});
async function open(browser,name,path,width=360){
 const page=await browser.newPage({baseURL:origin,viewport:{width,height:800}});
 await page.route('**/*',r=>new URL(r.request().url()).origin===origin?r.continue():r.abort());
 const login=await page.request.post('/api/v1/auth/login',{data:{email:'demo.'+name+'@weevcrafts.local',password},maxRedirects:0});
 assert.equal(login.status(),200);
 assert.equal((await page.goto(path,{waitUntil:'domcontentloaded'})).status(),200);
 await expect(page.locator('#connection-status')).toBeAttached();
 return page;
}
(async()=>{
 for(const path of ['/','/products?availability=in-stock','/products/blue-tote']){
   const guests=await Promise.all(Array.from({length:8},async()=>{
     const response=await fetch(origin+path,{redirect:'error'});
     assert.equal(response.status,200);
     assert.equal(response.headers.get('cache-control'),'private, no-store');
     const token=response.headers.get('set-cookie')?.match(/wecratfs_csrf=([A-Za-z0-9_-]+)/)?.[1];
     assert(token);
     return {token,html:await response.text()};
   }));
   for(const guest of guests){
     assert(guest.html.includes(guest.token));
     for(const other of guests) if(other!==guest) assert(!guest.html.includes(other.token));
   }
 }
 for(const engine of [chromium,webkit]){
  const browser=await engine.launch();
  try{
   const page=await open(browser,'customer05','/products/blue-tote');
   await page.waitForFunction(()=>window.weevcraftsBackend);
   let reads=0,writes=0;
   await page.route('**/api/v1/auth/session',r=>++reads===1?r.abort():r.continue());
   assert.equal(await page.evaluate(()=>weevcraftsBackend.currentUser()),true);
   assert.equal(reads,2);
   // Drop a body after successful headers, then interrupt a delayed retry.
   const results=await page.evaluate(async()=>{
     const original=window.fetch;
     const path='/api/v1/test-read';
     let count=0;
     const intercept=handler=>{
       count=0;
       window.fetch=(url,...args)=>url===path?handler(++count):original(url,...args);
     };
     try {
       intercept(n=>n===1?{status:200,text:async()=>{throw new TypeError('interrupted')}}:new Response('{"ok":true}'));
       const recovered=await weevcraftsBackend.call(path);
       const bodyReads=count;
       intercept(()=>({status:200,text:async()=>{throw new TypeError('interrupted')}}));
       const uncertain=await weevcraftsBackend.call(path,{method:'POST'}).then(()=>false,e=>e.message.includes('confirm'));
       const posts=count;
       intercept(()=>new Response('busy',{status:503,headers:{'Retry-After':'3'}}));
       const controller=new AbortController();
       const pending=weevcraftsBackend.call(path,{signal:controller.signal}).catch(e=>e.name);
       setTimeout(()=>controller.abort(),50);
       const cancelled=await Promise.race([pending,new Promise(resolve=>setTimeout(()=>resolve('late'),1000))]);
       const attempts=count;
       intercept(()=>new Response('{}',{status:503,headers:{'Retry-After':'60'}}));
       const status=await weevcraftsBackend.call(path).catch(e=>e.status);
       return [recovered.ok,bodyReads,uncertain,posts,cancelled,attempts,status,count];
     } finally {window.fetch=original}
   });
   assert.deepEqual(results,[true,2,true,1,'AbortError',1,503,1]);
   await page.route('**/api/v1/cart/add',r=>{writes++;return r.abort()});
   assert.equal(await page.evaluate(()=>weevcraftsBackend.call('/api/v1/cart/add',{method:'POST',authenticated:true,body:{}}).then(()=>false,e=>e instanceof TypeError)),true);
   assert.equal(writes,1);
   await page.context().setOffline(true);
   await expect(page.locator('#connection-status')).toContainText('offline');
   await expect(page.locator('#connection-status')).toBeVisible();
   await page.screenshot({path:'.tmp/web-review/'+engine.name()+'-offline.jpg'});
   const dismiss=page.getByRole('button',{name:'Dismiss offline notice'});
   await dismiss.focus();
   await page.keyboard.press('Enter');
   await expect(page.locator('#connection-status')).toBeHidden();
   await page.context().setOffline(false);
   await expect(page.locator('#connection-status')).toContainText('restored');
   assert.equal(writes,1);
   await page.close();
   const seller=await open(browser,'owner01','/seller-admin/products/new');
   const title=seller.locator('input[name="name"]:visible').first();
   await title.fill('Unsaved local sample');
   await seller.context().setOffline(true);
   await expect(seller.locator('#connection-status')).toBeVisible();
   assert.equal(await title.evaluate(el=>el.form.dispatchEvent(new Event('submit',{bubbles:true,cancelable:true}))),false);
   await seller.context().setOffline(false);
   await expect(title).toHaveValue('Unsaved local sample');
   await seller.close();
   for(const [name,path] of [['marketplace01','/admin/finance'],['super01','/super-admin/homepage'],['support01','/admin/support']]){
    const portal=await open(browser,name,path);
    await portal.keyboard.press('Tab');
    await portal.screenshot({path:'.tmp/web-review/'+name+'.jpg'});
    assert(await portal.evaluate(()=>document.activeElement!==document.body && document.documentElement.scrollWidth<=innerWidth+1));
    await portal.context().setOffline(true);
    await expect(portal.locator('#connection-status')).toBeVisible();
    await portal.context().setOffline(false);
    await portal.close();
   }
   console.log(engine.name(),'read retry, single write, offline edits, finance, homepage and support passed');
  }finally{await browser.close()}
 }
})().catch(error=>{console.error(error);process.exitCode=1});
