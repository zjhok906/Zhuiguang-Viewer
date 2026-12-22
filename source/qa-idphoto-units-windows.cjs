/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),{spawn}=require('node:child_process'),{once}=require('node:events'),crypto=require('node:crypto');
(async()=>{
 if(process.platform!=='win32')throw Error('This acceptance requires a real Windows runner; not Linux simulation.');
 if(!process.env.ZG_BIN||!process.env.ZG_CHROME||!process.env.ZG_BIN_SHA256||!process.env.ZG_SOURCE_BLOB)throw Error('Set ZG_BIN, ZG_CHROME, ZG_BIN_SHA256 and ZG_SOURCE_BLOB for exact-binary acceptance.');
 const binary=path.resolve(process.env.ZG_BIN), actualHash=crypto.createHash('sha256').update(fs.readFileSync(binary)).digest('hex');
 assert.equal(actualHash,process.env.ZG_BIN_SHA256.toLowerCase(),'wrong executable');
 assert.match(process.env.ZG_SOURCE_BLOB,/^[a-f0-9]{40}$/i);
 console.log(JSON.stringify({platform:process.platform,sourceBlob:process.env.ZG_SOURCE_BLOB,binarySha256:actualHash,binary,edge:process.env.ZG_CHROME}));
 const fixture=path.resolve(process.argv[2]), shot=process.argv[3]&&path.resolve(process.argv[3]);
 const bytes=()=>crypto.createHash('sha256').update(fs.readFileSync(fixture)).digest('hex'), before=bytes();
 const dir=fs.mkdtempSync(path.join(os.tmpdir(),'zhuiguang-idphoto-qa-'));
 const proc=spawn(process.env.ZG_BIN||path.resolve('build/zhuiguang'),['--serve','--folder',dir],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(dir,'prefs')}});
 let browser;
 try{
  let stdout='';const url=await new Promise((resolve,reject)=>{proc.stdout.on('data',x=>{stdout+=x;const m=stdout.match(/http:\/\/127\.0\.0\.1:\d+\/[a-z0-9]+\//i);if(m)resolve(m[0]);});proc.on('error',reject);proc.on('exit',c=>reject(Error('应用退出: '+c+' '+stdout)));setTimeout(()=>reject(Error('应用未就绪: '+stdout)),7000).unref()});
  browser=await chromium.launch({executablePath:process.env.ZG_CHROME,headless:true,args:['--no-sandbox']});
  const page=await browser.newPage({viewport:{width:1280,height:850},acceptDownloads:true});
  const external=[];const err=[]; page.on('request',r=>{if(!r.url().startsWith(url))external.push(r.url())});page.on('pageerror',e=>err.push(e.message));
  await page.goto(url+'studio.html');
  await page.getByRole('link',{name:'证件照',exact:true}).click();
  await page.waitForURL(/idphoto\.html/);await page.waitForSelector('#idPreset option[value="custom"]',{state:'attached'});
  await page.locator('#idFile').setInputFiles(fixture);
  await page.waitForSelector('#idCanvas',{state:'visible'});
  await page.waitForFunction(()=>document.getElementById('idStatus').textContent.startsWith('已按单人面部自动取景'),null,{timeout:7000});
  assert.equal(await page.locator('#idProof canvas').count(),4);assert.equal(await page.locator('#idProof canvas').first().evaluate(c=>c.getContext('2d').getImageData(0,0,1,1).data[3]),255);
  if(shot)await page.screenshot({path:shot,fullPage:true});
  await page.locator('#idAdjust summary').click();
  const inputHash=bytes();assert.equal(inputHash,before);
  const box=await page.locator('#idCanvas').boundingBox();
  const prev=await page.locator('#idShiftX').inputValue();
  await page.mouse.move(box.x+box.width/2,box.y+box.height/2);await page.mouse.down();
  await page.mouse.move(box.x+box.width/2+24,box.y+box.height/2+5);await page.mouse.up();
  assert.notEqual(await page.locator('#idShiftX').inputValue(),prev);
  const msg=()=>page.locator('#idStatus').innerText();
  await page.locator('#idGuides').click(); assert.equal(await page.locator('#idGuides').getAttribute('aria-pressed'),'false');
  await page.locator('#idGuides').click();
  await page.locator('#idReset').click();assert.match(await msg(),/恢复/);
  await page.locator('#idMark').click();assert.match(await msg(),/先点头顶/);
  await page.locator('#idMark').click();assert.match(await msg(),/取消/);
  await page.locator('#idAuto').click();assert.match(await msg(),/自动取景/);
  // Actual entry-point regression: no source replacement or injected app internals.
  // Read-only public application state complements real click/fill/drag assertions.
  const stateUI=()=>page.evaluate(()=>window.zhuiguangIDPhotoUI('state'));
  const originalPreset=(await stateUI()).preset;
  const put=async(k,v)=>{const f=page.locator('#id'+k);await f.fill(String(v));await f.blur()};
  const specs=async()=>{const s=await stateUI();return s.template};
  const marker=async()=>({aria:await page.locator('#idMark').getAttribute('aria-pressed'),flag:await page.locator('#idCanvas').getAttribute('data-mark')});
  const firstMark=async()=>{
   await page.locator('#idMark').click();
   const b=await page.locator('#idCanvas').boundingBox();
   assert.ok(b&&b.width>100&&b.height>100,'fixture canvas too small');
   await page.mouse.click(b.x+b.width/2,b.y+b.height/2-20);
   assert.match(await msg(),/再点一下下巴/);
  };
  const equalSpec={Name:'',Unit:'mm',W:50.8,H:50.8,DPI:150,HeadMin:28.03,HeadMax:32.05,TopMin:2.05,TopMax:5.03,Center:48};
  await page.locator('#idPreset').selectOption('custom');
  if(!(await page.locator('#idHeadMin').isVisible()))await page.locator('#idTemplateDetails summary').click();
  for(const k of ['DPI','W','H','HeadMin','HeadMax','TopMin','TopMax','Center'])await put(k,equalSpec[k]);
  assert.deepEqual(await specs(),equalSpec);
  await page.locator('#idReset').click();
  const beforeZoom=(await stateUI()).crop;
  await page.locator('#idZoom').press('ArrowRight');
  assert.notDeepEqual((await stateUI()).crop,beforeZoom,'actual crop edit not applied');
  await firstMark();
  const beforeSwitch=await stateUI(), marked=await marker();
  console.log('UNIT_REGRESSION_STARTED');
  await page.locator('#idUnit').selectOption('px');
  assert.equal((await specs()).Unit,'px','UNIT_DEFECT: equivalent unit rejected');
  assert.equal((await specs()).W,300);assert.equal((await specs()).H,300);
  assert.deepEqual((await stateUI()).crop,beforeSwitch.crop,'UNIT_DEFECT: crop changed after equivalent switch');
  assert.deepEqual(await marker(),marked,'UNIT_DEFECT: pending manual marker cleared');
  await page.locator('#idUnit').selectOption('mm');
  assert.deepEqual(await specs(),equalSpec,'UNIT_DEFECT: fractional spec drifted');assert.deepEqual((await stateUI()).crop,beforeSwitch.crop,'UNIT_DEFECT: crop changed on return');
  assert.deepEqual(await marker(),marked);
  const b2=await page.locator('#idCanvas').boundingBox();
  await page.mouse.click(b2.x+b2.width/2,b2.y+b2.height/2+20);
  assert.equal((await marker()).aria,'false','second mark after switching did not complete');
  console.log('PASS unit round trip + adjusted crop + pending manual mark');
  // Rejected conversion: 10 mm at 150 DPI is below 120 px limit.
  await put('W',10);await page.locator('#idReset').click();await firstMark();
  const invalidBefore=await stateUI(), invalidMark=await marker();
  await page.locator('#idUnit').selectOption('px');
  assert.match(await msg(),/未切换单位/);assert.deepEqual(await specs(),invalidBefore.template);
  assert.deepEqual((await stateUI()).crop,invalidBefore.crop);assert.deepEqual(await marker(),invalidMark);
  await page.locator('#idMark').click();
  console.log('PASS rejected conversion preserves fields/crop/marker');
  // A single edited field changes its own anchor, while untouched fractional fields round-trip.
  await put('W',50.8);await page.locator('#idReset').click();await page.locator('#idUnit').selectOption('px');
  await put('W',301);await page.locator('#idReset').click();
  await page.locator('#idUnit').selectOption('mm');
  const widthEdited={...equalSpec,W:50.97};
  assert.deepEqual(await specs(),widthEdited);
  async function checkSingle(w,h,dpi){
   assert.equal(await page.locator('#idSingle').isEnabled(),true,'fixture resolution/export not ready');
   const pending=page.waitForEvent('download',{timeout:8000});await page.locator('#idSingle').click();const f=await pending;
   const jpeg=fs.readFileSync(await f.path());
   assert.equal(jpeg.readUInt16BE(0),0xffd8);assert.equal(jpeg.subarray(6,11).toString(),'JFIF\0');
   assert.equal(jpeg[13],1);assert.equal(jpeg.readUInt16BE(14),dpi);assert.equal(jpeg.readUInt16BE(16),dpi);
   const size=await page.evaluate(async arr=>{const image=await createImageBitmap(new Blob([new Uint8Array(arr)],{type:'image/jpeg'}));try{return [image.width,image.height]}finally{image.close()}},[...jpeg]);
   assert.deepEqual(size,[w,h]);
  }
  await checkSingle(301,300,150);
  await page.locator('#idUnit').selectOption('px');assert.equal((await specs()).W,301);assert.equal((await specs()).H,300);
  await checkSingle(301,300,150);
  await page.locator('#idUnit').selectOption('mm');assert.deepEqual(await specs(),widthEdited);
  await put('TemplateName','单位回归专用模板');
  await page.locator('#idSaveTemplate').click();await page.waitForFunction(()=>document.getElementById('idStatus').textContent.includes('模板已保存'));
  await page.reload();await page.waitForSelector('#idPreset option[value="tpl:单位回归专用模板"]',{state:'attached'});
  await page.locator('#idPreset').selectOption('tpl:单位回归专用模板');
  assert.deepEqual(await specs(),{...widthEdited,Name:'单位回归专用模板'});
  console.log('PASS width edit, mm/px actual JPEG pixels and DPI, template survives reload');
  // Restore original fixture before the unchanged full legacy export and MCP approval checks.
  await page.locator('#idPreset').selectOption(originalPreset);
  await page.locator('#idFile').setInputFiles(fixture);
  await page.waitForFunction(()=>document.getElementById('idStatus').textContent.startsWith('已按单人面部自动取景'),null,{timeout:7000});
  await page.locator('#idDPI').fill('150'); await page.locator('#idCount').fill('2');
  for(const [sel,needle] of [['#idSingle','单张'],['#idSheet','排版']]){
   const pending=page.waitForEvent('download');await page.locator(sel).click({timeout:8000});const f=await pending;
   assert.match(f.suggestedFilename(),new RegExp(needle));const b=fs.readFileSync(await f.path());assert.equal(b.readUInt16BE(0),0xffd8);
  }
  await page.locator('#idPreset').selectOption('custom');
  await page.locator('#idUnit').selectOption('mm');
  await page.locator('#idPaper').selectOption('a4');
  for(const [w,dpi,n,sheetW,sheetH] of [[40.4,150,5,1240,1754],[19.2,300,10,2480,3508]]){
   await page.locator('#idDPI').fill(String(dpi));await page.locator('#idW').fill(String(w));
   await page.locator('#idH').fill('48');await page.locator('#idCount').fill(String(n));
   await page.locator('#idReset').click();
   assert.equal(await page.locator('#idProof canvas').count(),n);
   const pending=page.waitForEvent('download',{timeout:8000});await page.locator('#idSheet').click({timeout:8000});
   const f=await pending;const b=fs.readFileSync(await f.path());
   assert.equal(b.subarray(6,11).toString(),'JFIF\0');assert.equal(b[13],1);
   assert.equal(b.readUInt16BE(14),dpi);assert.equal(b.readUInt16BE(16),dpi);
   const dimensions=await page.evaluate(async bytes=>{
    const image=await createImageBitmap(new Blob([new Uint8Array(bytes)],{type:'image/jpeg'}));
    try{return [image.width,image.height]}finally{image.close()}
   },[...b]);
   assert.deepEqual(dimensions,[sheetW,sheetH]);
  }
  await page.locator('#idCount').fill('100');
  assert.equal(await page.locator('#idSheet').isEnabled(),false);
  await page.locator('#idPaper').selectOption('4x6');await page.locator('#idCount').fill('2');
  await page.locator('#idPreset').selectOption('uk-digital');
  assert.equal(await page.locator('#idSingle').isVisible(),true);assert.equal(await page.locator('#idW').inputValue(),'600');assert.equal(await page.locator('#idH').inputValue(),'750');
  await page.locator('#idPreset').selectOption('de-digital');
  assert.equal(await page.locator('#idSingle').isVisible(),true);assert.equal(await page.locator('#idW').inputValue(),'35');assert.equal(await page.locator('#idH').inputValue(),'45');
  await page.locator('#idPreset').selectOption('custom');
  await page.locator('#idTemplateDetails summary').click();
  await page.locator('#idTemplateName').fill('影棚练习模板');
  await page.locator('#idHeadMin').fill('28');await page.locator('#idHeadMax').fill('34');
  await page.locator('#idTopMin').fill('2');await page.locator('#idTopMax').fill('7');
  await page.locator('#idSaveTemplate').click();await page.waitForFunction(()=>document.getElementById('idStatus').textContent.includes('模板已保存'));
  await page.reload();await page.waitForSelector('#idPreset option[value="tpl:影棚练习模板"]',{state:'attached'});
  await page.locator('#idPreset').selectOption('tpl:影棚练习模板');assert.equal(await page.locator('#idHeadMax').inputValue(),'34');
  await page.locator('#idFile').setInputFiles(fixture);
  await page.waitForFunction(()=>document.getElementById('idStatus').textContent.startsWith('已按单人面部自动取景'),null,{timeout:7000});
  await page.locator('#idTemplateDetails summary').click();
  if(shot)await page.screenshot({path:shot.replace(/\.png$/,'-template.png'),fullPage:true});
  await page.setViewportSize({width:390,height:844});
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),true);
  if(shot)await page.screenshot({path:shot.replace(/\.png$/,'-narrow.png'),fullPage:true});
  if(process.env.ZG_ID_GROUP){
   await page.locator('#idFile').setInputFiles(process.env.ZG_ID_GROUP);
   await page.waitForFunction(()=>document.getElementById('idStatus').textContent.includes('不止一张脸'),null,{timeout:7000});
   assert.equal(await page.locator('#idSingle').isEnabled(),true);
  }
  const bin=process.env.ZG_BIN||path.resolve('build/zhuiguang');
  const env={...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(dir,'prefs')};
  function rpc(op,value,id,request=crypto.randomUUID()){
   return new Promise((ok,no)=>{
    const sub=spawn(bin,['--studio-mcp'],{env});let out='';
    sub.stdout.on('data',x=>out+=x);sub.on('error',no);sub.on('exit',()=>{try{const r=JSON.parse(out).result;const c=r.content[0];if(r.isError)return no(Error(c.text));ok(c.type==='image'?c:JSON.parse(c.text));}catch(e){no(e)}});
    sub.stdin.end(JSON.stringify({jsonrpc:'2.0',id:1,method:'tools/call',params:{name:'zhuiguang_window',arguments:{target:'id-photo',op,value,id,request}}})+'\n');
   });
  }
  await assert.rejects(()=>rpc('state'),/先在/);
  const main=await browser.newPage();main.on('dialog',d=>d.accept());await main.goto(url);
  await main.locator('#assistantFull').click();
  await main.waitForFunction(()=>document.querySelector('#assistantFull').getAttribute('aria-pressed')==='true');
  await page.setViewportSize({width:1280,height:850});
  await page.locator('#idFile').setInputFiles(fixture);
  await page.waitForFunction(()=>document.getElementById('idStatus').textContent.startsWith('已按单人面部自动取景'));
  const a=await rpc('state');
  assert.equal(a.ok,true);assert.equal(a.result.app,'id-photo');assert.equal(a.result.source.faces,1);
  const controls=await rpc('controls');assert.ok(controls.result.some(c=>c.id==='idPreset'));
  const bad=await rpc('photo-crop',{x:-10,y:0,w:100,h:100});assert.equal(bad.ok,false);
  const c=a.result.crop, good=await rpc('photo-crop',{x:c.x,y:c.y,w:c.cw,h:c.ch});assert.equal(good.ok,true);
  const im=await rpc('preview');assert.equal(im.mimeType,'image/jpeg');assert.ok(im.data.length>1000);
  await rpc('set',150,'idDPI');
  const output=page.waitForEvent('download'), denied=rpc('click',undefined,'idSingle','cert-deny');
  await page.locator('#denyAssistant').click();assert.equal((await denied).ok,false);
  const accepted=rpc('click',undefined,'idSingle','cert-confirm');
  await page.locator('#approveAssistant').click();
  assert.match((await output).suggestedFilename(),/单张/);
  for(let i=0;i<3;i++){const a=await accepted;if(a.ok!==undefined){assert.equal(a.ok,true);break;}const next=await rpc('click',undefined,'idSingle','cert-confirm');if(next.ok!==undefined){assert.equal(next.ok,true);break;}if(i===2)throw Error('MCP export no result');}
  await main.locator('#assistantFull').click();
  await main.waitForFunction(()=>document.querySelector('#assistantFull').getAttribute('aria-pressed')==='false');
  await assert.rejects(()=>rpc('state'),/先在/);
  assert.deepEqual(external,[]);assert.deepEqual(err,[]);assert.equal(bytes(),before);
  console.log('PASS: workbench entry, local face auto framing, reset/guides/mark, real single and layout JPG downloads, UK/DE geometry presets, persisted custom framing template, actual local MCP control and export approval, no external requests, unchanged input');
 }finally{await browser?.close();proc.kill();if(proc.exitCode===null&&!proc.signalCode)await once(proc,'exit');fs.rmSync(dir,{recursive:true,force:true});}
})().catch(e=>{console.error(e);process.exitCode=1;});

