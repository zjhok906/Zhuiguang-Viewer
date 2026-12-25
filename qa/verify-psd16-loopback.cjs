'use strict';
// Candidate-specific smoke through actual Windows executable loopback; no GUI
// claim, no accounts, no secret output, no user file, no public artifact.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),crypto=require('node:crypto');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const manifest=require('./psd16-candidate-manifest.json');
const [exe,fixture,proof]=process.argv.slice(2);
const sha=p=>crypto.createHash('sha256').update(fs.readFileSync(p)).digest('hex');
assert.equal(process.platform,'win32');assert.equal(sha(exe),manifest.candidate_pe_sha256);
const work=fs.mkdtempSync(path.join(proof,'loopback-')),home=path.join(work,'samples');fs.mkdirSync(home);
const good=path.join(home,'透明原件.psd'),bad=path.join(home,'截断样本.psd');
const source=fs.readFileSync(fixture);fs.writeFileSync(good,source);fs.writeFileSync(bad,source.subarray(0,source.length-1));
const originals=[sha(good),sha(bad)];
const child=spawn(exe,['--serve','--folder',home],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(work,'prefs')},windowsHide:true,stdio:['ignore','pipe','pipe']});
const nap=ms=>new Promise(r=>setTimeout(r,ms));
let url;
(async()=>{
 const line=(await Promise.race([once(child.stdout,'data'),once(child,'exit').then(()=>{throw Error('candidate startup exited')}),nap(15000).then(()=>{throw Error('candidate startup timeout')})]))[0].toString().trim();
 assert.match(line,/^http:\/\/127\.0\.0\.1:\d+\/[a-f0-9]{48}\/$/);url=new URL(line);
 async function api(name,body){
  const response=await fetch(new URL('api/'+name,url),{method:'POST',headers:{'Content-Type':'application/json','Origin':url.origin},body:JSON.stringify(body),signal:AbortSignal.timeout(12000)});
  if(!response.ok)throw Error('local API '+name+' HTTP '+response.status);
  return response.status===204?null:await response.json();
 }
 for(const format of ['png','tif']){
  const req={op:'convert',dir:home,names:[path.basename(good),path.basename(bad)],format,quality:95,output:'qa-'+format};
  const plan=await api('batch/plan',req);assert.ok(plan.token);
  const r=await api('batch/run',{...req,token:plan.token});assert.equal(r.ok,1);assert.equal(r.items.length,2);
  const valid=r.items.find(x=>x.from===path.basename(good)),invalid=r.items.find(x=>x.from===path.basename(bad));
  assert.ok(valid&&!valid.error&&valid.to);assert.ok(invalid&&invalid.error);
  const output=path.join(home,req.output,valid.to);
  assert.equal(sha(output),manifest['fixture_'+format+'_sha256']);assert.equal(fs.readdirSync(path.dirname(output)).length,1);
  assert.deepEqual([sha(good),sha(bad)],originals);
  console.log('NATIVE_LOOPBACK_EXACT '+format+' '+sha(output)+' corrupt rejected, source unchanged.');
 }
 await api('quit',{});if(child.exitCode===null)await Promise.race([once(child,'exit'),nap(5000).then(()=>{throw Error('native graceful exit timeout')})]);
 console.log('NATIVE_LOOPBACK_EXIT_OK');
})().catch(e=>{console.error(String(e));process.exitCode=1}).finally(()=>{if(child.exitCode===null)child.kill()});
