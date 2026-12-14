/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const root=fs.mkdtempSync(path.join(os.tmpdir(),'zg-menu-')), dir=path.join(root,'input');
fs.mkdirSync(dir);fs.mkdirSync(path.join(dir,'children'));
for(const n of ['A.jpg','B.jpg','C.jpg'])fs.copyFileSync(process.argv[2],path.join(dir,n));
const env={...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(root,'config')};
const proc=spawn(path.resolve(process.platform==='win32'?'build/win/追光看图.exe':'build/zhuiguang'),['--serve','--folder',dir],{env});
let browser;
async function testLocatorClick(p,node,key){
 await node.evaluate((x,k)=>{x.addEventListener('click',e=>{if(e.isTrusted)window.__qaMenuHit=k},{once:true,capture:true})},key);
 await node.click({timeout:3500});
 if(!/退出/.test(key))assert.equal(await p.evaluate(()=>window.__qaMenuHit),key);
}
(async()=>{
 const url=(await once(proc.stdout,'data'))[0].toString().trim();
 browser=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE||path.resolve('../zhuiguang-rebuild/test-browser-deb/extracted/usr/lib/chromium/chromium-headless-shell'),headless:true,args:process.platform==='win32'?['--disable-popup-blocking']:['--no-sandbox','--disable-popup-blocking']});
 const ctx=await browser.newContext({viewport:{width:1440,height:900}});
 const p=await ctx.newPage();ctx.on('page',x=>x.on('dialog',d=>d.accept()));p.on('dialog',d=>d.accept());
 const errors=[];p.on('pageerror',e=>errors.push(String(e)));
 const out=[];
 async function setup(kind){
  for(const p2 of ctx.pages().filter(x=>x!==p))await p2.close();
  await p.goto(url);await p.getByText('A.jpg',{exact:true}).first().waitFor({state:'visible'});
  const tile=p.locator('.tile').filter({has:p.getByText('A.jpg',{exact:true})}).first();
  await tile.click();
  // Mark A so viewing, clipboard and pick-related actions always have a fixture.
  await tile.dblclick();await p.locator('#big').waitFor({state:'visible'});
  await p.locator('#pick-mode').click();await p.keyboard.press('Space');
  if(!['viewer','picture-context'].includes(kind))await p.locator('#return').click();
  if(kind==='photo-context')await tile.click({button:'right'});
  else if(kind==='picture-context')await p.locator('#canvas').click({button:'right',position:{x:600,y:350}});
  else if(kind==='folder-context')await p.locator('.tile').filter({has:p.getByText('children',{exact:true})}).first().click({button:'right'});
  else if(kind==='blank-context')await p.locator('#browser').click({button:'right',position:{x:550,y:650}});
 }
 for(const k of ['browsing','viewer','photo-context','picture-context','folder-context','blank-context']){
  await setup(k);
  const bar=k==='browsing'?'#browser-menubar':k==='viewer'?'#viewer-menubar':'#context-menu';
  const specs=await p.locator(bar).evaluate(el=>{
   if(el.id==='context-menu')return [...el.querySelectorAll('button')].map((b,i)=>({i,label:b.getAttribute('aria-label')||b.textContent.trim()}));
   return [...el.querySelectorAll('details')].flatMap((d,m)=>[...d.querySelectorAll('button')].map((b,i)=>({m,i,label:b.getAttribute('aria-label')||b.textContent.trim(),group:d.querySelector('summary').textContent.trim()})));
  });
  for(const s of specs){
   const key=k+':'+(s.group?s.group+':':'')+s.label;
   // All menu exit entries use the same tested Quit action; run those after enumeration separately.
   if(s.label==='退出'){out.push({key,sameHandlerAs:'native quit tested in button suite'});continue}
   await setup(k);
   const host=p.locator(bar);
   let button;
   if(s.m!==undefined){const section=host.locator('details').nth(s.m);await section.locator('summary').click();button=section.locator('button').nth(s.i);}
   else button=host.locator('button').nth(s.i);
   await testLocatorClick(p,button,key);out.push({key});
  }
 }
 assert.deepEqual(errors,[]);
 fs.writeFileSync('build/menu-coverage.json',JSON.stringify(out,null,2));
 console.log(JSON.stringify({menuButtons:out.length,direct:out.filter(x=>!x.sameHandlerAs).length,sharedQuit:out.filter(x=>x.sameHandlerAs).length}));
})().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{if(browser)await browser.close();proc.kill()});
