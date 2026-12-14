/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright'), assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {createHash}=require('node:crypto');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const [exe,samples,browserPath,mode='stable']=process.argv.slice(2);
if(!exe||!samples||!browserPath||!['stable','snapshot'].includes(mode))throw Error('usage: node qa-raw-batch.cjs APP SAMPLE_FOLDER BROWSER stable|snapshot');
const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'zg-raw-ui-')), home=path.join(tmp,'photos');
fs.mkdirSync(home);
const fixtures=[
 ['6617','无损.NEF','c13a8675294456b9c979e6c1e556951654f35377b2870af2874bfb556f21ce40'],
 ['6616','高效.NEF','82df041542b8d328738443bb5ff3373b396e406ecc8cbe7dc3b35252790c53e7'],
 ['6618','高效星.NEF','ea8b093cd11c946c5eeb501b775859e8e617ce1d79577abc41b233c339e4004c']
];
const sha=f=>createHash('sha256').update(fs.readFileSync(f)).digest('hex');
for(const [id,n,sum] of fixtures){
 fs.copyFileSync(path.join(samples,id+'.NEF'),path.join(home,n));
 assert.equal(sha(path.join(home,n)),sum);
}
fs.writeFileSync(path.join(home,'损坏.NEF'),'not a RAW');
const dest=path.join(home,'RAW输出');
fs.mkdirSync(dest);
fs.writeFileSync(path.join(dest,'无损.tif'),'existing');
const proc=spawn(path.resolve(exe),['--serve','--folder',home],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(tmp,'prefs')}});
let browser;
function inspectTiff(n){
 const f=fs.openSync(path.join(dest,n),'r');
 try{
  const read=(len,off)=>{const b=Buffer.alloc(len);assert.equal(fs.readSync(f,b,0,len,off),len);return b};
  const h=read(8,0), le=h.toString('ascii',0,2)==='II';
  assert.ok(le||h.toString('ascii',0,2)==='MM');
  const u16=(b,i)=>le?b.readUInt16LE(i):b.readUInt16BE(i),u32=(b,i)=>le?b.readUInt32LE(i):b.readUInt32BE(i);
  assert.equal(u16(h,2),42);
  const offset=u32(h,4), fields=read(u16(read(2,offset),0)*12,offset+2),t=new Map();
  for(let i=0;i<fields.length;i+=12){
   const tag=u16(fields,i);
   if(![256,257,258,259,273,34675].includes(tag))continue;
   const type=u16(fields,i+2),n=u32(fields,i+4),d=type===3?2:type===4?4:1;
   const value=n*d<=4?fields.subarray(i+8,i+8+n*d):read(n*d,u32(fields,i+8));
   t.set(tag,type===3?Array.from({length:n},(_,j)=>u16(value,j*2)):type===4?Array.from({length:n},(_,j)=>u32(value,j*4)):value);
  }
  assert.deepEqual(t.get(256),[8280]);assert.deepEqual(t.get(257),[5520]);
  assert.deepEqual(t.get(258),[16,16,16]);assert.deepEqual(t.get(259),[1]);
  assert.equal(t.get(34675)?.toString('ascii',36,40),'acsp');
  const pix=read(20000,t.get(273)[0]);
  let precision=0;
  for(let i=0;i<pix.length;i+=2)if(u16(pix,i)%257)precision++;
  assert.ok(precision>500,'not expanded 8-bit data');
  return {size:'8280x5520',bits:16,icc:t.get(34675).length,not8bit:precision};
 }finally{fs.closeSync(f)}
}
(async()=>{
 const root=await Promise.race([
   once(proc.stdout,'data').then(([buf])=>buf.toString().trim()),
   once(proc,'exit').then(([code])=>{throw Error('app quit early: '+code)})
 ]);
 browser=await chromium.launch({executablePath:path.resolve(browserPath),headless:true,args:process.platform==='win32'?[]:['--no-sandbox']});
 const p=await browser.newPage({viewport:{width:1280,height:840}});
 await p.goto(root);
 const preview=await p.evaluate(f=>fetch('api/image?p='+encodeURIComponent(f)+'&s=0').then(r=>r.headers.get('X-Image-Source')),path.join(home,'高效.NEF'));
 assert.equal(preview,'preview');
 const tile=n=>p.locator('.tile').filter({has:p.getByText(n,{exact:true})}).first();
 const getPlan=async (fmt, output)=>{
  await p.keyboard.press('Control+f');
  await p.locator('#batch-format').selectOption(fmt);
  await p.locator('#batch-output').fill(output);
  await p.locator('#batch-preview').click();
  await p.waitForFunction(()=>!document.querySelector('#batch-run').disabled);
 };
 const execute=async (count)=>{
  await p.locator('#batch-run').click();
  try {
   await p.waitForFunction(()=>/^成功 [0-9]+ 项/.test(document.querySelector('#batch-status').innerText),null,{timeout:120000});
   assert.match(await p.locator('#batch-status').innerText(),new RegExp('^成功 '+count+' 项'));
  } catch(e) {
   console.error('RAW UI status:',await p.locator('#batch-status').innerText());
   console.error('RAW UI rows:',await p.locator('#batch-rows tr').allTextContents());
   if(process.env.ZG_RAW_QA_SCREENSHOT)await p.locator('#batch-dialog').screenshot({path:process.env.ZG_RAW_QA_SCREENSHOT,animations:'disabled'}).catch(()=>{});
   throw e;
  }
 };
 await tile('无损.NEF').click();
 for(const n of ['高效.NEF','高效星.NEF','损坏.NEF'])await tile(n).click({modifiers:['Control']});
 await getPlan('tif','RAW输出');
 const plan=(await p.locator('#batch-rows tr').allTextContents()).join('\n');
 assert.match(plan,/高效星/);assert.match(plan,/无损-2/);
 const snapshot=mode==='snapshot';
 await execute(snapshot?3:1);
 const lines=(await p.locator('#batch-rows tr').allTextContents()).join('\n');
 assert.match(lines,/损坏.*未改用缩略图/);
 if(!snapshot){assert.match(lines,/高效\.NEF.*未改用缩略图/);assert.match(lines,/高效星.*未改用缩略图/);}
 const tiff=Object.fromEntries(['无损-2.tif',...(snapshot?['高效.tif','高效星.tif']:[])].map(n=>[n,inspectTiff(n)]));
 if(process.env.ZG_RAW_QA_SCREENSHOT)await p.locator('#batch-dialog').screenshot({path:process.env.ZG_RAW_QA_SCREENSHOT,animations:'disabled'});
 assert.deepEqual(fs.readdirSync(dest).sort(),['无损.tif',...Object.keys(tiff)].sort());
 assert.equal(fs.readFileSync(path.join(dest,'无损.tif'),'utf8'),'existing');
 await p.locator('#batch-close').click();
 const name=snapshot?'高效.NEF':'无损.NEF', stem=name.slice(0,-4);
 await tile(name).click();await getPlan('png','PNG输出');await execute(1);
 const png=fs.readFileSync(path.join(home,'PNG输出',stem+'.png'));
 assert.equal(png.readUInt32BE(16),8280);assert.equal(png.readUInt32BE(20),5520);
 assert.equal(png[24],16);assert.ok(png.includes(Buffer.from('iCCP')));
 await p.locator('#batch-close').click();
 await tile(name).click();await getPlan('jpg','JPG输出');await execute(1);
 const jpg=fs.readFileSync(path.join(home,'JPG输出',stem+'.jpg'));
 assert.ok(jpg.includes(Buffer.from('ICC_PROFILE\0')));
 const pixels=await p.evaluate(b64=>{
  const b=Uint8Array.from(atob(b64),c=>c.charCodeAt(0));
  return createImageBitmap(new Blob([b],{type:'image/jpeg'})).then(i=>{const s=[i.width,i.height];i.close();return s});
 },jpg.toString('base64'));
 assert.deepEqual(pixels,[8280,5520]);
 for(const [,n,sum] of fixtures)assert.equal(sha(path.join(home,n)),sum);
 assert.equal(fs.readFileSync(path.join(home,'损坏.NEF'),'utf8'),'not a RAW');
 console.log(JSON.stringify({pass:'Ctrl+F' ,fastPreview:preview,tiff,mode,sourceHashesUnchanged:true}));
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{
 if(browser)await browser.close();
 if(proc.exitCode===null){proc.kill();await once(proc,'exit').catch(()=>{});}
 fs.rmSync(tmp,{recursive:true,force:true});
});
