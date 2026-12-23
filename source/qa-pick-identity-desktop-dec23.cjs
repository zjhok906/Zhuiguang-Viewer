// QA-only synthetic fixtures; no changes to product source or production settings.
const {chromium}=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const exe=process.env.QA_EXE, home=process.env.QA_DESKTOP, dest=process.env.QA_DEST, old=process.env.QA_OLD_DESKTOP;
const sha=p=>crypto.createHash('sha256').update(fs.readFileSync(p)).digest('hex');
const report={fixture:{},navigation:{},select:{},copy:{},errors:[]};
const same=(a,b)=>{try{const x=fs.statSync(a,{bigint:true}),y=fs.statSync(b,{bigint:true});return x.isDirectory()&&y.isDirectory()&&x.dev===y.dev&&x.ino===y.ino&&x.ino>0n}catch{return false}};
const proc=spawn(exe,['--serve','--folder',home],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(dest,'prefs')}});
let browser;
const nap=ms=>new Promise(r=>setTimeout(r,ms));
async function wait(fn,label){for(let i=0;i<180;i++){if(await fn())return;await nap(50)}throw Error('timeout: '+label)}
(async()=>{
 for(const n of ['A.png','C.png'])report.fixture[n]=sha(path.join(home,n));
 assert.notEqual(report.fixture['A.png'],report.fixture['C.png']);
 const root=(await once(proc.stdout,'data'))[0].toString().trim();assert.match(root,/^http:\/\/127\.0\.0\.1:/);
 browser=await chromium.launch({channel:'msedge',headless:true,args:['--disable-popup-blocking']});
 const page=await browser.newPage({viewport:{width:1460,height:950}});
 page.on('pageerror',e=>report.errors.push(String(e)));
 await page.goto(root);
 const text=s=>page.locator(s).textContent();
 const folder=()=>page.locator('#path').inputValue();
 const tile=n=>page.locator('.tile').filter({has:page.getByText(n,{exact:true})}).first();
 const click=s=>page.locator(s).first().click({timeout:5000});
 const visibleNames=()=>page.locator('.tile').evaluateAll(a=>a.map(x=>x.dataset.path.split(/[\\/]/).pop()).sort());
 async function go(p){await page.locator('#path').fill(p);await click('#go');await wait(async()=>same(await folder(),p),'directory identity')}
 async function photo(n){await tile(n).dblclick({timeout:5000});await wait(async()=>(await text('#name'))===n&&await page.locator('#big').isVisible(),'opened '+n)}
 async function refresh(){const response=page.waitForResponse(r=>r.url().includes('/api/list?')&&r.ok());await click('#refresh');await response;await nap(350);}
 await wait(async()=>same(await folder(),home),'starting folder identity');
 // Open the actual quick-access Desktop; compare current Win32 KnownFolder location, not a guessed folder title.
 const desktop=page.locator('#tree [data-section=quick] button.branch').filter({hasText:/^桌面$/}).first();
 report.navigation.present=await desktop.count();
 if(report.navigation.present){await desktop.click();await nap(600);report.navigation.selected=await folder();report.navigation.matchesKnownFolder=same(report.navigation.selected,home)}
 else report.navigation.matchesKnownFolder=false;
 report.navigation.oldDistinct=!same(home,old);assert(report.navigation.oldDistinct);
 // Continue on the known test fixture even if quick access points elsewhere; prove identity separately.
 await go(home);
 await photo('A.png');await click('#pick-mode');await page.keyboard.press('Space');
 await wait(async()=> (await text('#pick-status')).includes('已选 1 张'),'select A');
 await click('#return'); await photo('C.png');await page.keyboard.press('Space');
 await wait(async()=> (await text('#pick-status')).includes('已选 2 张'),'select C');
 await click('#return');
 await photo('A.png');report.select.revisitedBadge=await page.locator('#view-pick-badge').isVisible();
 await click('#return');await click('#pick-review-browser');report.select.initialReviewed=await visibleNames();
 assert.deepEqual(report.select.initialReviewed,['A.png','C.png']);assert(report.select.revisitedBadge);
 await click('#pick-review-browser');
 // Real filesystem edit between reviews, like another photo manager storing a retouched photo.
 fs.renameSync(path.join(home,'A.png'),path.join(home,'A-retouched.png'));
 assert.equal(sha(path.join(home,'A-retouched.png')),report.fixture['A.png']);
 await refresh();await wait(async()=>await tile('A-retouched.png').count()===1&&!await tile('A.png').count(),'renamed file visible');
 await click('#pick-review-browser');report.select.afterRename=await visibleNames();
 report.select.copyButtonAfterRename=await text('#pick-copy-browser');
 await click('#pick-review-browser');
 fs.copyFileSync(process.env.QA_REPLACEMENT,path.join(home,'A.png'));
 report.fixture.replacement=sha(path.join(home,'A.png'));assert.notEqual(report.fixture.replacement,report.fixture['A.png']);assert.notEqual(report.fixture.replacement,report.fixture['C.png']);
 await refresh();await wait(async()=>await tile('A.png').count()===1,'replacement visible');
 await photo('A.png');report.select.newAHasBadge=await page.locator('#view-pick-badge').isVisible();await click('#return');
 await click('#pick-review-browser');report.select.afterReplacement=await visibleNames();
 await click('#pick-copy-browser');const out=path.join(dest,'copies');fs.mkdirSync(out);
 await page.locator('#pick-path').fill(out);await click('#pick-go');await wait(async()=>same(await page.locator('#pick-path').inputValue(),out)&&await page.locator('#pick-use').isEnabled(),'copy target confirmed');
 await click('#pick-use');await wait(async()=> (await text('#pick-dest-status')).includes('已复制'),'completed copy');
 report.copy.status=await text('#pick-dest-status');report.copy.files=Object.fromEntries(fs.readdirSync(out).map(n=>[n,sha(path.join(out,n))]));
 report.copy.stableC=report.copy.files['C.png']===report.fixture['C.png'];
 report.copy.replacementCopied=Object.values(report.copy.files).includes(report.fixture.replacement);
 report.copy.sourcesUnchanged={renamedA:sha(path.join(home,'A-retouched.png'))===report.fixture['A.png'],newA:sha(path.join(home,'A.png'))===report.fixture.replacement,C:sha(path.join(home,'C.png'))===report.fixture['C.png']};
 report.verdict={desktopCorrect:report.navigation.matchesKnownFolder,wrongPhotoReproduced:report.select.newAHasBadge&&report.select.afterReplacement.includes('A.png')&&report.copy.replacementCopied,stableControlPassed:report.copy.stableC&&Object.values(report.copy.sourcesUnchanged).every(Boolean)};
 assert(report.verdict.stableControlPassed);assert.deepEqual(report.errors,[]);
 console.log('PICK_QA_RESULT='+JSON.stringify(report));
})().catch(e=>{report.fatal=String(e);console.log('PICK_QA_RESULT='+JSON.stringify(report));process.exitCode=1}).finally(async()=>{if(browser)await browser.close();proc.kill()});
