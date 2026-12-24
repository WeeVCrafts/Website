// Read-only seller journeys against local, isolated weevqa. Never send login data outside loopback.
import {readFileSync,mkdirSync} from 'node:fs';
import {execFileSync} from 'node:child_process';
import {chromium} from 'playwright';
import assert from 'node:assert/strict';

const origin='http://127.0.0.1:19080';
const app='http://127.0.0.1:8086';
assert.equal(execFileSync('docker',['port','weevqa-gateway-1','8080/tcp'],{encoding:'utf8'}).trim(),'127.0.0.1:19080');
assert.equal(execFileSync('docker',['exec','weevqa-app-1','printenv','WECRATFS_LOCAL_MODE'],{encoding:'utf8'}).trim(),'true');
const password=readFileSync('../cmd/seed-demo/main.go','utf8').match(/const demoPassword = "([^"]+)"/)[1];
const browser=await chromium.launch();
const folder='../.tmp/seller-studio';
const errors=[];
const visits={Studio:'workspace-home',Orders:'fulfillment',Products:'sellerCatalog',Earnings:'sellerEarnings',
  'Stock levels':'sellerInventory','Studio profile':'sellerSetup',Confirmations:'sellerConfirmations',
  'Support cases':'sellerSupport','Returns & claims':'sellerReturns','Store analytics':'sellerAnalytics',
  'My profile & password':'profile',Notifications:'notifications','Devices & sessions':'sessions',
  'Privacy centre':'privacy','Box fit':'packaging'};
try{
for(const width of [390,320]){
  const page=await browser.newPage({viewport:{width,height:844}});
  const dir=folder+'/'+width;
  mkdirSync(dir,{recursive:true});
  page.setDefaultTimeout(11000);
  page.on('requestfailed',req=>console.log('request failed',new URL(req.url()).pathname));
  page.on('pageerror',e=>errors.push(e.name));
  await page.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin===app)return route.continue();
    if(url.origin!==origin)return route.abort();
    if(req.method()==='OPTIONS')return route.fulfill({status:204,headers:{'access-control-allow-origin':app,'access-control-allow-methods':'GET,POST,OPTIONS,DELETE','access-control-allow-headers':'*'}});
    if(req.method()!=='GET'&&!['/api/v1/mobile/auth/login','/api/v1/mobile/auth/logout','/api/v1/mobile/push'].includes(url.pathname))return route.abort();
    const response=await route.fetch({maxRedirects:0,headers:{...req.headers(),origin:origin,referer:origin+'/'}});
    const optionalLocalPush = url.pathname === '/api/v1/mobile/push' && response.status() === 404;
    if(response.status()>=400 && ![401,403].includes(response.status()) && !optionalLocalPush)errors.push(url.pathname+' '+response.status());
    if(url.pathname.startsWith('/api/') && response.headers()['content-type']?.includes('json')){
      const json=await response.json();
      return route.fulfill({status:response.status(),json,headers:{'access-control-allow-origin':app}});
    }
    await route.fulfill({response,headers:{...response.headers(),'access-control-allow-origin':app}});
  });
  const button=name=>page.getByRole('button',{name,exact:true}).last();
  const tab=name=>page.getByRole('tab',{name,exact:true}).last();
  const capture=async id=>{
    await page.waitForTimeout(450);
    await page.getByLabel('Loading workspace').first().waitFor({state:'hidden'});
    const body=await page.locator('body').innerText();
    assert.ok(!/This screen could not load|Connection lost|NaN|undefined|Access restricted|Retry\b/.test(body),id+' failed');
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
    await page.screenshot({path:dir+'/'+id+'.png'});
    console.log(width,id);
  };
  await page.goto(app+'/account',{timeout:120000});
  await page.getByLabel('Username or email').fill('demo.owner01@weevcrafts.local');
  await page.getByLabel('Password',{exact:true}).fill(password);
  await button('Sign in').press('Enter');
  await page.waitForTimeout(1200);
  await page.getByText('Studio tools',{exact:true}).first().waitFor();
  await capture('tools');
  for(const [name,id] of Object.entries(visits)){
    const primary=['Studio','Orders','Products','Earnings'].includes(name);
    await (primary?tab(name):button(name)).click();
    await page.waitForURL(url=>url.pathname.endsWith('/'+id));
    await capture(id);
    if(id==='sellerCatalog'){
      await button('Listing details').click();
      await page.getByText('Saved price',{exact:true}).or(page.getByText('Available',{exact:true})).first().waitFor();
      await capture('listing');
      await page.goBack();
    }
    if(primary)await tab('More').click();else await page.goBack();
    await page.waitForURL('**/account');
  }
  await button('Sign out').click();
  await page.getByText('Welcome back',{exact:true}).filter({visible:true}).first().waitFor();
  await page.getByLabel('Username or email').filter({visible:true}).first().waitFor();
  assert.equal(await button('Sign out').count(),0);
  await page.close();
}
assert.deepEqual(errors,[]);
}finally{await browser.close();}
