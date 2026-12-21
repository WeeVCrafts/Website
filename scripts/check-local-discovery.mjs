// Read-only diagnostic for the synthetic QA catalog. No configurable host or redirects.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { getCatalogPage } from '../weevcrafts_mobile/src/api/catalog.ts';
const run = (cmd,...args) => execFileSync(cmd,args,{encoding:'utf8'}).trim();
const origin='http://127.0.0.1:19080';
globalThis.__DEV__=true;
process.env.EXPO_PUBLIC_API_URL=origin;
const sha=run('git','rev-parse','HEAD');
const image=run('docker','inspect','-f','{{.Image}}','weevqa-app-1');
function verifyTarget(){
  assert.equal(run('docker','port','weevqa-gateway-1','8080/tcp'),'127.0.0.1:19080');
  assert.equal(run('docker','exec','weevqa-app-1','printenv','SOURCE_COMMIT'),sha);
  assert.equal(run('docker','inspect','-f','{{.Image}}','weevqa-app-1'),image);
}
verifyTarget();
const read=async path=>{
  const r=await fetch(origin+path,{redirect:'error',signal:AbortSignal.timeout(15000)});
  assert.equal(r.status,200,path);
  return r.text();
};
const bands=[
  ['under-1000',0,100000],['under-1500',0,150000],['1000-2500',100000,250000],
  ['2500-5000',250000,500000],['over-5000',500000,Infinity],
];
const all=await getCatalogPage('',undefined,0,AbortSignal.timeout(15000));
assert.ok(all.total>0 && all.total===all.products.length,'Use the small QA fixture');
for(const [price,low,high] of bands){
  const expected=all.products.filter(p=>p.available>0 && p.price_cents>=low && p.price_cents<high);
  const result=await getCatalogPage('',undefined,0,AbortSignal.timeout(15000),undefined,price,true);
  const slugs=items=>items.map(x=>x.slug).sort();
  assert.deepEqual(slugs(result.products),slugs(expected),price);
  const html=await read('/products?price='+price+'&availability=in-stock');
  for(const product of all.products){
    assert.equal(html.includes('href="/products/'+product.slug+'"'),expected.includes(product),price+' '+product.slug);
  }
  console.log(price,expected.length,'matching products');
}
const pages=['/','/products','/api/v1/mobile/public/bootstrap?compact=1','/api/v1/search?availability=in-stock&limit=8'];
const steady=process.argv.includes('--steady');
console.log('Local diagnostic',sha,image);
async function sample(seconds, label){
  verifyTarget();
  const timings=pages.map(()=>[]);
  const start=performance.now();
  let offered=0,failed=0;
  // Two requests per second maximum, one in flight. No catch-up bursts.
  do {
    const index=offered++%pages.length;
    const at=performance.now();
    try {await read(pages[index]);timings[index].push(performance.now()-at);}
    catch {failed++;}
    await delay(Math.max(500-(performance.now()-at),1));
  } while(performance.now()-start<seconds*1000);
  verifyTarget();
  console.log({label,offered,failed,elapsedSeconds:Math.round((performance.now()-start)/1000)});
  for (const [i,values] of timings.entries()){
    values.sort((a,b)=>a-b);
    const ms=p=>Math.round(values[Math.ceil(values.length*p)-1]);
    console.log(pages[i],{count:values.length,p50:ms(.5),p95:ms(.95),p99:ms(.99)});
  }
  assert.equal(failed,0);
}
if(steady){await sample(300,'warmup');for(let i=1;i<=2;i++)await sample(900,'steady '+i);}
else await sample(40,'smoke');
