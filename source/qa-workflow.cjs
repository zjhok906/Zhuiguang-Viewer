/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'zg-layout-workflow-')), home=path.join(dir,'photos'), dest=path.join(dir,'dest'), moved=path.join(dir,'moved');
for(const d of [home,dest,moved])fs.mkdirSync(d);
const native=process.platform==='win32', exe=path.resolve(native?'build/win/追光看图.exe':'build/zhuiguang');
const env={...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(dir,'prefs')};
const img=path.join(home,'山野示例.jpg');fs.copyFileSync(process.argv[2],img);
const proc=spawn(exe,['--serve','--folder',home],{env});
let browser,wb;
const shot=async (name)=>{if(process.env.ZG_WORKFLOW_SHOTS==='1'){fs.mkdirSync('build/workflow-shots',{recursive:true});await wb.screenshot({path:'build/workflow-shots/'+name+'.png',animations:'disabled'});}};
const loc=id=>wb.locator('#'+id);
const state=()=>wb.evaluate(()=>fetch('api/studio').then(r=>r.json()));
const wait=async fn=>{for(let i=0;i<125;i++){if(await fn())return;await new Promise(r=>setTimeout(r,60));}throw Error('状态未到达')};
const command=async (name,args={})=>{
 const p=spawn(exe,['--studio-mcp'],{env});
 const chunks=[];p.stdout.on('data',b=>chunks.push(b));p.stdin.end(JSON.stringify({jsonrpc:'2.0',id:1,method:'tools/call',params:{name,arguments:args}})+'\n');
 await once(p,'close');return JSON.parse(Buffer.concat(chunks).toString()).result?.content;
};
(async()=>{
 const root=(await once(proc.stdout,'data'))[0].toString().trim();
 browser=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE||path.resolve('../zhuiguang-rebuild/test-browser-deb/extracted/usr/lib/chromium/chromium-headless-shell'),headless:true,args:native?[]:['--no-sandbox']});
 const ctx=await browser.newContext({viewport:{width:1440,height:920}});
 wb=await ctx.newPage();
 wb.on('dialog',d=>d.accept());
 await wb.goto(root+'studio.html#layout');
 await loc('add').click();await loc('paths').fill(img);await loc('addSubmit').click();
 await wait(async()=> (await state()).items.length===1);
 await loc('layoutTab').click();
 if(process.env.ZG_WORKFLOW_SHOTS!=='1'){await loc('crop').selectOption('fit');await wait(async()=> (await state()).items[0].mode==='fit');}
 await loc('margin').fill('1');await loc('setPaper').click();await wait(async()=> (await state()).Margin===1);
 await loc('packageOpen').click();await shot('04-size-package');await loc('packageApply').click();
 await wait(async()=> (await state()).items.length===3);
 let st=await state();assert.equal(st.items[2].W,127);assert.equal(st.pageCount,2);assert.equal(st.items[0].id.length>0,true);
 const oldSheet=await loc('sheet').getAttribute('src');
 await loc('gridGuide').check();await wait(async()=> (await state()).Grid===true);
 await wait(async()=>{const u=await loc('sheet').getAttribute('src');return u&&u!==oldSheet});
 await loc('sheet').evaluate(el=>el.decode());await shot('05-layout-grid');
 await loc('proofOpen').click();
 await wait(async()=> (await loc('proofInfo').textContent()).includes('300 DPI'));
 const dim=await loc('proofPhoto').evaluate(el=>[el.naturalWidth,el.naturalHeight]);assert.deepEqual(dim,[1000,700]);
 await shot('06-output-proof');
 await wb.locator('[data-close=proofDialog]').click();
 await loc('assist').click();await wait(async()=> (await state()).assistant);
 const req={target:'studio',op:'preview',request:'exact-proof',value:{kind:'proof',x:0.3,y:0.3}};
 let mcp=[];
 for(let i=0;i<15;i++){mcp=await command('zhuiguang_window',req)||[];if(mcp.some(x=>x.type==='image'))break;await new Promise(r=>setTimeout(r,200))}
 assert.ok(mcp.some(x=>x.type==='image'&&x.mimeType==='image/jpeg'),JSON.stringify(mcp).slice(0,300));
 await loc('assist').click();await wait(async()=> !(await state()).assistant);
 await loc('archives').click();await loc('archiveName').fill('山野排版示例');await loc('saveJob').click();
 await loc('recentJobs').locator('option[value="山野排版示例"]').waitFor({state:'attached'});
 fs.renameSync(img,path.join(moved,path.basename(img)));
 await loc('relinkDir').fill(moved);await loc('relinkRun').click();
 await wait(async()=> (await loc('relinkNote').textContent()).includes('找回 3 格'));
 assert.equal((await state()).items.every(x=>x.path===path.join(moved,path.basename(img))),true);
 if(process.env.ZG_WORKFLOW_SHOTS==='1')await loc('relinkDir').fill('');
 await shot('07-relink-job');
 await wb.locator('[data-close=archiveDialog]').click();
 await loc('export').click();await loc('exportDir').fill(dest);await loc('exportName').fill('套装证明');await loc('format').selectOption('png');
 await wb.locator('#exportForm button[type=submit]').click();
 await wait(async()=> (await loc('status').textContent()).includes('导出完成'));
 assert.equal(fs.readdirSync(dest).length,2,await loc('receipt').textContent());
 for(const f of fs.readdirSync(dest)){
  const b=fs.readFileSync(path.join(dest,f));assert.equal(b.readUInt32BE(16),2480);assert.equal(b.readUInt32BE(20),3508);
 }
 assert.deepEqual(fs.readFileSync(path.join(moved,path.basename(img))),fs.readFileSync(process.argv[2]));
 console.log('PASS mixed-size output, grid, exact pixel proof, MCP image, moved-job recovery, two original-dimension PNG pages and original unchanged');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();proc.kill();await once(proc,'exit').catch(()=>{});fs.rmSync(dir,{recursive:true,force:true});});
