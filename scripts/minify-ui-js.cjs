const fs=require('node:fs/promises');const path=require('node:path');const esbuild=require('esbuild');
async function main(){
 const root=path.resolve(__dirname,'../web/assets/js');
 const monitoring=await esbuild.build({entryPoints:[path.resolve(__dirname,'browser-errors.js')],bundle:true,minify:true,target:'es2022',legalComments:'inline',write:false,sourcemap:'external',outfile:path.join(root,'browser-errors.min.js')});
 const privateMaps=path.resolve(__dirname,'../.tmp/maps');
 await fs.mkdir(privateMaps,{recursive:true});
 for(const file of monitoring.outputFiles){
   const directory=file.path.endsWith('.map')?privateMaps:root;
   await fs.writeFile(path.join(directory,path.basename(file.path)),file.contents);
 }
 for(const name of ['ui-standards','superadmin','experience','quick-view','backend','firebase-client','storefront','product-media','seller-workflows','storefront-editor','storefront-preview']){
  const source=await fs.readFile(path.join(root,name+'.js'),'utf8');
  const result=await esbuild.transform(source,{minify:true,target:'es2020',legalComments:'inline'});
  await fs.writeFile(path.join(root,name+'.min.js'),result.code);
  console.log(name+': '+Buffer.byteLength(source)+' -> '+Buffer.byteLength(result.code)+' bytes');
 }
}
main().catch(error=>{console.error(error);process.exitCode=1;});
