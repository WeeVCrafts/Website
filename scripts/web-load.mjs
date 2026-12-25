// Read-only mixed traffic against the Docker fixture. No remote target option.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {setTimeout as pause} from 'node:timers/promises';
const docker=(...args)=>execFileSync('docker',args,{encoding:'utf8'}).trim();
assert.equal(docker('port','weevqa-gateway-1','8080/tcp'),'127.0.0.1:19080');
assert.equal(docker('exec','weevqa-app-1','printenv','WECRATFS_PAYMENT_MODE'),'local');
const image=()=>docker('inspect','-f','{{.Image}}','weevqa-app-1');
const candidate=image();
const endpoints=['/','/products?availability=in-stock','/products/blue-tote','/api/v1/search?q=blue&limit=24','/api/v1/products'];
const seconds=Number(process.argv[2]||1800), users=Number(process.argv[3]||50);
assert(Number.isInteger(users)&&users>0&&users<=500&&seconds>0&&seconds<=3600);
const ramp=Number(process.argv[4]||0);
assert(Number.isFinite(ramp)&&ramp>=0&&ramp<seconds);
const measures=endpoints.map(()=>[]);
const errors={};
function failed(path,code){
  const key=path+' '+code;
  errors[key]=(errors[key]||0)+1;
}
let failures=0;
const end=performance.now()+seconds*1000;
async function shopper(index){
  if(ramp) await pause(1000*ramp*index/users);
  while(performance.now()<end){
    const n=index++%endpoints.length, start=performance.now();
    try{
      const response=await fetch('http://127.0.0.1:19080'+endpoints[n],{redirect:'error',signal:AbortSignal.timeout(10000)});
      const body=await response.text();
      if(response.status!==200||!body.length) failed(endpoints[n],response.status===503&&response.headers.get('retry-after')==='1'?'503 retry-after=1':response.status);
      else if(endpoints[n].startsWith('/api/')) JSON.parse(body);
    }catch(error){failed(endpoints[n],error.cause?.code||error.name)}
    measures[n].push(performance.now()-start);
    await pause(1000+Math.random()*500);
  }
}
await Promise.all(Array.from({length:users},(_,i)=>shopper(i)));
assert.equal(image(),candidate);
failures=Object.values(errors).reduce((a,b)=>a+b,0);
console.log({candidate,users,seconds,ramp,failures,errors});
for(const [n,values] of measures.entries()){
  values.sort((a,b)=>a-b);
  const percentile=p=>Math.round(values[Math.ceil(values.length*p)-1]);
  console.log(endpoints[n],{samples:values.length,p50:percentile(.5),p95:percentile(.95),p99:percentile(.99)});
  if(percentile(.95)>=500||percentile(.99)>=1000)process.exitCode=1;
}
assert.equal(failures,0);
