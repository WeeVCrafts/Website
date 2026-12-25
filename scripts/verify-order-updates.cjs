const {chromium,expect}=require('@playwright/test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {execFileSync}=require('node:child_process');
const run=(cmd,...args)=>execFileSync(cmd,args,{encoding:'utf8'}).trim();
const origin='http://127.0.0.1:19080';
assert.equal(run('docker','port','weevqa-gateway-1','8080/tcp'),'127.0.0.1:19080');
assert.equal(run('docker','exec','weevqa-app-1','printenv','WECRATFS_PAYMENT_MODE'),'local');
const password=fs.readFileSync('cmd/seed-demo/main.go','utf8').match(/const demoPassword = "([^"]+)"/)[1];
fs.mkdirSync('.tmp/wa',{recursive:true});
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
 const browser=await chromium.launch();
 try {
  for(const width of [360,1280]){
   for(const [name,path,label] of [
     ['owner01','/seller-admin/orders/WCDEMO1001','detail'],
     ['customer01','/orders','history'],
     ['owner01','/seller-admin/orders?q=Indigo%20Everyday%20Tote','seller'],
     ['super01','/super-admin/system-health','delivery']
   ]){
    const page=await open(browser,name,path,width);
    const panel=label==='delivery';
    const seller=label==='seller';
    const target=page.getByText(panel?'WhatsApp order delivery':seller?'Indigo Everyday Tote':'Madhubani Painting',{exact:false}).first();
    await expect(target).toBeVisible();
    await target.scrollIntoViewIfNeeded();
    if(panel) await expect(page.getByText('Delivery history temporarily unavailable.')).toHaveCount(0);
    else {
     const photo=page.locator(seller?'.sr-product-cell img[src*="blue-tote"]':'img[src*="madhubani-tree"]').first();
     await expect(photo).toBeVisible();
     await expect.poll(()=>photo.evaluate(i=>i.naturalWidth)).toBeGreaterThan(0);
     await expect(page.getByText('WhatsApp order delivery')).toHaveCount(0);
    }
    assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
    await page.screenshot({path:'.tmp/wa/'+label+width+'.png'});
    if(seller){
     const link=page.locator('a[href^="/seller-admin/orders/"]').filter({hasText:'#WC'}).first();
     await link.focus();
     await page.keyboard.press('Enter');
     await page.waitForURL(/orders\/WC/);
     await expect(page.getByText('Indigo Everyday Tote').first()).toBeVisible();
    }
    await page.close();
    console.log(label,width,'passed');
   }
  }
 } finally {await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
