/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright');const assert=require('node:assert/strict');const {spawn}=require('node:child_process');const {mkdtempSync,copyFileSync,writeFileSync,readFileSync,existsSync}=require('node:fs');const path=require('node:path');const {tmpdir}=require('node:os');
const fixture=process.argv[2],testRoot=mkdtempSync(path.join(tmpdir(),'zg-studio-'));
const folder=path.join(testRoot,'photos');require('fs').mkdirSync(folder);
const im1=path.join(folder,'01.jpg'), im2=path.join(folder,'02.jpg');copyFileSync(fixture,im1);copyFileSync(fixture,im2);
const env={...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(testRoot,'prefs')};let server,br;
async function start(){server=spawn(path.resolve(process.platform==='win32'?'build/win/追光看图.exe':'build/zhuiguang'),['--serve','--folder',folder],{env});return await new Promise((resolve,reject)=>{server.once('error',reject);server.stdout.once('data',b=>resolve(b.toString().trim()));setTimeout(()=>reject(Error('server URL timeout')),5000).unref();});}
async function waitFor(fn){for(let i=0;i<80;i++){if(await fn())return;await new Promise(r=>setTimeout(r,80))}throw Error('condition timeout')}
async function rpc(){const p=spawn(path.resolve(process.platform==='win32'?'build/win/追光看图.exe':'build/zhuiguang'),['--studio-mcp'],{env});const r=await new Promise((resolve,reject)=>{let all='';p.stdout.on('data',b=>all+=b);p.on('error',reject);p.on('exit',()=>resolve(all.trim().split('\n').map(JSON.parse)));p.stdin.end([ {jsonrpc:'2.0',id:1,method:'initialize',params:{protocolVersion:'2025-11-25'}}, {jsonrpc:'2.0',id:2,method:'tools/call',params:{name:'zhuiguang_studio_state'}} ].map(x=>JSON.stringify(x)).join('\n')+'\n')});return r}
(async()=>{
 const u=await start();
 br=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE||path.resolve('../zhuiguang-rebuild/test-browser-deb/extracted/usr/lib/chromium/chromium-headless-shell'),headless:true,args:process.platform==='win32'?[]:['--no-sandbox']});
 const ctx=await br.newContext({viewport:{width:1300,height:850}});const app=await ctx.newPage();
 const errors=[];ctx.on('page',p=>{p.on('pageerror',e=>errors.push(e.toString()));p.on('response',r=>{if(r.status()===500)errors.push('HTTP 500 '+r.url());});});
 await app.goto(u);
 await app.locator('#collections-open + #studio-open').waitFor();
 const first=await Promise.all([ctx.waitForEvent('page'),app.locator('#studio-open').click()]);const wb=first[0];
 wb.on('dialog',x=>x.accept());
 await wb.locator('#status').getByText('工作台已就绪。').waitFor();
 const state=()=>wb.evaluate(()=>fetch('api/studio').then(r=>r.json()));
 assert.equal((await state()).auto,false);
 await wb.locator('#auto').click();await waitFor(async()=> (await state()).auto===true);
 await wb.locator('#add').click();await wb.locator('#paths').fill(im1+'\n'+im2);await wb.locator('#addForm button[type=submit]').click();
 await waitFor(async()=> (await state()).items.length===2);
 assert.equal(await wb.locator('#layoutTab').getAttribute('aria-pressed'),'true');
 await wb.locator('#editTab').click();await wb.locator('#editPhoto').waitFor();
 const before=(await state()).items[0].adjust.yellow||0;
 await wb.evaluate(()=>document.dispatchEvent(new KeyboardEvent('keydown',{code:'Numpad9',key:'9',location:3,bubbles:true})));await waitFor(async()=> (await state()).items[0].adjust.yellow===before+1);
 await wb.evaluate(()=>document.dispatchEvent(new KeyboardEvent('keydown',{code:'Numpad5',key:'5',location:3,bubbles:true})));assert.equal(await wb.locator('#compare').getAttribute('aria-pressed'),'true');
 await wb.evaluate(()=>document.dispatchEvent(new KeyboardEvent('keydown',{code:'Numpad2',key:'2',location:3,bubbles:true})));await waitFor(async()=> (await wb.locator('#editMeta').textContent()).includes('02.jpg'));
 const counts=(await state()).items.map(a=>a.adjust.density||0);
 await wb.evaluate(()=>{const f=(code,key,location)=>document.dispatchEvent(new KeyboardEvent('keydown',{code,key,location,bubbles:true}));f('NumpadAdd','+',3);f('Numpad8','8',3);f('NumpadAdd','+',3);f('Digit7','7',0);f('Numpad7','Home',3)});
 await waitFor(async()=> (await state()).items.every((a,i)=>a.adjust.density===counts[i]+1));
 assert.equal((await state()).items[0].adjust.yellow,before+1);
 await wb.locator('#assist').click();await waitFor(async()=> (await state()).assistant===true);
 let a=await rpc();assert.equal(a[1].result.isError,false);const safe=JSON.parse(a[1].result.content[0].text);assert.equal(safe.items.length,2);assert.equal(safe.items[0].path,'');
 await wb.locator('#assist').click();await waitFor(async()=> (await state()).assistant===false);
 a=await rpc();assert.equal(a[1].result.isError,true);
 await wb.locator('#layoutTab').click();await wb.locator('#pageInfo').waitFor();
 await wb.locator('#items .row button').nth(2).click();await wb.locator('#resetCrop').click();await waitFor(async()=> (await state()).items[1].mode==='fit');
 // The test input has actual face boxes. Complete display for both photos makes geometry proof reproducible.
 await wb.locator('#items .row button').first().click();await wb.locator('#resetCrop').click();await waitFor(async()=> (await state()).items[0].mode==='fit');
 await wb.locator('#export').click();await wb.locator('#exportDir').fill(testRoot);await wb.locator('#exportName').fill('实测');await wb.locator('#format').selectOption('png');
 await wb.locator('#exportForm button[type=submit]').click();await waitFor(async()=> (await wb.locator('#receipt').textContent()).includes('已保存'));
 const file=path.join(testRoot,'实测-001.png');assert.ok(existsSync(file));const data=readFileSync(file);assert.equal(data.readUInt32BE(16),2480);assert.equal(data.readUInt32BE(20),3508);
 assert.deepEqual(readFileSync(fixture),readFileSync(im1)); 
 await wb.locator('[data-close=exportDialog]').click();
 await wb.locator('#archives').click();await wb.locator('#archiveName').fill('用例作业');await wb.locator('#saveJob').click();
 await wb.locator('#recentJobs option').filter({hasText:'用例作业'}).waitFor({state:'attached'});
 await wb.locator('#archiveName').fill('用例模板');await wb.locator('#saveTemplate').click();
 await wb.locator('#recentTemplates option').filter({hasText:'用例模板'}).waitFor({state:'attached'});
 await wb.locator('#recentTemplates').selectOption('用例模板');await wb.locator('#loadTemplate').click();
 await wb.locator('#archiveDialog').waitFor({state:'hidden'});
 await wb.locator('#archives').click();await wb.locator('#recentJobs').selectOption('用例作业');await wb.locator('#loadJob').click();
 await wb.locator('#archiveDialog').waitFor({state:'hidden'});assert.equal((await state()).name,'用例作业');
 await wb.screenshot({path:'build/workbench-ui.png'});
 server.kill();const u2=await start();await wb.goto(u2+'studio.html');await waitFor(async()=> (await state()).items.length===2);assert.equal((await state()).auto,true);assert.equal((await state()).assistant,false);assert.deepEqual((await state()).items.map(a=>a.adjust.density),counts.map(x=>x+1));
 await wb.locator('#auto').click();await waitFor(async()=> !(await state()).auto);
 server.kill();const u3=await start();await wb.goto(u3+'studio.html');await waitFor(async()=> (await state()).items.length===2);assert.equal((await state()).auto,false);assert.deepEqual((await state()).items.map(a=>a.adjust.density),counts.map(x=>x+1));
 const c=path.join(folder,'03-off.jpg');copyFileSync(fixture,c);
 await wb.locator('#add').click();await wb.locator('#paths').fill(c);await wb.locator('#addForm button[type=submit]').click();
 await waitFor(async()=> (await state()).items.length===3);
 assert.deepEqual((await state()).items[2].adjust.gain,[1,1,1]);
 assert.equal(errors.length,0,errors.join('\n'));
 console.log(JSON.stringify({passed:['existing collection adjacency','separate window','photo addition','numpad tone and compare','MCP scope/disable','crop reset','A4 export pixel size','unchanged original','named job and template round trip','restart remembers on and off'],file,font:'browser'}));
})().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{if(br)await br.close();if(server)server.kill()});
