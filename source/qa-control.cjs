/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright'), assert=require('node:assert/strict');
const {spawn}=require('node:child_process'), {once}=require('node:events'), {mkdtempSync, mkdirSync, copyFileSync, readFileSync, existsSync}=require('node:fs');
const {join,resolve}=require('node:path'), {tmpdir}=require('node:os');
const root=mkdtempSync(join(tmpdir(),'zg-complete-')), photos=join(root,'photos'), fixture=process.argv[2]; mkdirSync(photos);
copyFileSync(fixture,join(photos,'sample.jpg'));
const bin=resolve(process.platform==='win32'?'build/win/追光看图.exe':'build/zhuiguang'), env={...process.env,ZHUIGUANG_REBUILD_CONFIG:join(root,'prefs')};
const cli=process.env.ZG_TEST_PHOTOCRAFT;const server=spawn(bin,['--serve','--folder',photos,...(cli&&process.platform!=='win32'?['--photocraft',cli]:[])],{env});
let browser;
function rpc(name,args={}){
 return new Promise((ok,no)=>{
  const p=spawn(bin,['--studio-mcp'],{env});let raw='';
  p.stdout.on('data',b=>raw+=b);p.on('error',no);p.on('exit',()=>{try{
   const r=JSON.parse(raw).result; if(r.isError) return no(Error(r.content[0].text)); ok(r.content[0].type==='image'?r.content[0]:JSON.parse(r.content[0].text));
  }catch(e){no(e)}});
  p.stdin.end(JSON.stringify({jsonrpc:'2.0',id:2,method:'tools/call',params:{name,arguments:args}})+'\n');
 });
}
const sleeper=ms=>new Promise(r=>setTimeout(r,ms));
async function retry(fn,test){for(let i=0;i<25;i++){const a=await fn();if(test(a))return a;await sleeper(120)}throw Error('retry timeout')}
async function ui(target,op,value,id,request=crypto.randomUUID()){
 const spec={target,op,request,value,id};const r=await retry(()=>rpc('zhuiguang_window',spec),a=>a.type==='image'||a.ok!==undefined);
 if(r.type==='image')return r;
 if(!r.ok)throw Error(JSON.stringify(r));return r.result;
}
(async()=>{
 const u=(await once(server.stdout,'data'))[0].toString().trim();
 browser=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE||resolve('../zhuiguang-rebuild/test-browser-deb/extracted/usr/lib/chromium/chromium-headless-shell'),headless:true,args:process.platform==='win32'?[]:['--no-sandbox']});
 const ctx=await browser.newContext();const main=await ctx.newPage();const errors=[];ctx.on('page',p=>p.on('pageerror',e=>errors.push(String(e))));
 main.on('dialog',d=>d.accept());await main.goto(u);await main.locator('#assistantFull').waitFor();
 await assert.rejects(()=>rpc('zhuiguang_studio_state'),/先在/);
 await main.locator('#assistantFull').click();
 await expectText(main.locator('#assistantFull'),'助手控制：开');
 assert.equal((await ui('viewer','state')).count,1);
 await ui('viewer','open','sample.jpg');
 await retry(()=>ui('viewer','state'),a=>a.image?.ready);
 assert.equal((await ui('viewer','view',{mode:'zoom',percent:135})).image.zoom,1.35);
 assert.equal((await ui('viewer','view',{mode:'pan',x:12,y:8})).image.x,12);
 assert.deepEqual((await ui('viewer','mark','toggle')).marked,['sample.jpg']);
 const preview=await ui('viewer','preview');assert.ok(preview.data.length>100);
 await ui('viewer','view','close');
 assert.equal((await ui('viewer','select','sample.jpg')).active,'sample.jpg');
 await ui('viewer','batch','rename');
 await ui('viewer','set','portrait','batch-pattern');
 await ui('viewer','click',undefined,'batch-preview');
 await retry(()=>ui('viewer','state'),a=>a.batch?.previewReady).catch(async e=>{const state=await ui('viewer','state');throw Error('rename preview: '+JSON.stringify({status:state.batch?.status,dialog:state.dialog, directory:state.directory}),{cause:e})});
 const rename={target:'viewer',op:'click',id:'batch-run',request:'rename-user'};
 let b=await rpc('zhuiguang_window',rename);assert.equal(b.status,'waiting_for_app_window');
 await main.locator('#denyAssistant').click();
 b=await retry(()=>rpc('zhuiguang_window',rename),a=>a.ok!==undefined);assert.equal(b.ok,false);
 assert.ok(existsSync(join(photos,'sample.jpg')));
 rename.request='rename-approved';
 b=await rpc('zhuiguang_window',rename);assert.equal(b.status,'waiting_for_app_window');
 await main.locator('#approveAssistant').click();
 b=await retry(()=>rpc('zhuiguang_window',rename),a=>a.ok!==undefined);assert.equal(b.ok,true);
 assert.ok(existsSync(join(photos,'portrait.jpg')));
 await ui('viewer','click',undefined,'batch-close');
 await ui('viewer','select','portrait.jpg');
 const studio=await ctx.newPage();await studio.goto(u+'studio.html');
 let state=await rpc('zhuiguang_studio_state');
 const doc=(op,extras={})=>({op,request:crypto.randomUUID(),expected:state.revision,...extras});
 const add=doc('add',{paths:[join(photos,'portrait.jpg')]});
 b=await rpc('zhuiguang_studio_adjust',add);assert.equal(b.status,'local_confirmation_required');
 await main.locator('#approveAssistant').click();
 state=await retry(()=>rpc('zhuiguang_studio_adjust',add),a=>a.items?.length===1);
 const id=state.items[0].id;
 state=await rpc('zhuiguang_studio_adjust',doc('step',{id,mode:'y',delta:5}));assert.equal(state.items[0].adjust.yellow,5);
 state=await rpc('zhuiguang_studio_adjust',doc('crop',{id,mode:'manual',dx:.08,dy:-.07,value:1.25}));
 assert.equal(state.items[0].DX,.08);
 state=await rpc('zhuiguang_studio_adjust',doc('copies',{id,copies:2}));assert.equal(state.items.length,3);
 if(cli){
  state=await rpc('zhuiguang_studio_adjust',doc('pro-color',{id,enabled:true}));
  assert.equal(state.items[0].adjust.photoCraft,true);
  await ui('studio','state');await ui('studio','select-photo',id);
  assert.ok((await ui('studio','preview','adjusted')).data.length>100);
 }
 const render=doc('export' ,{dir:root,name:'automation-qa',format:'png'});
 b=await rpc('zhuiguang_studio_adjust',render);assert.equal(b.status,'local_confirmation_required');
 await main.locator('#approveAssistant').click();
 const out=await retry(()=>rpc('zhuiguang_studio_adjust',render),a=>a.files?.length>0);
 assert.equal(readFileSync(out.files[0]).readUInt32BE(16),2480);
 assert.deepEqual(readFileSync(join(photos,'portrait.jpg')),readFileSync(fixture));
 assert.equal(await ui('studio','studio-tab','layout').then(x=>x.tab),'layout');
 assert.equal((await ui('viewer','collection',{mode:'create',name:'人像样片'})).selected,'人像样片');
 assert.equal((await ui('viewer','collection',{mode:'add-selection',name:'人像样片'})).albums[0].paths.length,1);
 await ui('viewer','click',undefined,'collections-close');
 const keys=await ui('viewer','shortcuts','get');assert.ok(keys.some(k=>k.id==='zoom-fit'));
 assert.equal((await ui('viewer','shortcuts',{mode:'set',id:'zoom-fit',key:'ctrl+alt+f'})).saved,false);
 assert.equal((await ui('viewer','shortcuts',{mode:'save'})).saved,true);
 assert.ok((await ui('viewer','shortcuts','get')).some(k=>k.id==='zoom-fit'&&k.keys.includes('ctrl+alt+f')));
 await ui('viewer','shortcuts','close');
 assert.equal((await ui('viewer','appearance',{mode:'theme',value:'dark'})).theme,'dark');
 await ui('viewer','click',undefined,'appearance-save');
 await main.locator('#assistantFull').click();
 await expectText(main.locator('#assistantFull'),'助手控制：关');
 await assert.rejects(()=>rpc('zhuiguang_studio_state'),/先在/);
 assert.deepEqual(errors,[]);
 console.log('PASS real STDIO MCP -> live viewer and studio; portrait/preview/marks, denied+approved rename, accurate live settings, approved add/export, original unchanged and revoke');
})().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{if(browser)await browser.close();server.kill()});
function expectText(e,s){return retry(()=>e.textContent(),a=>a===s)}
