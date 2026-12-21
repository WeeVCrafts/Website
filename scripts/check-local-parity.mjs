// Local Docker fixtures only. Leave the session endpoints and credentials out of logs.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { readSession, workspaceRequest, WorkspaceError } from '../weevcrafts_mobile/src/api/workspace.ts';

const run = (cmd,...args) => execFileSync(cmd,args,{encoding:'utf8'}).trim();
assert.equal(run('docker','port','weevqa-gateway-1','8080/tcp'),'127.0.0.1:19080');
assert.equal(run('docker','exec','weevqa-app-1','printenv','SOURCE_COMMIT'),run('git','rev-parse','HEAD'));
globalThis.__DEV__ = true;
const origin = 'http://127.0.0.1:19080';
process.env.EXPO_PUBLIC_API_URL = origin;
async function load(path) {
  const response = await fetch(origin+'/api/v1/mobile/public/'+path,{redirect:'error'});
  assert.equal(response.status,200);
  assert.match(response.headers.get('cache-control'),/no-store/);
  const body = await response.text();
  return {data: JSON.parse(body).data, bytes: Buffer.byteLength(body)};
}
const full = await load('bootstrap');
const compact = await load('bootstrap?compact=1');
assert.ok(full.data.featured_products.length > 0);
assert.deepEqual(compact.data, {...full.data,featured_products:[]});
assert.equal(compact.data.contract_version,1);
assert.ok(compact.data.categories.some(c => c.in_stock_count > 0));
assert.ok(compact.bytes < full.bytes);
console.log('Bootstrap bytes, full and compact',full.bytes,compact.bytes);
const counts = new Map(compact.data.categories.map(c => [c.slug,c.in_stock_count]));
const emptyCampaigns = new Set();
for (const slide of compact.data.hero_slides) {
  for (const action of [slide.button,slide.secondary]) {
    if (!action?.url) continue;
    const link = new URL(action.url,origin);
    const category = link.searchParams.get('category');
    if (link.pathname === '/products' && category && !counts.get(category)) {
      emptyCampaigns.add(category);
    }
  }
}
console.log('Categories requiring campaign review:', [...emptyCampaigns].join(', ') || 'none');
if (process.argv.includes('--require-stock')) assert.equal(emptyCampaigns.size,0,'Campaign inventory needs review');
const directory = (await load('makers')).data;
assert.ok(directory.length > 0);
assert.deepEqual((await load('makers?limit=1')).data,directory.slice(0,1));
assert.deepEqual((await load('makers?limit=1&offset=1')).data,directory.slice(1,2));
const empty=(await workspaceRequest('/cart')).items;
assert.deepEqual(empty,[]);
await assert.rejects(workspaceRequest('/cart',{token:'invalid-local-session'}),e=>e instanceof WorkspaceError && e.status===401);
console.log('Directory pagination, anonymous cart and expired token passed');
const password = readFileSync('cmd/seed-demo/main.go','utf8').match(/const demoPassword = "([^"]+)"/)[1];
for (const [name,role] of [['super01','super_admin'],['marketplace01','admin'],['owner01','seller'],['customer03','customer']]) {
  const s=readSession(await workspaceRequest('/auth/login',{method:'POST',body:{email:'demo.'+name+'@weevcrafts.local',password}}));
  assert.equal(s?.role,role);
  const options={token:s.token};
  try {
    const denied=e=>e instanceof WorkspaceError && e.status===403;
    if (role==='admin'||role==='super_admin') {
      const dash=await workspaceRequest('/ops/dashboard',options);
      assert.equal(dash.role,role);
      if(role==='super_admin') {
        const ready=await workspaceRequest('/ops/checkout-readiness',options);
        assert.equal(Boolean(dash.checkout_ready),ready.ready);
        assert.ok(Array.isArray(ready.checks)&&ready.checks.length>0);
        const count=run('docker','exec','weevqa-postgres-1','psql','-U','wecratfs','-Atc',"select count(*) from marketplace_setup_submissions where status='submitted'");
        assert.equal(dash.pending_fulfillment_reviews,Number(count));
      } else assert.equal(dash.checkout_ready,undefined);
    } else await assert.rejects(workspaceRequest('/ops/dashboard',options),denied);
    if(role!=='super_admin') await assert.rejects(workspaceRequest('/ops/checkout-readiness',options),denied);
    const adjustment={...options,method:'POST',body:{VariantID:0,Delta:1,Reason:'Local validation'}};
    if(role!=='super_admin') await assert.rejects(workspaceRequest('/ops/inventory/adjust',adjustment),denied);
    if(role==='admin'||role==='super_admin'){
      const finance=await workspaceRequest('/ops/finance',options);
      for (const key of ['ledger','failed_payments','refunds']) assert.ok(Array.isArray(finance[key]),key);
      const totals=await workspaceRequest('/ops/finance/reconciliation?date=2026-12-18',options);
      assert.equal(totals.date,'2026-12-18');
      for (const key of ['captured_cents','refunds_cents','shipping_cents','commission_cents','reversals_cents','payouts_cents']) assert.ok(Number.isSafeInteger(totals[key]),key);
      await assert.rejects(workspaceRequest('/ops/finance/reconciliation?date=invalid',options),e=>e.status===422);
    } else await assert.rejects(workspaceRequest('/ops/finance',options),denied);
    if(role==='super_admin'){
      await assert.rejects(workspaceRequest('/ops/inventory/adjust',{...adjustment,headers:{'X-Expected-Stock':'NaN'}}),e=>e.status===400 && e.code==='INVALID_STOCK');
    }
    if(role==='seller'){
      const analytics=await workspaceRequest('/seller/analytics?days=7',options);
      assert.equal(analytics.trend_cents.length,7);
      assert.equal(analytics.trend_cents.reduce((total,n)=>total+n,0),analytics.gross_cents);
      const center=await workspaceRequest('/seller/privacy',options);
      const profile=await workspaceRequest('/seller/account',options);
      assert.equal(typeof profile.display_name,'string');
      const prefs=await workspaceRequest('/seller/notification-preferences',options);
      assert.equal(typeof prefs.order_updates,'boolean');
      assert.equal(typeof center.email_marketing,'boolean');
      await assert.rejects(workspaceRequest('/seller/privacy/delete',{...options,method:'POST',body:{}}),e=>[403,404,405].includes(e.status));
      const queue=await workspaceRequest('/seller/fulfillment',options);
      for(const id of Object.keys(queue.OrderItems ?? {})) assert.ok(queue.Orders.some(o=>o.ID===Number(id)));
      const list=await workspaceRequest('/seller/inventory',options);
      assert.ok(list.length>0);
      const item=list[0];
      const stale={...adjustment,body:{...adjustment.body,VariantID:item.VariantID},headers:{'X-Expected-Stock':String(item.AvailableQuantity+1)}};
      await assert.rejects(workspaceRequest('/seller/inventory/adjust',stale),e=>e.status===409 && e.code==='STOCK_CHANGED');
      const after=await workspaceRequest('/seller/inventory',options);
      assert.equal(after.find(row=>row.VariantID===item.VariantID)?.AvailableQuantity,item.AvailableQuantity);
    }
    console.log(role,'access passed');
  } finally {
    await workspaceRequest('/auth/logout',{...options,method:'POST'});
  }
}
