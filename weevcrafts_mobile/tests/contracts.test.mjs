import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const read = file => readFileSync(new URL(file, import.meta.url),'utf8');
const spec = read('../../docs/api/openapi.yaml');
const generated = read('../src/api/schema.ts');
const routes = spec.split(/^  (?=\/api\/v1\/)/m).slice(1).map(section=>section.split('\n')[0].slice(0,-1));

test('each documented API path has one generated entry', () => {
  assert.equal(new Set(routes).size,routes.length);
  for(const path of routes) assert.ok(generated.includes('"'+path+'":'),path);
});
test('mobile stock controls match the server routes and accept legacy clients', () => {
  for (const [role,file] of [['seller','seller'],['ops','operations-admin']]) {
    const path = '/'+role+'/inventory/adjust';
    const block = spec.split('  /api/v1/mobile'+path+':')[1].split('\n  /api/')[0];
    assert.match(block,/post:/);
    assert.match(block,/X-Expected-Stock, in: header, required: false/);
    assert.match(block,/schemas\/InventoryAdjustment/);
    assert.ok(read('../src/features/workspace/'+file+'.tsx').includes("request('"+path+"'"));
    assert.ok(read('../../internal/transport/mobileapi/'+role+'.go').includes('"'+path+'"'));
  }
});
test('all fixed mobile routes in the Go dispatchers appear in the contract', () => {
  for(const file of ['auth','customer','handler','ops','public','seller']){
    const go=read('../../internal/transport/mobileapi/'+file+'.go');
    for(const [,path] of go.matchAll(/(?:path == |case )"(\/[^"]+)"(?::|\s|\)|$)/gm)){
      if (!path.endsWith('/')) assert.ok(routes.includes('/api/v1/mobile'+path),path);
    }
  }
});
