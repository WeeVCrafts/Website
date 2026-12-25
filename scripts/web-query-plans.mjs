// Measure the actual application queries against synthetic data. Never print rows.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {readFileSync} from 'node:fs';
const run=(...args)=>execFileSync('docker',args,{encoding:'utf8'}).trim();
assert.equal(run('inspect','-f','{{index .Config.Labels "com.docker.compose.project"}}','weevqa-postgres-1'),'weevqa');
assert.equal(run('port','weevqa-gateway-1','8080/tcp'),'127.0.0.1:19080');
const query=sql=>run('exec','weevqa-postgres-1','psql','-X','-v','ON_ERROR_STOP=1','-U','wecratfs','-Atc','BEGIN READ ONLY; SET LOCAL statement_timeout=5000; '+sql+';COMMIT').split('\n').slice(2,-1).join('\n');
function extract(path,marker){
 const sql=readFileSync(path,'utf8').split(marker)[1].split('`')[1].trim();
 assert.match(sql,/^SELECT /);
 return sql;
}
const plans={
 categories:extract('internal/web/handlers/live_storefront.go','func (h *LiveStorefrontHandler) categories('),
 wishlist:extract('internal/adapters/postgres/commerce_repository.go','func (r *CommerceRepository) ListWishlist(').replace('$1','(SELECT min(user_id) FROM wishlist_items)'),
 reconciliation:'SELECT seller_id, sum(gross_cents), sum(commission_cents), sum(net_cents) FROM seller_ledger GROUP BY seller_id'
};
for(const [name,sql] of Object.entries(plans)){
 const [plan]=JSON.parse(query('EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) '+sql));
 const scans=[];
 function visit(p){
   if(p['Node Type']==='Seq Scan')scans.push(p['Relation Name']);
   for(const child of p.Plans||[])visit(child);
 }
 visit(plan.Plan);
 console.log(name,{ms:plan['Execution Time'],rows:plan.Plan['Actual Rows'],diskBlocks:plan.Plan['Shared Read Blocks'],sequential:scans});
}
const counts=query('SELECT count(*), count(*) FILTER (WHERE gross_cents-commission_cents-other_deductions_cents<>net_cents) FROM seller_ledger').split('|').map(Number);
assert(counts[0]>0);
assert.equal(counts[1],0);
console.log(counts[0],'ledger entries balanced');
