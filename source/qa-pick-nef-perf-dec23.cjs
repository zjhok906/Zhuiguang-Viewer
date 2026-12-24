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
const report={scope:'Hosted Windows; 36 actual NEF files are byte-identical repetitions of three public Nikon Z 8 originals, not 36 unique photographs. Preview and copy only; not RAW development speed or physical print.',seeds:{},phases:{},pickMs:[],errors:[]};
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
 async function navigateTo(dir,count,label,button){
  const req=page.waitForResponse(r=>{const u=new URL(r.url());return /\/api\/list$/.test(u.pathname)&&(u.searchParams.get('p')||'').toLowerCase()===dir.toLowerCase()&&r.ok()},{timeout:120000});
  if(button==='#go')await page.locator('#path').fill(dir);
  const start=performance.now(),sent=req.then(()=>dt(start));await action(button);
  const listResponseMs=await sent;
  await wait(async()=>same(await pth(),dir),'applied directory');await browserCount(count);
  if(count)await wait(async()=>(await text('#pick-copy-browser')).includes('（36）'),'same selected count after '+label,150000);
  report.phases[label]={listResponseMs,uiReadyMs:dt(start)};memory();
 }
 await navigateTo(photos,36,'sameFolderRefresh','#refresh');
 await navigateTo(absent,0,'openOtherFolder','#go');
 await navigateTo(photos,36,'returnToRAWFolder','#go');
 t=performance.now();await action('#pick-copy-browser');await page.locator('#pick-path').fill(output);await action('#pick-go');
 await wait(async()=>same(await page.locator('#pick-path').inputValue(),output)&&await page.locator('#pick-use').isEnabled(),'approved copy destination');
 report.phases.copyPlanMs=dt(t);
 t=performance.now();await action('#pick-use');
 await wait(async()=>(await text('#pick-dest-status')).includes('已复制 36 张'),'36 copied',240000);
 report.phases.copyRunMs=dt(t);report.copyStatus=await text('#pick-dest-status');memory();
 report.maxPageTimerGapMs=await page.evaluate(()=>Math.round(window.rawUIBeat));
 t=performance.now();
 const actual=fs.readdirSync(output).sort();assert.deepEqual(actual,Object.keys(expected).sort());
 assert.equal(fs.readdirSync(photos).length,36);
 for(const n of actual){assert.equal(await sha(path.join(output,n)),expected[n],'copy '+n);assert.equal(await sha(path.join(photos,n)),expected[n],'source '+n)}
 report.phases.independentHashesMs=dt(t);report.verifiedSourceAndCopies=actual.length;
 report.appMemory=report.appPeakWorkingSetBytes?'Windows process peak working set, app EXE only; excludes Edge/helpers':'unavailable; not estimated';
 assert.deepEqual(report.errors,[]);report.ok=true;
})().catch(e=>{report.error=String(e);process.exitCode=1}).finally(async()=>{
 try{if(browser)await browser.close()}finally{if(proc)proc.kill();console.log('RAW_PICK_PERF_RESULT='+JSON.stringify(report))}
});
