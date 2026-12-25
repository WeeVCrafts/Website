// Only create a private draft on the local synthetic storefront. Never publish.
const {chromium,expect}=require('@playwright/test');
const {execFileSync}=require('node:child_process');
const fs=require('node:fs');
const assert=require('node:assert/strict');
const docker=(...args)=>execFileSync('docker',args,{encoding:'utf8'}).trim();
const origin='http://127.0.0.1:19080';
assert.equal(docker('port','weevqa-gateway-1','8080/tcp'),'127.0.0.1:19080');
assert.equal(docker('exec','weevqa-app-1','printenv','WECRATFS_PAYMENT_MODE'),'local');
const password=fs.readFileSync('cmd/seed-demo/main.go','utf8').match(/const demoPassword = "([^"]+)"/)[1];
(async()=>{
 const browser=await chromium.launch();
 try{
  const page=await browser.newPage({baseURL:origin,viewport:{width:390,height:844}});
  await page.route('**/*',r=>new URL(r.request().url()).origin===origin?r.continue():r.abort());
  await page.goto('/',{waitUntil:'domcontentloaded'});
  const categories=await page.request.get('/api/v1/mobile/public/bootstrap?compact=1');
  const stock=new Map((await categories.json()).data.categories.map(c=>[c.slug,c.in_stock_count]));
  const links=await page.locator('[data-hero-slide] a,.home-collection-grid a,.sf-product-section a').evaluateAll(links=>links.map(a=>a.href));
  assert(links.length);
  for(const link of links){
    const url=new URL(link), category=url.searchParams.get('category');
    if(category&&url.pathname==='/products')assert(stock.get(category)>0,category);
  }
  console.log('Checked',links.length,'promotional and product links');
  const login=await page.request.post('/api/v1/auth/login',{data:{email:'demo.super01@weevcrafts.local',password},maxRedirects:0});
  assert.equal(login.status(),200);
  await page.goto('/super-admin/homepage',{waitUntil:'domcontentloaded'});
  await page.getByRole('button',{name:'New draft from published homepage'}).click();
  await expect(page).toHaveURL(/draft=\d+/);
  const warnings=page.locator('.admin-notice').filter({hasText:'has no available products'});
  await expect(warnings).toHaveCount(2);
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  fs.mkdirSync('.tmp/web-review',{recursive:true});
  await page.screenshot({path:'.tmp/web-review/stock-warnings.jpg'});
  console.log('Both synthetic empty campaigns flagged on the draft');
 }finally{await browser.close()}
})().catch(err=>{console.error(err);process.exitCode=1});
