/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const A=require('node:assert/strict'),{chromium}=require('playwright'),{spawn}=require('child_process'),{once}=require('events'),fs=require('fs'),os=require('os'),path=require('path'),{createHash}=require('crypto');
(async()=>{
 const [source,shot]=process.argv.slice(2), before=createHash('sha256').update(fs.readFileSync(source)).digest('hex');
 const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'zg-id-matte-'));
 const p=spawn(process.env.ZG_BIN,['--serve','--folder',tmp],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(tmp,'prefs')}});
 let browser;
 try{
  const root=(await once(p.stdout,'data'))[0].toString().trim();
  browser=await chromium.launch({executablePath:process.env.ZG_CHROME,headless:true,args:process.platform==='win32'?[]:['--no-sandbox']});
  const page=await browser.newPage({viewport:{width:1280,height:900}});const external=[],errors=[];
  page.on('request',r=>{if(!r.url().startsWith(root))external.push(r.url())});
  page.on('pageerror',e=>errors.push(e.message));
  await page.goto(root+'idphoto.html');await page.waitForSelector('#idPreset option[value="custom"]',{state:'attached'});
  await page.locator('#idFile').setInputFiles(source);
  await page.waitForFunction(()=>document.getElementById('idStatus').textContent.startsWith('已按单人面部自动取景'));
  await page.locator('#idMatteTools summary').click();
  const starts=Date.now();await page.locator('#idMatte').click({timeout:7000});
  try{await page.waitForFunction(()=>/^已生成预览/.test(document.querySelector('#idMatteStatus').textContent),null,{timeout:38000})}
  catch(e){console.error('Matte error:',await page.locator('#idMatteStatus').innerText(),'page errors:',errors);throw e;}
  const elapsed=Date.now()-starts;
  await page.locator('#idDPI').fill('150');
  await page.locator('#idBackground').selectOption('#438edb');
  const save=async s=>{const d=page.waitForEvent('download');await page.locator(s).click();return d;};
  const blue=await save('#idSingle');A.match(blue.suggestedFilename(),/\.jpg$/);A.equal(fs.readFileSync(await blue.path()).readUInt16BE(),0xffd8);
  if(shot)await page.screenshot({path:shot,fullPage:true});
  await page.locator('#idBackground').selectOption('transparent');A.equal(await page.locator('#idSheet').isDisabled(),true);
  const alpha=await save('#idSingle');A.match(alpha.suggestedFilename(),/\.png$/);
  const img=fs.readFileSync(await alpha.path());A.equal(img.readUInt32BE(16),195);A.equal(img.readUInt32BE(20),283);A.equal(img[25],6);
  await page.locator('#idMatteCompare').click();
  A.equal(await page.locator('#idSheet').isEnabled(),true);
  A.match((await save('#idSingle')).suggestedFilename(),/\.jpg$/);
  await page.locator('#idMatteCompare').click();A.equal(await page.locator('#idSheet').isDisabled(),true);
  await page.locator('#idMatteRestore').click();A.match(await page.locator('#idMatteStatus').innerText(),/已恢复/);
  A.equal(await page.locator('#idSheet').isEnabled(),true);
  A.deepEqual(external,[]);A.deepEqual(errors,[]);
  A.equal(createHash('sha256').update(fs.readFileSync(source)).digest('hex'),before);
  console.log(JSON.stringify({pass:'local MODNet, blue JPEG, transparent PNG exact dimensions, original restore, no network/source change',elapsed}));
 }finally{await browser?.close();p.kill();if(p.exitCode===null&&!p.signalCode)await once(p,'exit');fs.rmSync(tmp,{recursive:true,force:true});}
})().catch(e=>{console.error(e);process.exitCode=1});
