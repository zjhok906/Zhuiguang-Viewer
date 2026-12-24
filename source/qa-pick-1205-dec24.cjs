// QA-only: authorized synthetic files, no production settings or publication.
'use strict';
const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const mode='large';
assert.equal(mode,'large');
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
  await wait(async()=> (await text('#pick-dest-status')).includes('已复制 '+n+' 张'),'completed '+n+' copies',180000);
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
 await runCase('large-collection',async r=>{
  const p=path.join(home,'scale-large-'+path.basename(qa));fs.mkdirSync(p);
  const format=i=>'P-'+String(i).padStart(4,'0')+'.png';
  const zlib=require('node:zlib');
  function crc32(b){let v=0xffffffff;for(const c of b){v^=c;for(let j=0;j<8;j++)v=(v>>>1)^((v&1)?0xedb88320:0)}return (v^0xffffffff)>>>0}
  function chunk(type,data){const t=Buffer.from(type),n=Buffer.alloc(4),c=Buffer.alloc(4);n.writeUInt32BE(data.length);c.writeUInt32BE(crc32(Buffer.concat([t,data])));return Buffer.concat([n,t,data,c])}
  function png(id){
   const w=36,h=24,head=Buffer.alloc(13);head.writeUInt32BE(w,0);head.writeUInt32BE(h,4);head[8]=8;head[9]=2;
   const px=Buffer.alloc((w*3+1)*h);
   for(let y=0;y<h;y++)for(let x=0;x<w;x++){
    const b=y*(w*3+1)+1+x*3,bit=(id>>(Math.floor(x/3)%12))&1;
    px[b]=bit?240:20;px[b+1]=(id*29+y*7)%256;px[b+2]=(id*71+x*3)%256
   }
   return Buffer.concat([Buffer.from([137,80,78,71,13,10,26,10]),chunk('IHDR',head),chunk('IDAT',zlib.deflateSync(px)),chunk('IEND',Buffer.alloc(0))])
  }
  const all={},expected={};const selected=i=>i%5!==0||i<=25;
  for(let i=1;i<=1500;i++){const n=format(i);fs.writeFileSync(path.join(p,n),png(i));all[n]=sha(path.join(p,n));if(selected(i))expected[n]=all[n]}
  const total=Object.keys(expected).length;assert.equal(total,1205);assert.equal(new Set(Object.values(all)).size,1500,'every pixel fixture must be distinct');
  const start=Date.now();await go(p);await wait(async()=> (await text('#status')).includes('1500 张图片'),'1500 photos visible',30000);r.folderMs=Date.now()-start;
  await openPick(format(1));let count=0;const selectStart=Date.now();
  for(let i=1;i<=1500;i++){
   assert.equal(await text('#name'),format(i));if(selected(i)){await page.keyboard.press('Space');await picked(++count)}
   if(i<1500){await click('#next');await wait(async()=>(await text('#name'))===format(i+1),'active file '+format(i))}
  }
  assert.equal(count,1205);r.selectionMs=Date.now()-selectStart;
  await click('#return');await picked(1205);const plans=[],runs=[];
  const onReq=req=>{if(!/\/api\/batch\/(plan|run)$/.test(req.url()))return;const b=req.postDataJSON();if(b.op==='copy')(req.url().endsWith('/run')?runs:plans).push(b.names.length)};
  page.on('request',onReq);const copyStart=Date.now();let copied;
  try{copied=await copy(path.join(qa,'scale-copies'),1205)}finally{page.off('request',onReq)}
  r.copyMs=Date.now()-copyStart;r.planSizes=plans;r.runSizes=runs;r.selected=total;r.copied=Object.keys(copied.files).length;
  assert.deepEqual(runs,[200,200,200,200,200,200,5]);assert.deepEqual(copied.files,expected);
  assert.equal(fs.readdirSync(p).length,1500);
  for(const [n,digest] of Object.entries(all))assert.equal(sha(path.join(p,n)),digest,'source '+n);
  r.uniqueSourceHashes=1500;r.excluded=295;r.hashVerified=1205;r.allSourceUnchanged=true;
 });
 assert.deepEqual(report.errors,[]);
})().catch(e=>{report.fatal=String(e);process.exitCode=1}).finally(async()=>{if(browser)await browser.close();proc.kill();console.log('PICK_LARGE_QA_RESULT='+JSON.stringify(report))});
