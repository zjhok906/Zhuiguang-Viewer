// QA-only: authorized synthetic files, no production settings or publication.
'use strict';
const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const mode=process.env.QA_PICK_MODE||'all';
assert(['replace','race','scale','all'].includes(mode));
const exe=process.env.QA_EXE, home=process.env.QA_DESKTOP, dest=process.env.QA_DEST, replacement=process.env.QA_REPLACEMENT;
assert(exe&&home&&dest&&replacement,'QA_EXE, QA_DESKTOP (isolated fixture directory), QA_DEST, QA_REPLACEMENT required');
assert(fs.statSync(home).isDirectory()&&fs.statSync(dest).isDirectory());
const qa=fs.mkdtempSync(path.join(dest,'pick-proof-'));
const report={mode,tests:{},errors:[]};
const sha=p=>crypto.createHash('sha256').update(fs.readFileSync(p)).digest('hex');
const same=(a,b)=>{try{const x=fs.statSync(a,{bigint:true}),y=fs.statSync(b,{bigint:true});return x.isDirectory()&&y.isDirectory()&&x.dev===y.dev&&x.ino===y.ino&&x.ino>0n}catch{return false}};
const nap=ms=>new Promise(r=>setTimeout(r,ms));
async function wait(fn,label,ms=12000){const end=Date.now()+ms;while(Date.now()<end){if(await fn())return;await nap(25)}throw Error('timeout: '+label)}
const proc=spawn(exe,['--serve','--folder',home],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(qa,'prefs')}});
let browser;
async function runCase(name,task){const r=report.tests[name]={};try{await task(r);r.ok=true}catch(e){r.ok=false;r.error=String(e);process.exitCode=1}}
(async()=>{
 const root=(await Promise.race([once(proc.stdout,'data'),once(proc,'exit').then(a=>{throw Error('EXE exited: '+a)}),nap(15000).then(()=>{throw Error('EXE startup timeout')})]))[0].toString().trim();
 assert.match(root,/^http:\/\/127\.0\.0\.1:/);
 browser=await chromium.launch({channel:'msedge',headless:true,args:['--disable-popup-blocking']});
 const page=await browser.newPage({viewport:{width:1460,height:950}});
 page.on('pageerror',e=>report.errors.push(String(e)));
 await page.goto(root);
 const text=s=>page.locator(s).textContent();
 const folder=()=>page.locator('#path').inputValue();
 const tile=n=>page.locator('.tile').filter({has:page.getByText(n,{exact:true})}).first();
 const click=s=>page.locator(s).first().click({timeout:5000});
 const names=()=>page.locator('.tile').evaluateAll(a=>a.map(x=>x.dataset.path.split(/[\\/]/).pop()).sort());
 const picked=(n)=>wait(async()=> (await text('#pick-status')).includes('已选 '+n+' 张'),'pick count '+n);
 async function go(p){await page.locator('#path').fill(p);await click('#go');await wait(async()=>same(await folder(),p),'directory identity')}
 async function photo(n){await tile(n).dblclick({timeout:5000});await wait(async()=>(await text('#name'))===n&&await page.locator('#big').isVisible(),'opened '+n)}
 async function stage(sub){const p=path.join(home,sub+'-'+path.basename(qa));fs.mkdirSync(p);for(const n of ['A.png','C.png'])fs.copyFileSync(path.join(home,n),path.join(p,n));return p}
 async function openPick(n){await photo(n);if(await page.locator('#pick-mode').getAttribute('aria-pressed')!=='true')await click('#pick-mode');}
 async function pick(n,count){await openPick(n);await page.keyboard.press('Space');await picked(count);await click('#return')}
 async function refresh(check){const res=page.waitForResponse(r=>r.url().includes('/api/list?')&&r.ok());await click('#refresh');await res;await wait(check,'fresh rendered list')}
 async function copy(out,n){
  fs.mkdirSync(out);
  await click('#pick-copy-browser');await page.locator('#pick-path').fill(out);await click('#pick-go');
  await wait(async()=>same(await page.locator('#pick-path').inputValue(),out)&&await page.locator('#pick-use').isEnabled(),'copy target ready');
  await click('#pick-use');
  await wait(async()=> (await text('#pick-dest-status')).includes('已复制 '+n+' 张'),'completed '+n+' copies',90000);
  const status=await text('#pick-dest-status');
  await click('#pick-cancel');
  const actual=fs.readdirSync(out).sort();
  assert.equal(actual.length,n,status);
  return {status,files:Object.fromEntries(actual.map(n=>[n,sha(path.join(out,n))]))};
 }
 if(mode==='replace'||mode==='all')await runCase('replace',async r=>{
  const p=await stage('replace');await go(p);
  const a=sha(path.join(p,'A.png')),c=sha(path.join(p,'C.png')),newA=sha(replacement);assert.notEqual(newA,a);assert.notEqual(newA,c);
  await pick('A.png',1);await pick('C.png',2);
  fs.renameSync(path.join(p,'A.png'),path.join(p,'A-retouched.png'));fs.copyFileSync(replacement,path.join(p,'A.png'));
  await refresh(async()=>await tile('A-retouched.png').count()===1&&(await text('#status')).includes('需重选'));
  await openPick('A.png');r.newAHasBadge=await page.locator('#view-pick-badge').isVisible();await click('#return');
  await click('#pick-review-browser');r.review=await names();assert.deepEqual(r.review,['C.png']);await click('#pick-review-browser');
  r.first=await copy(path.join(qa,'only-c'),1);assert.deepEqual(r.first.files,{'C.png':c});assert.equal(r.newAHasBadge,false);
  await pick('A.png',2);r.second=await copy(path.join(qa,'explicit-new-a'),2);
  assert.deepEqual(r.second.files,{'A.png':newA,'C.png':c});
  r.sources={renamed:sha(path.join(p,'A-retouched.png')),replacement:sha(path.join(p,'A.png')),c:sha(path.join(p,'C.png'))};
  assert.deepEqual(r.sources,{renamed:a,replacement:newA,c});
 });
 if(mode==='race'||mode==='all')await runCase('race',async r=>{
  const p=await stage('race');await go(p);await pick('C.png',1);await openPick('A.png');
  let release,observed=false;
  const gate=new Promise(r=>release=r);
  const pattern='**/api/pick/identity';
  const hold=async route=>{if(route.request().postDataJSON()?.name!=='A.png')return route.continue();observed=true;await gate;await route.continue()};
  await page.route(pattern,hold);
  try{
   await page.keyboard.press('Space');await wait(()=>observed,'real A identity was intercepted');
   const button=page.locator('#pick-copy-viewer');
   r.pendingStatus=await text('#pick-status');
   r.pendingCopyEnabled=await button.isVisible()&&await button.isEnabled();
   if(r.pendingCopyEnabled){
    await button.click();await nap(200);
    r.opened=await page.locator('#pick-destination').isVisible();
    if(r.opened){r.frozenSummary=await text('#pick-copy-summary');await click('#pick-cancel')}
   }
   // Direct handler call also has to refuse; button disabled alone is not the guard.
   await button.evaluate(b=>b.onclick());
   r.directOpened=await page.locator('#pick-destination').isVisible();
   if(r.directOpened)await click('#pick-cancel');
   await page.locator('#return').focus();
   await page.keyboard.press('Space'); // Cancel the same pending mark before delivering the earlier response.
   const req=page.waitForResponse(x=>x.url().endsWith('/api/pick/identity')&&x.request().postDataJSON()?.name==='A.png');
   release();
   const response=await req;assert(response.ok(),'held valid identity response');
   await wait(async()=>await button.isEnabled(),'copy re-enabled after cancelling held A');
   await nap(300);r.cancelledCount=await text('#pick-status');r.cancelledBadge=await page.locator('#view-pick-badge').isVisible();
   await click('#return');await click('#pick-review-browser');r.review=await names();await click('#pick-review-browser');
   assert.deepEqual(r.review,['C.png'],'late cancelled A must not reappear');assert.equal(r.cancelledBadge,false);
   assert.match(r.pendingStatus,/正在核对\s*1\s*张/);
   assert.equal(r.pendingCopyEnabled,false,'copy must stay disabled until every pending pick is resolved');
   assert(!r.opened&&!r.directOpened,'copy action cannot freeze an incomplete batch');
  }finally{release();await page.unroute(pattern,hold)}
 });
 if(mode==='scale'||mode==='all')await runCase('scale',async r=>{
  const p=path.join(home,'scale-'+path.basename(qa));fs.mkdirSync(p);
  const format=i=>'P-'+String(i).padStart(4,'0')+'.png';
  for(let i=1;i<=1000;i++)fs.copyFileSync(path.join(home,i%2?'A.png':'C.png'),path.join(p,format(i)));
  const expected=Object.fromEntries(Array.from({length:301},(_,i)=>[format(i+1),sha(path.join(p,format(i+1)))]));
  const start=Date.now();await go(p);await wait(async()=> (await text('#status')).includes('1000 张图片'),'1000 images available');r.folderMs=Date.now()-start;
  await openPick(format(1));
  for(let i=1;i<=301;i++){
   assert.equal(await text('#name'),format(i));await page.keyboard.press('Space');await picked(i);
   if(i<301){await click('#next');await wait(async()=>(await text('#name'))===format(i+1),'next active file')}
  }
  await click('#return');const plans=[],runs=[];
  const onReq=req=>{if(!/\/api\/batch\/(plan|run)$/.test(req.url()))return;const p=req.postDataJSON();if(p.op==='copy')(req.url().endsWith('/run')?runs:plans).push(p.names.length)};
  page.on('request',onReq);
  const copyStart=Date.now();try{r.copied=await copy(path.join(qa,'scale-copies'),301)}finally{page.off('request',onReq)}
  r.copyMs=Date.now()-copyStart;r.planSizes=plans;r.runSizes=runs;
  assert.deepEqual(runs,[200,101]);assert.deepEqual(r.copied.files,expected);
  assert.equal(fs.readdirSync(p).length,1000);
  for(const [n,digest] of Object.entries(expected))assert.equal(sha(path.join(p,n)),digest,'source '+n);
 });
 assert.deepEqual(report.errors,[]);
})().catch(e=>{report.fatal=String(e);process.exitCode=1}).finally(async()=>{if(browser)await browser.close();proc.kill();console.log('PICK_FIX_QA_RESULT='+JSON.stringify(report))});
