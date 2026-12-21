import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';

const source = readFileSync(new URL('./Diagnostics.js',import.meta.url),'utf8')
  .split('export function Diagnostics')[0].replace(/^import .*$/gm,'');
test('QA records only summaries and preserves request and error behavior',async()=>{
  let stored='',handler,prior,changed,failWrite=false;
  class File {
    get exists(){ return !!stored; }
    create(){}
    textSync(){return stored;}
    write(data){if (failWrite) throw new Error('disk full'); stored=data;}
  }
  const response={status:503};
  const failure = new Error('PRIVATE');
  function launch(){
    const context = {File,Paths:{},URL,
      AppState:{addEventListener:(_,cb)=>{changed=cb;}},
      ErrorUtils:{getGlobalHandler:()=>e=>{prior=e;},setGlobalHandler:h=>{handler=h;}},
      fetch:async(_,options)=>{if(options?.reject) throw failure;return response;}};
    vm.runInNewContext(source,context);
    return context.fetch;
  }
  let request=launch();
  const target='http://localhost/api/v1/mobile/orders/PRIVATE?token=PRIVATE';
  assert.equal(await request(target,{headers:{Authorization:'PRIVATE'},body:'PRIVATE'}),response);
  await assert.rejects(request(target,{reject:true}),e=>e===failure);
  await assert.rejects(request(target,{reject:true,signal:{aborted:true}}),e=>e===failure);
  await request('https://localhost/api/v1/mobile/ops/orders/PRIVATE?token=PRIVATE');
  await request('https://localhost/api/v1/mobile/ops/PRIVATE');
  assert.match(stored,/ops\/orders HTTP 503/);
  assert.match(stored,/ops HTTP 503/);
  handler(failure,true);
  assert.equal(prior,failure);
  changed('background');
  request=launch();
  for(const s of ['orders HTTP 503','orders network failure','orders aborted','fatal Error','app background']) assert.ok(stored.includes(s));
  assert.doesNotMatch(stored,/PRIVATE|localhost|Authorization/);
  for(let i=0;i<125;i++) await request(target);
  assert.equal(stored.split('\n').length,120);
  failWrite=true;
  assert.equal(await request(target),response);
});
