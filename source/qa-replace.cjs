const {chromium}=require('playwright'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'zg-replace-')), names=['slot-original.jpg','new-photo.jpg','alternative.jpg'];
for(const n of names)fs.copyFileSync(process.argv[2],path.join(tmp,n));
const binary=path.resolve(process.platform==='win32'?'build/win/追光看图.exe':'build/zhuiguang');
const proc=spawn(binary,['--serve','--folder',tmp],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(tmp,'prefs')}});
let br;
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
async function poll(f,id){for(let i=0;i<70;i++){const v=await f();if(v)return v;await sleep(70)}throw Error('Timeout: '+id)}
(async()=>{
 const base=(await once(proc.stdout,'data'))[0].toString().trim();
 br=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE||path.resolve('../zhuiguang-rebuild/test-browser-deb/extracted/usr/lib/chromium/chromium-headless-shell'),headless:true,args:process.platform==='win32'?[]:['--no-sandbox']});
 const p=await br.newPage({viewport:{width:1400,height:940}});
 p.on('dialog',x=>x.accept());
 await p.goto(base+'studio.html');
 const state=()=>p.evaluate(()=>fetch('api/studio').then(r=>r.json()));
 const cmd=(op,args)=>p.evaluate(async([o,a])=>{const q=await fetch('api/studio').then(r=>r.json());const r=await fetch('api/studio',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({op:o,expected:q.revision,request:crypto.randomUUID(),...a})});if(!r.ok)throw Error(await r.text());return r.json()},[op,args]);
 const initial=await cmd('add',{paths:[path.join(tmp,names[0]),path.join(tmp,names[2])]});
 const target=initial.items[0];
 const position=v=>[v.id,v.page,v.rect,v.W,v.H];
 await cmd('crop',{id:target.id,mode:'manual',dx:.2,dy:.1,value:1.75});
 await cmd('tone',{id:target.id,mode:'exp',value:1.2});
 // Use the workbench reload after seeding the same real backend state.
 await p.reload();await p.locator('#layoutTab').click();await p.locator('#replaceTile').click();
 await p.locator('#addDialog input[type=radio][value$="new-photo.jpg"]').check();
 await p.locator('#addSubmit').click();
 const after=await poll(async()=>{const q=await state();if(q.items[0].name===names[1])return q},'replace by button');
 assert.deepEqual(position(after.items[0]),position(target));assert.equal(after.items[0].adjust.exposure,0);assert.equal(after.items[0].mode,'fill');assert.equal(after.items[0].DX,0);
 assert.equal(after.items.length,2);assert.equal(after.items[1].name,names[2]);
 await p.locator('#items .row').nth(1).locator('button').first().dragTo(p.getByRole('button',{name:'new-photo.jpg 出片格',exact:true}));
 const drag=await poll(async()=>{const q=await state();if(q.items[0].name===names[2])return q},'replace with real drag-and-drop');
 assert.deepEqual(position(drag.items[0]),position(target));assert.equal(drag.items.length,2);
 await p.locator('#undo').click();await poll(async()=> (await state()).items[0].name===names[1],'undo restores previous source');
 await p.locator('#lockTile').click();await poll(async()=> (await state()).items[0].locked,'lock');
 assert.equal(await p.locator('#replaceTile').isDisabled(),true);
 for(const n of names)assert.deepEqual(fs.readFileSync(path.join(tmp,n)),fs.readFileSync(process.argv[2]));
 console.log(JSON.stringify({replaceByButton:true,replaceByDrag:true,cellSizePositionPageUnchanged:true,cropAndToneResetOnNewPhoto:true,undo:true,lockedCellProtected:true,originalsUnchanged:true}));
})().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{if(br)await br.close();proc.kill()});
