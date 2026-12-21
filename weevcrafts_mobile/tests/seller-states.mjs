// Extended, isolated seller walkthrough. No API request reaches a provider.
import {chromium} from 'playwright';
import {mkdirSync} from 'node:fs';
import assert from 'node:assert/strict';
const origin='http://127.0.0.1:8086';
const width=Number(process.env.WEEV_WIDTH||390);
const dir='../.tmp/seller-studio/states-'+width;
mkdirSync(dir,{recursive:true});
const browser=await chromium.launch();
const page=await browser.newPage({viewport:{width,height:844}});
page.setDefaultTimeout(8000);
const errors=[];
page.on('pageerror',err=>errors.push(err.name));
const now=new Date().toISOString();
const product={id:7,sku:'CLAY-7',name:'Floral mug set',category_slug:'gifts',category_name:'Gifts',status:'draft',
  price_cents:85000,stock:2,description:'Pair of hand-painted earthenware mugs.',returnable:true,return_window_days:7,image_url:'/craft.webp'};
const ticket={id:2048,status:'open',subject:'Courier pickup',order_number:'WC-1042'};
const plan={carton_id:1,carton_name:'Medium',outside_mm:{L:320,W:240,H:160},weight_grams:1800,items:{2:1}};
const order={ID:42,Number:'WC-1042',SellerStage:'placed',Status:'paid'};
let stage='placed',separate=false,stock=2,offline=false,expired=false;
await page.route('**/*',async route=>{
  const request=route.request(),url=new URL(request.url());
  if(url.origin===origin)return route.continue();
  if(url.pathname==='/craft.webp')return route.fulfill({path:'../web/assets/images/customer/responsive/ceramic-mugs-640.webp'});
  if(url.origin!=='http://127.0.0.1:19080')return route.abort();
  const path=url.pathname.replace('/api/v1/mobile','');
  const ok=data=>route.fulfill({json:{data}});
  const fail=(status,code,message)=>route.fulfill({status,json:{error:{code,message}}});
  if(expired)return fail(401,'UNAUTHENTICATED','Your session ended. Sign in again.');
  if(path==='/auth/login')return ok({authenticated:true,token:'synthetic',expires_at:new Date(Date.now()+2592000000).toISOString(),capabilities:{role:'seller'},user:{id:3,roles:['seller'],display_name:'Clay & Co.'}});
  if(path==='/seller/fulfillment'){
    const key=url.searchParams.get('order_number');
    if(offline)return route.abort();
    if(!url.searchParams.has('order_number'))return ok({Orders:[{...order,SellerStage:stage},...['packing','ready_to_ship','cancelled'].map((key,i)=>({...order,ID:50+i,Number:'WC-'+key,SellerStage:key}))],OrderItems:{42:[{Name:product.name,Quantity:1,PaidCents:85000,ImageURL:product.image_url}]}});
    const phase=key==='WC-1042'?'placed':key.slice(3);
    return ok({...order,Number:key,Lines:[{Name:product.name,Quantity:2,VariantID:2,ID:21,Cancelled:phase==='cancelled'?1:0}],
      Sellers:[{SellerID:7,Revision:1,Status:phase,PackingPlan:[{plan,pickup_location:'Khurja studio'}],PackingReviewKey:'key'}],
      Packages:[{ID:1,Status:phase==='packing'?'pickup_booked':'created',AWB:'LOCAL-42',Courier:'Demo carrier',DeliveryMethod:'manual',
        CancellationRequested:phase==='cancelled',Items:[{Name:product.name,SKU:product.sku,Quantity:1}],Scans:[{ScannedAt:now,Location:'Khurja',Activity:'Parcel scanned'}]}]});
  }
  if(path.endsWith('/action'))return fail(409,'ORDER_CHANGED','Refresh order');
  if(path==='/seller/profile')return ok({display_name:'Clay & Co.',public_location:'Khurja',status:'active'});
  if(path==='/seller/analytics')return ok({gross_cents:2468000,orders_count:32,units_sold:40,days:7,trend_cents:[90000,371000,130000,655000,216000,370000,636000],top_products:[{name:product.name,units:4,revenue_cents:340000}]});
  if(path==='/seller/earnings')return ok({open_net_cents:744200,summary:{UnitsSold:40,GrossSalesCents:2468000,DeliveredOrders:24},settlements:[{id:104,net_cents:824000,gross_cents:900000,commission_cents:76000,status:'paid',created_at:now}]});
  if(path==='/seller/inventory')return ok([{VariantID:2,ProductName:product.name,Status:'active',SKU:product.sku,AvailableQuantity:stock,ReservedQuantity:1,image_url:product.image_url}]);
  if(path==='/seller/inventory/adjust'){stock+=request.postDataJSON().Delta;return ok({status:'adjusted'});}
  if(path==='/seller/products')return ok([product,{...product,id:8,name:'Clay planter',status:'archived'}]);
  if(path==='/seller/products/7')return ok({product,variants:[{ID:2,Name:'Ivory',SKU:product.sku,PriceCents:85000,Available:2}],media:[{id:1,url:product.image_url,is_primary:true}]});
  if(path==='/seller/packaging')return ok({Options:[{ID:2,Product:product.name,SKU:product.sku,Measured:true}]});
  if(path==='/seller/packaging/fit')return ok({Box:plan,Pickup:'Khurja studio',SeparateOrigins:separate});
  if(path==='/seller/returns')return ok({returns:[{ID:2,OrderNumber:order.Number,Reason:'Chipped rim',Status:'requested'}],claims:[{ID:3,Kind:'damage',Status:'open',Reason:'Damaged in transit'}]});
  if(path==='/seller/confirmations')return ok(['open','answered'].map((Status,i)=>({ID:i+1,Status,CaseNumber:'CF-'+(12+i),Question:'Was the parcel collected?',Messages:i?[{Author:'Studio',Body:'Collected yesterday.'}]:[]})));
  if(path==='/seller/support')return ok([ticket]);
  if(path==='/seller/support/2048')return ok({ticket,messages:[{id:1,body:'Please confirm the next pickup.',author:'Studio',author_role:'seller'}],attachments:[{id:1,file_name:'parcel.jpg'}]});
  if(path==='/seller/account')return ok({display_name:'Meera Rao',username:'claystudio',email:'studio@example.invalid',email_verified:true});
  if(path==='/notifications')return ok({items:[{id:1,title:'Pickup scheduled',body:'The courier will collect your package.',unread:true,created_at:now}]});
  if(path==='/seller/notification-preferences')return ok({order_updates:true,maker_messages:true,maker_stories:false});
  if(path==='/auth/sessions')return ok([{id:'this',user_agent:'Android phone',current:true,last_seen_at:now,created_at:now,expires_at:now}]);
  if(path==='/seller/privacy')return ok({email_marketing:false,consents:[{purpose:'analytics',granted:false,created_at:now}],requests:[{id:2,type:'access',status:'pending'}]});
  return ok(null);
});
const btn=name=>page.getByRole('button',{name,exact:typeof name==='string'}).last();
const click=async name=>{await btn(name).click();};
const tab=async name=>{await page.getByRole('tab',{name,exact:true}).last().click();await page.waitForTimeout(380);};
const open=async name=>{await tab('More');await click(name);await page.waitForTimeout(400);};
const field=async(label,value)=>page.getByLabel(label,{exact:true}).last().fill(value);
const capture=async(id,match)=>{
  await page.waitForTimeout(350);
  if(match)await page.getByText(match).last().waitFor();
  const body=await page.locator('body').innerText();
  assert.ok(!/This screen could not load|NaN|undefined|Uncaught Error/.test(body),'Invalid state '+id);
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  await page.screenshot({path:dir+'/'+String(id).padStart(2,'0')+'.png'});
  console.log('PASS',id);
};
const close=async()=>click(/^Close /);
const start=Number(process.env.FROM||1);
try{
  await page.goto(origin+'/account',{timeout:120000});
  await page.getByLabel('Username or email').waitFor();
  if(start<=1){
    await capture(68);await click('Create account');await capture(69);
    await page.getByRole('link',{name:'Privacy Policy'}).last().click();await capture(74);await click('Close');
    await click('Back to sign in');await click('Reset password');await capture(72);
    await click('I already have a reset token');await capture(73);await click('Back to sign in');
  }
  await field('Username or email','studio');await field('Password','fixture');await click('Sign in');
  await btn('Box fit').waitFor();
  if(start<=2){
    await capture(2);await tab('Studio');await capture(1,'Clay & Co.');await click('See all');await capture(3);
    await tab('Orders');await capture(4);await click('Filters');await capture(5);await close();
    await click('View fulfillment WC-1042');await capture(6);await click('Reject order');await capture(7);await click('Cancel');
  }
  if(start<=8){
    for(stage of ['packing','ready_to_ship','cancelled']){
      await tab('More');await tab('Orders');await click('View fulfillment WC-'+stage);await page.waitForTimeout(500);
      if(stage==='packing'){
        await capture(8,'Prepare items');
        for(const [id,title] of [[9,'Carton plan'],[10,'Packages & labels'],[14,'Pickup booked']]){
          await page.getByText(title,{exact:false}).last().scrollIntoViewIfNeeded();await capture(id);
        }
        await click('Packing slip PDF');await capture(11);await close();
        await click('Shipment details');await capture(16);await close();
        await click('Mark ready to ship');await capture(13);await click('Cancel');
      }else if(stage==='ready_to_ship'){await click('Manual dispatch');await capture(15);await click('Cancel');}
      else await capture(17,'Cancelled items');
    }
    await tab('More');await tab('Orders');await click(/^Shipped /);await capture(76,'You’re caught up');
  }
  if(start<=18){
    await open('Box fit');await capture(18);await click(/^Item 1/);await capture(19);
    for(separate of [false,true]){
      await click('Floral mug set · CLAY-7');await click('Floral mug set · CLAY-7');await click('Check box fit');await capture(separate?21:20,separate?'Separate boxes':'Box fit result');await click('Clear');
    }
  }
  if(start<=22){
    await tab('Products');await capture(22);await click('New listing');await capture(24);
    await field('Product title',product.name);await field('Price (₹)','850');await click('Continue');await capture(25);
    await page.goBack();await click(/^Archived /);await capture(35);await click(/^Draft /);
    await click('Listing details');await capture(23);await click('Edit listing');await capture(26);
    await click('Variants');await capture(27);await click('Add variant');await capture(28);await close();
    await click('Edit');await capture(29);await close();await click('Photos');await capture(30);
    await click('Archive');await capture(34);await click('Cancel');await click('Submit for review');await capture(32);
    await click('Submit for review');await capture(33,'Listing submitted');
  }
  if(start<=36){
    await open('Stock levels');await capture(36);await field('Search seller inventory','Unknown');await capture(77);await click('Clear filters');
    await click('Adjust stock');await capture(37);await click('-5');await capture(38);await click('+5');await field('Audit reason','Fresh studio batch');await click('Apply adjustment');await capture(39,'Stock updated');await click('Back to inventory');
    await tab('Earnings');await capture(40);await click('Settlement details');await capture(41);await close();
    await open('Store analytics');await capture(42);await open('Returns & claims');await capture(43);await click('Return details');await capture(44);await close();await click(/^Policy claims/);await capture(45);
  }
  if(start<=46){
    await open('Confirmations');await capture(46);await click('Reply');await capture(47);await click('Cancel');await click('Answered');await capture(48);
    await open('Support cases');await capture(49);await click('New case');await capture(50);await close();await click('Open');await capture(51);await click(/^Attachments/);await capture(52);
    await open('Studio profile');await capture(54);await click('Edit studio profile');await capture(55);
  }
  if(start<=56){
    await open('My profile & password');await capture(56);await click('My profile');await capture(57);await click('Change password');await capture(58);
    await open('Notifications');await capture(59);await click('View notification');await capture(60);await close();await click('Alert preferences');await capture(61);
    await open('Devices & sessions');await capture(62);await click(/^Revoke all sessions/);await capture(63);await click('Cancel');
    await open('Privacy centre');await capture(64);await click('Consent history');await capture(65);await close();
    await page.getByText('Privacy requests',{exact:true}).last().scrollIntoViewIfNeeded();await capture(66);
    await click('Delete account');await click('Request account deletion');await capture(67);await click('Cancel');
  }
  assert.deepEqual(errors,[]);
} catch(e){console.log((await page.locator('body').innerText()).slice(-420));throw e;}
finally{await browser.close();}
