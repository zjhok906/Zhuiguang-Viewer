// QA only: public Nikon Z 8 fixtures pinned by SHA, disposable Windows runner.
'use strict';
const {chromium}=require('playwright');
const {spawn,execFileSync}=require('node:child_process');
const {once}=require('node:events');
const {performance}=require('node:perf_hooks');
const fs=require('node:fs'),path=require('node:path'),cr=require('node:crypto'),assert=require('node:assert/strict');
const exe=process.env.QA_EXE,root=process.env.QA_NEF_ROOT;
assert(process.platform==='win32'&&process.env.GITHUB_ACTIONS==='true'&&exe&&root);
const pins={
  6617:'c13a8675294456b9c979e6c1e556951654f35377b2870af2874bfb556f21ce40',
  6616:'82df041542b8d328738443bb5ff3373b396e406ecc8cbe7dc3b35252790c53e7',
  6618:'ea8b093cd11c946c5eeb501b775859e8e617ce1d79577abc41b233c339e4004c',
};
const ids=[6617,6616,6618];
const absent=path.join(root,'other'),photos=path.join(root,'NEF photos'),output=path.join(root,'copies');
for(const p of [absent,photos,output])fs.mkdirSync(p);
const report={scope:'Hosted Windows; 36 actual NEF files are byte-identical repetitions of three public Nikon Z 8 originals, not 36 unique photographs. Refresh diagnostics only; not RAW development, copy or physical print.',seeds:{},phases:{},pickMs:[],errors:[]};
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
const sha=async file=>{const h=cr.createHash('sha256');for await(const b of fs.createReadStream(file))h.update(b);return h.digest('hex')};
const dt=t=>Math.round(performance.now()-t);
const same=(a,b)=>{try{const x=fs.statSync(a,{bigint:true}),y=fs.statSync(b,{bigint:true});return x.isDirectory()&&y.isDirectory()&&x.dev===y.dev&&x.ino===y.ino&&x.ino>0n}catch{return false}};
const fileName=i=>'NEF-'+String(i).padStart(3,'0')+'.NEF';
const expected={};
let proc,browser;
function memory(){
 if(!proc?.pid)return;
 try{
  const m=Number(execFileSync('powershell.exe',['-NoProfile','-NonInteractive','-Command',
      '$p=Get-Process -Id '+proc.pid+' -ErrorAction Stop; $p.PeakWorkingSet64'],{encoding:'utf8',timeout:5000}).trim());
  if(Number.isFinite(m)&&m>0)report.appPeakWorkingSetBytes=Math.max(report.appPeakWorkingSetBytes||0,m);
 }catch{}
}
async function wait(check,label,ms=45000){
 const end=performance.now()+ms;
 while(performance.now()<end){if(await check())return;await sleep(35)}
 throw Error('timeout: '+label);
}
(async()=>{
 for(const id of ids){
  const f=path.join(root,id+'.NEF');assert.equal(await sha(f),pins[id],'seed integrity '+id);
  report.seeds[id]={sha256:pins[id],bytes:fs.statSync(f).size};
 }
 assert(Object.values(report.seeds).some(x=>x.bytes>=40*1024*1024),'no original at least 40MiB; not a large-file workload');
 let fileBytes=0;
 for(let i=1;i<=36;i++){
  const id=i<=24?6617:ids[1+(i%2)], n=fileName(i),dest=path.join(photos,n);
  fs.copyFileSync(path.join(root,id+'.NEF'),dest,fs.constants.COPYFILE_EXCL);
  fileBytes+=fs.statSync(dest).size;expected[n]=pins[id];
 }
 assert(fileBytes>=1024**3&&fileBytes<4*1024**3,'unexpected workload byte volume');
 report.fileCount=36;report.workloadBytes=fileBytes;
 proc=spawn(exe,['--serve','--folder',photos],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(root,'qa-prefs')}});
 const base=(await Promise.race([once(proc.stdout,'data'),once(proc,'exit').then(x=>{throw Error('app quit: '+x)}),sleep(30000).then(()=>{throw Error('startup timeout')})]))[0].toString().trim();
 assert.match(base,/^http:\/\/127\.0\.0\.1:/);
 browser=await chromium.launch({channel:'msedge',headless:true,args:['--disable-popup-blocking']});
 const page=await browser.newPage({viewport:{width:1460,height:950}});
 page.on('pageerror',e=>report.errors.push(String(e)));
 await page.addInitScript(()=>{let last=performance.now();window.rawUIBeat=0;setInterval(()=>{const t=performance.now();window.rawUIBeat=Math.max(window.rawUIBeat,t-last);last=t},100)});
 const text=x=>page.locator(x).textContent();
 const action=x=>page.locator(x).first().click({timeout:12000});
 const pth=()=>page.locator('#path').inputValue();
 const pic=n=>page.locator('.tile').filter({has:page.getByText(n,{exact:true})}).first();
 const browserCount=n=>wait(async()=>(await text('#status')).includes(n+' 张图片'),'render '+n,150000);
 let t=performance.now();await page.goto(base,{waitUntil:'domcontentloaded'});
 await wait(async()=>same(await pth(),photos),'actual opening path');await browserCount(36);
 report.phases.initialListMs=dt(t);memory();

 async function refreshTrace(label,pickCount){
  const reqs=new Map(), started=performance.now();
  const match=req=>{
   const u=new URL(req.url());
   if(u.pathname.endsWith('/api/pick/identity'))return 'identity';
   if(u.pathname.endsWith('/api/list')&&(u.searchParams.get('p')||'').toLowerCase()===photos.toLowerCase())return 'list';
   if(u.pathname.endsWith('/api/image')&&(u.searchParams.get('p')||'').toLowerCase().startsWith(photos.toLowerCase()+'\\'))return 'preview';
   return null;
  };
  const onReq=req=>{const type=match(req);if(type)reqs.set(req,{type,startMs:dt(started)})};
  const onRes=res=>{const item=reqs.get(res.request());if(item){
   item.headerMs=dt(started);item.status=res.status();
   const timing=/^pick_sha;dur=([\d.]+)$/.exec(res.headers()['server-timing']||'');if(timing)item.serverSHAReadMs=Number(timing[1]);
  }};
  const finish=req=>{const item=reqs.get(req);if(item)item.endMs=dt(started)};
  page.on('request',onReq);page.on('response',onRes);page.on('requestfinished',finish);
  try{
   await page.evaluate(()=>{
    const s=document.querySelector('#status');const x=window.refreshProbe={events:[],firstImageMs:null,t0:null};
    const elapsed=()=>Math.round(performance.now()-x.t0);
    const trigger=e=>{if(e.target.closest('#refresh'))x.t0=performance.now()};
    const image=e=>{if(x.t0!==null&&x.firstImageMs===null&&e.target instanceof HTMLImageElement&&e.target.closest('#browser'))x.firstImageMs=elapsed()};
    document.addEventListener('click',trigger,true);document.addEventListener('load',image,true);
    const o=new MutationObserver(()=>{if(x.t0!==null)x.events.push({text:s.textContent,ms:elapsed()})});
    o.observe(s,{subtree:true,childList:true,characterData:true});
    x.stop=()=>{o.disconnect();document.removeEventListener('click',trigger,true);document.removeEventListener('load',image,true)};
   });
   await action('#refresh');
   // Wait for a fresh DOM mutation, not the same old #path or old list count.
   await page.waitForFunction(()=>window.refreshProbe.events.some(x=>x.text.includes('36 张图片')),{},{timeout:150000});
   if(pickCount)assert.match(await text('#pick-copy-browser'),/（36）/);
   const observedReadyMs=dt(started);
   await sleep(750); // preview observation only; not included in the UI-ready metric
   const dom=await page.evaluate(()=>{const p=window.refreshProbe;p.stop();return {ready:p.events.find(x=>x.text.includes('36 张图片')),firstBrowserImageLoadMs:p.firstImageMs,events:p.events}});
   const all=[...reqs.values()],ids=all.filter(x=>x.type==='identity');
   assert.equal(ids.length,pickCount,'real identity count');
   assert(ids.every(x=>x.status===200&&Number.isFinite(x.serverSHAReadMs)&&Number.isFinite(x.endMs)),'identity timing header and body missing');
   report.phases[label]={observedReadyMs,dom,requests:all,identitySHAReadSumMs:ids.reduce((a,x)=>a+x.serverSHAReadMs,0),identityHTTPBodySumMs:ids.reduce((a,x)=>a+x.endMs-x.startMs,0),identityHTTPSpanMs:ids.length?ids.at(-1).endMs-ids[0].startMs:0};
  }finally{page.off('request',onReq);page.off('response',onRes);page.off('requestfinished',finish)}
 }
 await refreshTrace('sameFolderNoSelection',0);
 t=performance.now();await pic(fileName(1)).dblclick({timeout:12000});
 async function ready(i){
  await wait(async()=>(await text('#name'))===fileName(i)&&await page.locator('#big').isVisible(),'actual NEF preview '+i);
 }
 await ready(1);report.phases.firstPreviewMs=dt(t);await action('#pick-mode');
 const navigation=[];
 for(let i=1;i<=36;i++){
  if(i>1){t=performance.now();await action('#next');await ready(i);navigation.push(dt(t))}
  t=performance.now();await page.keyboard.press('Space');
  await wait(async()=>(await text('#pick-status')).includes('已选 '+i+' 张'),'selected '+i);
  report.pickMs.push(dt(t));
 }
 report.navigationMs=navigation;
 await action('#return');memory();
 await refreshTrace('sameFolderWith36Selected',36);
 report.maxPageTimerGapMs=await page.evaluate(()=>Math.round(window.rawUIBeat));
 assert.deepEqual(report.errors,[]);report.ok=true;
})().catch(e=>{report.error=String(e);process.exitCode=1}).finally(async()=>{
 try{if(browser)await browser.close()}finally{if(proc)proc.kill();console.log('RAW_PICK_REFRESH_DIAG='+JSON.stringify(report))}
});
