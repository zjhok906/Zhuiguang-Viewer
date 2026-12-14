/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright'),assert=require('node:assert/strict'), fs=require('node:fs'), path=require('node:path'),os=require('node:os'),http=require('node:http');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'zg-qa-model-')), photo=path.join(tmp,'PRIVATE-IMAGE.jpg');
fs.copyFileSync(process.argv[2],photo);
const config=path.join(tmp,'prefs'), env={...process.env,ZHUIGUANG_REBUILD_CONFIG:config};
const bin=path.resolve(process.platform==='win32'?'build/win/追光看图.exe':'build/zhuiguang'), app=spawn(bin,['--serve','--folder',tmp],{env});
let browser,fixture,step=0,networkCalls=0,receivedPause=false;
const seen=[];
function answer(res,c){res.setHeader('Content-Type','application/json');res.end(JSON.stringify({choices:[{message:{role:'assistant',...c}}]}))}
function tool(name,arg,id){return {tool_calls:[{id,type:'function',function:{name,arguments:JSON.stringify(arg)}}]}}
fixture=http.createServer(async (req,res)=>{
 try{
  assert.equal(req.url,'/v1/chat/completions');assert.equal(req.headers.authorization,'Bearer qa-isolated-secret');
  let d='';for await(const ch of req)d+=ch;
  const v=JSON.parse(d);assert.equal(v.model,'qa-tool-model');networkCalls++;
  assert.ok(!d.includes('qa-isolated-secret'));assert.ok(!d.includes('PRIVATE-IMAGE.jpg'));assert.ok(!d.includes(tmp));
  if(v.tools.length===1)return answer(res,tool('zhuiguang_connection_probe',{},'check'));
  assert.equal(v.tools.length,3);
  const prompt=v.messages.findLast(m=>m.role==='user').content;
  const start=v.messages.findLastIndex(m=>m.role==='user');
  const stepMessages=1+v.messages.length-start;
  if(prompt==='停止流程'){
   receivedPause=true;
   req.socket.once('close',()=>{if(!res.writableEnded)res.end()});
   return;
  }
  if(prompt==='不允许照片外发'){
   assert.ok(v.messages.some(x=>x.role==='user'&&x.content==='把工作台的黄色加一档，并开始看图'));
   if(stepMessages===2)return answer(res,tool('zhuiguang_window',{target:'studio',op:'preview',request:'no-preview'},'preview-denied'));
   assert.match(v.messages.at(-1).content,/工具|未完成/);
   assert.ok(!d.includes('base64,'));
   return answer(res,{content:'没有发送预览'});
  }
  if(stepMessages===2){step++;return answer(res,tool('zhuiguang_studio_state',{},'first'))}
  if(stepMessages===4){
   const state=JSON.parse(v.messages.at(-1).content);
   assert.ok(state.items.length===1&&state.items[0].id);
   step++;return answer(res,tool('zhuiguang_studio_adjust',{op:'step',mode:'y',delta:1,id:state.items[0].id,expected:state.revision,request:'warm-one'},'adjust'));
  }
  if(stepMessages===6){
   const state=JSON.parse(v.messages.at(-1).content);assert.equal(state.items[0].adjust.yellow,1);
   step++;return answer(res,tool('zhuiguang_window',{target:'viewer',op:'view',value:'slide',request:'slide'},'viewer'));
  }
  step++;
  assert.equal(JSON.parse(v.messages.at(-1).content).ok,true);
  answer(res,{content:'已调一档黄色，并开始播放幻灯片'});
 }catch(e){seen.push(String(e));res.statusCode=500;res.end('{}')}
});
const pause=ms=>new Promise(r=>setTimeout(r,ms));
async function wait(fn,label){for(let i=0;i<100;i++){if(await fn())return;await pause(100)}throw Error('missing '+label)}
(async()=>{
 fixture.listen(0,'127.0.0.1');await once(fixture,'listening');
 const u=(await once(app.stdout,'data'))[0].toString().trim();
 browser=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE||path.resolve('../zhuiguang-rebuild/test-browser-deb/extracted/usr/lib/chromium/chromium-headless-shell'),args:process.platform==='win32'?[]:['--no-sandbox'],headless:true});
 const c=await browser.newContext();const p=await c.newPage();p.on('dialog',x=>x.accept());p.on('pageerror',e=>seen.push(String(e)));
 await p.goto(u);await wait(async()=>(await p.locator('#title').textContent()).includes(path.basename(tmp)),'loaded folder');
 const sr=await p.evaluate(async x=>{
  const a=await fetch('api/studio').then(r=>r.json());
  const r=await fetch('api/studio',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({op:'add',expected:a.revision,request:'qa-seed',paths:[x]})});
  return [r.ok,await r.text()];
 },photo);assert.equal(sr[0],true,sr[1]);
 const open=async()=>{
  await p.locator('#browser-menubar details').filter({has:p.getByText('选项',{exact:true})}).locator('summary').click();
  await p.getByRole('button',{name:'模型设置…',exact:true}).click();
  await p.locator('#model-dialog').waitFor({state:'visible'});
 };
 await open();
 await p.locator('#model-preset').selectOption('deepseek');
 assert.equal(await p.locator('#model-endpoint').inputValue(),'https://api.deepseek.com/v1');
 await p.locator('#model-preset').selectOption('');await p.locator('#model-endpoint').fill('http://127.0.0.1:'+fixture.address().port+'/v1');
 await p.locator('#model-id').fill('qa-tool-model');await p.locator('#model-key').fill('qa-isolated-secret');await p.locator('#model-save').click();
 await wait(async()=>(await p.locator('#model-recipient').textContent()).includes('qa-tool-model'),'save settings');
 assert.equal(networkCalls,0);
 assert.ok(!fs.readFileSync(path.join(config,'model-v1.json'),'utf8').includes('qa-isolated-secret'));
 await p.locator('#model-dialog details summary').click();await p.locator('#model-copy').click();
 await wait(async()=> (await p.locator('#model-snippet').inputValue()).includes('--studio-mcp'),'Codex snippet');
 await p.locator('#model-check').click();
 await wait(async()=>(await p.locator('#model-feedback').textContent()).includes('会调用工具'),'test connection and tools');
 await p.locator('#model-settings-chat').click();
 await p.locator('#model-chat').waitFor({state:'visible'});
 await p.locator('#model-prompt').fill('把工作台的黄色加一档，并开始看图');
 await p.locator('#model-start').click();
 await wait(async()=>(await p.locator('#model-result').textContent()).includes('已调一档'),'third-party actually edits both windows');
 assert.equal(step,4);
 assert.equal(await p.evaluate(()=>fetch('api/studio').then(r=>r.json()).then(a=>a.items[0].adjust.yellow)),1);
 await p.locator('#model-prompt').fill('不允许照片外发');
 await p.locator('#model-start').click();
 await wait(async()=>(await p.locator('#model-result').textContent()).includes('没有发送预览'),'preview denied');
 await p.locator('#model-prompt').fill('停止流程');await p.locator('#model-start').click();
 await wait(async()=>receivedPause,'backend waiting');
 await p.locator('#model-stop').click();
 await wait(async()=>(await p.locator('#model-result').textContent()).includes('已停止'),'stop job');
 await p.locator('#model-chat-settings').click();
 await p.locator('#model-clear').click();
 await wait(async()=>(await p.locator('#model-feedback').textContent()).includes('清除'),'clear in-memory key');
 await p.locator('#model-settings-chat').click();
 await wait(async()=>await p.locator('#model-component').isVisible(),'the pinned Deep Chat component rendered');
 await wait(async()=>(await p.locator('#model-component').evaluate(x=>(x.getMessages?.()||[]).some(m=>m.text?.includes('已调一档')))),'conversation visible in component');
 assert.ok(await p.locator('#viewer').evaluate(x=>x.getBoundingClientRect().right)<(await p.locator('#model-chat').boundingBox()).x);
 await p.screenshot({path:'build/model-chat-ui.png'});
 await p.locator('#model-chat-new').click();
 await wait(async()=>await p.evaluate(()=>fetch('api/model/chat').then(r=>r.json()).then(o=>!o.turns?.length)),'new conversation');
 await p.locator('#model-chat-close').click();
 if(await p.locator('#viewer').isVisible()) await p.locator('#return').click();
 await open();await p.locator('#model-close').click();
 assert.deepEqual(seen,[]);
 console.log(JSON.stringify({modelNetworkCalls:networkCalls,connectionVerified:true,webToolActions:['read live studio','change photo color','control viewer slideshow','preview upload denied','stop','clear key','IDE config copied and unchanged'],keyNeverPersisted:true,opaquePhotosByDefault:true}));
})().catch(e=>{console.error(e);console.error(seen);process.exitCode=1}).finally(async()=>{if(browser)await browser.close();app.kill();fixture.closeAllConnections?.();fixture.close()});
