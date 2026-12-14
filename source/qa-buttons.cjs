/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {chromium}=require('playwright'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {spawn}=require('node:child_process'),{once}=require('node:events');
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'zhuiguang-button-coverage-')), home=path.join(dir,'photos'), dest=path.join(dir,'dest'), child=path.join(home,'子文件夹');
for(const d of [home,dest,child])fs.mkdirSync(d);
const fixture=process.argv[2];
for(const n of ['A.jpg','B.jpg','C.jpg'])fs.copyFileSync(fixture,path.join(home,n));
fs.copyFileSync(fixture,path.join(child,'D.jpg'));
 if(process.env.ZG_TEST_DECODER_FIXTURE)fs.copyFileSync(process.env.ZG_TEST_DECODER_FIXTURE,path.join(child,'E.tif'));
const env={...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(dir,'prefs')};
const cli=process.env.ZG_TEST_PHOTOCRAFT, launcher=process.env.ZG_TEST_WINE;
const winpath=s=>'Z:'+s.replaceAll('/','\\');
const native=process.platform==='win32';
const exe=launcher||native?path.resolve('build/win/追光看图.exe'):path.resolve('build/zhuiguang');
if(launcher)env.ZHUIGUANG_REBUILD_CONFIG=winpath(env.ZHUIGUANG_REBUILD_CONFIG);
const disk=p=>launcher?winpath(p):p;
function sameDiskFolder(a,b){
 if(a===b)return true;
 if(!native||!a||!b)return false;
 try{
  const x=fs.statSync(a,{bigint:true}),y=fs.statSync(b,{bigint:true});
  return x.isDirectory()&&y.isDirectory()&&x.ino>0n&&x.dev===y.dev&&x.ino===y.ino;
 }catch{return false}
}

const cmd=['--serve','--folder',disk(home),...(cli&&!launcher&&!native?['--photocraft',cli]:[])];
const proc=spawn(launcher||exe,launcher?[exe,...cmd]:cmd,{env});
let browser,main,studio;
const log=[],bugs=[];
const pause=ms=>new Promise(r=>setTimeout(r,ms));
async function wait(fn,label){
 for(let n=0;n<100;n++){if(await fn())return;await pause(40)}
 throw Error('not reached '+label);
}
function control(p,s){return p.locator(s).first()}
async function click(p,s){await control(p,s).click({timeout:4000});log.push((p===studio?'studio':'viewer')+':'+s)}
async function fill(p,s,v){await control(p,s).fill(String(v),{timeout:4000})}
async function choose(p,s,v){await control(p,s).selectOption(String(v),{timeout:4000})}
async function text(p,s,x){await wait(async()=> (await control(p,s).textContent()).includes(x),s+' includes '+x)}
async function open(p,s){await control(p,s).waitFor({state:'visible',timeout:5000})}
async function closed(p,s){await control(p,s).waitFor({state:'hidden',timeout:5000})}
function byButton(p,name,scope='body'){return p.locator(scope).getByRole('button',{name,exact:true}).first()}
async function menu(p,container,group,name){
 const m=p.locator(container+' details').filter({has:p.getByText(group,{exact:true})}).first();
 await m.locator('summary').click({timeout:4000});await m.getByRole('button',{name,exact:true}).click({timeout:4000});log.push('menu:'+container+':'+group+':'+name);
}
async function activePhoto(p,name){
 const t=p.locator('.tile').filter({has:p.getByText(name,{exact:true})}).first();
 await t.click({timeout:4000});await t.dblclick({timeout:4000});await text(p,'#name',name);await open(p,'#big');log.push('viewer:dynamic-photo');
}
async function changing(p,action,label){
 const rev=await p.evaluate(()=>fetch('api/studio').then(r=>r.json()).then(v=>v.revision));
 await action();await wait(async()=>await p.evaluate(()=>fetch('api/studio').then(r=>r.json()).then(v=>v.revision))>rev,label);
 return p.evaluate(()=>fetch('api/studio').then(r=>r.json()));
}
(async()=>{
 const root=(await once(proc.stdout,'data'))[0].toString().trim();assert.match(root,/^http:\/\/127\.0\.0\.1:/);
 browser=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE||path.resolve('../zhuiguang-rebuild/test-browser-deb/extracted/usr/lib/chromium/chromium-headless-shell'),args:native?['--disable-popup-blocking']:['--no-sandbox','--disable-popup-blocking'],headless:true});
 const context=await browser.newContext({viewport:{width:1460,height:950}});
 context.on('page',p=>{p.on('dialog',d=>d.accept());p.on('pageerror',e=>bugs.push(String(e)));});
 await context.addInitScript(()=>{
  window.__qaButtonClicks=[];
  document.addEventListener('click',e=>{
   const t=e.target.closest?.('button');if(t&&e.isTrusted){const form=t.form?.id||'',d=t.closest('dialog')?.id||'';window.__qaButtonClicks.push(t.id||('button:'+d+':'+form+':'+(t.dataset.step||t.dataset.viewMode||t.dataset.close||t.textContent).trim()))}
  },{capture:true});
 });
 main=await context.newPage();
 await main.goto(root);await text(main,'#title','photos');
 const mainStatic=await main.evaluate(()=>[...document.querySelectorAll('button[id]')].map(x=>x.id));
 for(const id of ['pc','home','list','grid','refresh','order'])await click(main,'#'+id);
 await fill(main,'#path',disk(child));await click(main,'#go');await text(main,'#title','子文件夹');
 await click(main,'#up');await text(main,'#title','photos');
 await click(main,'#back');await text(main,'#title','子文件夹');await click(main,'#forward');await text(main,'#title','photos');
 await fill(main,'#search','B');assert.equal(await main.locator('.tile').count(),1);await fill(main,'#search','');
 await click(main,'#order');
 for(const value of ['size','mod','ext','name'])await choose(main,'#sort',value);
 await fill(main,'#size',160);
 for(const value of ['described','large-icons','small-icons','list','details','thumbs']){
  await click(main,'#mode-menu summary');await click(main,'[data-view-mode="'+value+'"]');
 }
 await menu(main,'#browser-menubar','文件','新建文件夹…');
 await fill(main,'#folder-name','新建验收');await click(main,'#folder-create');await closed(main,'#folder-dialog');assert.ok(fs.existsSync(path.join(home,'新建验收')));
 await menu(main,'#browser-menubar','文件','新建文件夹…');await click(main,'#folder-cancel');
 await menu(main,'#browser-menubar','文件','属性…');await open(main,'#text-dialog');await click(main,'#text-dialog button');
 await activePhoto(main,'A.jpg');
 await click(main,'#zoom-in');await click(main,'#zoom-out');await click(main,'#actual');await text(main,'#zoom','100%');
 await click(main,'#fit');await click(main,'#rot');
 await click(main,'#next');await text(main,'#name','B.jpg');await click(main,'#prev');await text(main,'#name','A.jpg');
 await click(main,'#return');await fill(main,'#path',disk(child));await click(main,'#go');await text(main,'#title','子文件夹');
 await activePhoto(main,'E.tif');await click(main,'#decode');await open(main,'#big');await text(main,'#decode','返回快速预览');await click(main,'#decode');await open(main,'#big');
 await click(main,'#return');await click(main,'#up');await text(main,'#title','photos');await activePhoto(main,'A.jpg');
 await click(main,'#fullscreen');await pause(120);if(await main.evaluate(()=>!!document.fullscreenElement))await click(main,'#fullscreen');
 for(const name of ['适合宽度','适合高度','锁定'])await menu(main,'#viewer-menubar','缩放',name);
 await menu(main,'#viewer-menubar','缩放','缩放为…');await fill(main,'#zoom-value',147);await click(main,'#zoom-form button[type=submit]');await text(main,'#zoom','147%');
 await menu(main,'#viewer-menubar','缩放','缩放为…');await click(main,'#zoom-cancel');
 await click(main,'#pick-mode');await main.keyboard.press('Space');await text(main,'#pick-status','已选 1 张');
 await click(main,'#pick-review-viewer');await click(main,'#pick-review-viewer');
 await click(main,'#pick-copy-viewer');
 await click(main,'#pick-near');await wait(async()=>sameDiskFolder(await main.locator('#pick-path').inputValue(),disk(dir)),'near');
 await click(main,'#pick-drives');await click(main,'#pick-cancel');
 await click(main,'#return');
 await click(main,'#pick-review-browser');await click(main,'#pick-review-browser');
 await click(main,'#pick-copy-browser');await fill(main,'#pick-path',disk(dest));await click(main,'#pick-go');
 await open(main,'#pick-new');await click(main,'#pick-new summary');await fill(main,'#pick-new-name','选片去处');
 await click(main,'#pick-create');await wait(async()=>sameDiskFolder(await main.locator('#pick-path').inputValue(),disk(path.join(dest,'选片去处'))),'new folder');
 await click(main,'#pick-parent');await wait(async()=>sameDiskFolder(await main.locator('#pick-path').inputValue(),disk(dest)),'copy parent');
 await click(main,'#pick-directories button');await click(main,'#pick-use');await text(main,'#pick-dest-status','已复制 1 张');
 assert.deepEqual(fs.readFileSync(path.join(dest,'选片去处','A.jpg')),fs.readFileSync(fixture));
 await click(main,'#pick-cancel');
 await main.locator('.tile').filter({has:main.getByText('B.jpg',{exact:true})}).first().click();
 // Every existing batch operation gets both preview and real execution on fixtures.
 for(const [group,name,field,val] of [
 ['工具','格式转换…','batch-format','png'],['工具','调整大小…','batch-percent','70'],['工具','旋转/翻转…','batch-transform','flipH'],
 ['编辑','复制到…','batch-destination',disk(dest)],['编辑','移动到…','batch-destination',disk(child)],
 ]){
  if(name==='移动到…')await main.locator('.tile').filter({has:main.getByText('C.jpg',{exact:true})}).first().click();
  await menu(main,'#browser-menubar',group,name);
  if(field==='batch-format'||field==='batch-transform'){const e=control(main,'#'+field);const opts=await e.locator('option').evaluateAll(a=>a.map(o=>o.value));await choose(main,'#'+field,opts.includes(val)?val:opts.at(-1));}
  else await fill(main,'#'+field,val);
  if(field==='batch-percent'){
   await click(main,'#batch-use-pixels');await fill(main,'#batch-width',200);await click(main,'#batch-use-percent');
  }
  await click(main,'#batch-preview');await wait(async()=>await control(main,'#batch-run').isEnabled(),name+' plan');
  await click(main,'#batch-run');await text(main,'#batch-status','成功 1 项');await click(main,'#batch-close');
 }
 assert.ok(fs.existsSync(path.join(child,'C.jpg'))&&!fs.existsSync(path.join(home,'C.jpg')));
 await main.locator('.tile').filter({has:main.getByText('B.jpg',{exact:true})}).first().click();
 await menu(main,'#browser-menubar','编辑','批量重命名…');await fill(main,'#batch-pattern','测试-##');
 await click(main,'#batch-preview');await click(main,'#batch-run');await text(main,'#batch-status','成功 1 项');await click(main,'#batch-close');assert.ok(fs.existsSync(path.join(home,'测试-01.jpg')));
 await main.locator(".tile").filter({has:main.getByText("测试-01.jpg",{exact:true})}).first().click();
 await click(main,'#collections-open');
 await click(main,'#collections-favorite-add');await text(main,'#collections-status','已收藏');
 await fill(main,'#collections-name','照片回归');await click(main,'#collections-create');await text(main,'#collections-status','相册已建立');
 await click(main,'#collections-add-selection');await text(main,'#collections-status','已加入相册');
 await click(main,'#collections-add-marks');await text(main,'#collections-status','已加入相册');
 await click(main,'#collections-album-delete');await text(main,'#collections-status','已删除相册');
 await click(main,'#collections-favorites .collection-remove');await text(main,'#collections-status','已移除');
 await click(main,'#collections-close');
 await menu(main,'#browser-menubar','帮助','关于追光看图');await click(main,'#about-close');
 await menu(main,'#browser-menubar','帮助','快捷键设置…');
 await click(main,'#shortcut-list [data-shortcut=zoom-fit] button:first-of-type');await main.keyboard.press('Control+Alt+f');
 await click(main,'#shortcut-list [data-shortcut=zoom-fit] button:last-of-type');
 await click(main,'#shortcut-reset');await click(main,'#shortcut-save');await closed(main,'#shortcut-dialog');
 await menu(main,'#browser-menubar','帮助','快捷键设置…');await click(main,'#shortcut-cancel');
 await menu(main,'#browser-menubar','选项','外观设置…');
 await click(main,'#appearance-form input[value=dark]');await click(main,'#appearance-save');await closed(main,'#appearance-dialog');
 await menu(main,'#browser-menubar','选项','外观设置…');await click(main,'#appearance-cancel');
 await menu(main,'#browser-menubar','选项','文件关联…');await open(main,'#assoc-dialog');
 if(launcher){for(const id of ['assoc-common','assoc-all','assoc-clear','assoc-common','assoc-save'])await click(main,'#'+id);await click(main,'#assoc-system');}
 else {
  if(native)await text(main,'#assoc-status','登记');else await text(main,'#assoc-status','只有 Windows');
  await click(main,'#assoc-cancel');
  let registered=[];
  await main.route('**/api/associations',async r=>{
   const body=r.request().postDataJSON?.();
   if(body?.action==='apply')registered=body.types;
   await r.fulfill({status:200,contentType:'application/json',body:JSON.stringify({supported:true,path:'测试追光.exe',moved:false,registered,common:['.jpg'],groups:[{title:'图片',types:['.jpg','.png']}]})});
  });
  await menu(main,'#browser-menubar','选项','文件关联…');
  for(const id of ['assoc-common','assoc-all','assoc-clear','assoc-common','assoc-save'])await click(main,'#'+id);
  await text(main,'#assoc-status','已登记 1 种格式');assert.deepEqual(registered,['.jpg']);
  await click(main,'#assoc-system');await text(main,'#assoc-status','Windows 默认应用');
  await main.unroute('**/api/associations');
 }
 await click(main,'#assoc-cancel');
 await click(main,'#assistantFull');await text(main,'#assistantFull','开');await click(main,'#assistantFull');await text(main,'#assistantFull','关');
 await main.keyboard.press('Control+Shift+d'); // keep independent job
 const opened=context.waitForEvent('page');await click(main,'#studio-open');studio=await opened;await text(studio,'#status','已就绪');
 await studio.evaluate(()=>{window.__qaButtonClicks=[];document.addEventListener('click',e=>{
  const t=e.target.closest?.('button');if(t&&e.isTrusted){const form=t.form?.id||'',d=t.closest('dialog')?.id||'';window.__qaButtonClicks.push(t.id||('button:'+d+':'+form+':'+(t.dataset.step||t.dataset.viewMode||t.dataset.close||t.textContent).trim()));}
 },{capture:true});});
 const studioStatic=await studio.evaluate(()=>[...document.querySelectorAll('button[id]')].map(x=>x.id));
 await click(studio,'#assist');await wait(async()=>(await studio.locator('#assist').getAttribute('aria-pressed'))==='true','assistant on');
 await click(studio,'#assist');await wait(async()=>(await studio.locator('#assist').getAttribute('aria-pressed'))==='false','assistant off');
 await click(studio,'#newJob');await click(studio,'#auto');await wait(async()=>(await studio.locator('#auto').getAttribute('aria-pressed'))==='true','auto on');
 await click(studio,'#add');await click(studio,'#browse');await click(studio,'#filerows button:first-child');await fill(studio,'#dir',disk(home));await click(studio,'#browse');
 await control(studio,'#filerows input[value$="A.jpg"]').check();await control(studio,'#filerows input[value$="测试-01.jpg"]').check();
 await changing(studio,()=>click(studio,'#addForm button[type=submit]'),'add two photos');
 await click(studio,'#editTab');await click(studio,'#prev');await click(studio,'#next');
 await click(studio,'#compare');await click(studio,'#compare');
 for(const d of ['y:-1','y:1','m:-1','m:1','c:-1','c:1','d:-1','d:1'])await changing(studio,()=>click(studio,'[data-step="'+d+'"]'),'keypad '+d);
 await click(studio,'#editTools details summary');
 await changing(studio,()=>click(studio,'#rotate'),'rotate');
 for(const id of ['exp','curve','contrast','straight'])await changing(studio,()=>control(studio,'#'+id).press('ArrowRight'),'slider '+id);
 await changing(studio,()=>click(studio,'#resetTone'),'reset tone');
 await changing(studio,()=>click(studio,'#manualAuto'),'auto single');
 if(cli||launcher||native){
  await changing(studio,()=>click(studio,'#proColor'),'professional color');
  await changing(studio,()=>click(studio,'#proBatch'),'professional color batch');
 }
 await click(studio,'#sample');await control(studio,'#editPhoto').click({position:{x:55,y:65}});await pause(250);
 await click(studio,'#group');await control(studio,'#editPhoto').click({position:{x:55,y:65}});await pause(250);
 await click(studio,'#layoutTab');await click(studio,'#pagePrev');await click(studio,'#pageNext');await click(studio,'#printPreview');
 await changing(studio,()=>control(studio,'#gridGuide').check(),'grid on');
 await changing(studio,()=>control(studio,'#snapGuide').check(),'snap on');
 await click(studio,'#proofOpen');await text(studio,'#proofInfo','300 DPI');
 await control(studio,'#proofMap').click({position:{x:30,y:35}});await text(studio,'#proofInfo','像素');
 await control(studio,'#proofOne').uncheck();await control(studio,'#proofX').press('ArrowRight');
 await text(studio,'#proofInfo','像素');await click(studio,'[data-close=proofDialog]');
 await click(studio,'#replaceTile');await click(studio,'[data-close=addDialog]');
 await click(studio,'#packageOpen');await click(studio,'#packageMore');await click(studio,'#packageRows .package-row:last-child button');
 await changing(studio,()=>click(studio,'#packageApply'),'size package');await closed(studio,'#packageDialog');
 await changing(studio,()=>click(studio,'#undo'),'undo size package');
 await click(studio,'#packageOpen');await click(studio,'[data-close=packageDialog]');
 await changing(studio,()=>control(studio,'#gridGuide').uncheck(),'grid off');
 await changing(studio,()=>control(studio,'#snapGuide').uncheck(),'snap off');
 await choose(studio,'#unit','in');await choose(studio,'#unit','cm');await choose(studio,'#unit','mm');
 await choose(studio,'#paperPreset','0');await changing(studio,()=>click(studio,'#setPaper'),'set paper');
 await choose(studio,'#tilePreset','1');await click(studio,'#sizeTurn');await changing(studio,()=>click(studio,'#setSize'),'tile size');
 await changing(studio,()=>choose(studio,'#crop','manual'),'manual');
 await changing(studio,()=>control(studio,'#cropZoom').press('ArrowRight'),'crop zoom');
 await changing(studio,()=>click(studio,'#resetCrop'),'fit reset');
 await changing(studio,()=>click(studio,'#lockTile'),'lock');await changing(studio,()=>click(studio,'#lockTile'),'unlock');
 await changing(studio,()=>click(studio,'#duplicate'),'copies');
 await changing(studio,()=>click(studio,'#reflow'),'reflow');
 await click(studio,'#frameLayer .frame');
 const a=await studio.locator('#cropStage').boundingBox();
 await studio.mouse.move(a.x+a.width/2,a.y+a.height/2);
 await studio.mouse.down();await studio.mouse.move(a.x+a.width/2+9,a.y+a.height/2+4,{steps:3});await studio.mouse.up();
 await changing(studio,()=>click(studio,'#resetCrop'),'reset after pointer crop');
 await click(studio,'#items .row button:nth-child(2)');
 await click(studio,'#undo');
 await click(studio,'#export');await fill(studio,'#exportDir',disk(dest));await fill(studio,'#exportName','按钮测试');await choose(studio,'#format','png');
 await click(studio,'#exportForm button[type=submit]');await text(studio,'#receipt','已保存');await click(studio,'[data-close=exportDialog]');
 await click(studio,'#archives');await fill(studio,'#archiveName','验收作业');await click(studio,'#saveJob');await control(studio,'#recentJobs option[value="验收作业"]').waitFor({state:'attached'});
 await fill(studio,'#archiveName','验收模板');await click(studio,'#saveTemplate');await control(studio,'#recentTemplates option[value="验收模板"]').waitFor({state:'attached'});
 await choose(studio,'#recentTemplates','验收模板');await click(studio,'#loadTemplate');await closed(studio,'#archiveDialog');
 await click(studio,'#archives');await choose(studio,'#recentJobs','验收作业');await click(studio,'#loadJob');await closed(studio,'#archiveDialog');
 await click(studio,'#archives');
 const missing=(await studio.evaluate(()=>fetch('api/studio').then(r=>r.json()))).items[0].path;
 const moved=path.join(dir,'moved');fs.mkdirSync(moved);
 fs.renameSync(launcher?missing.replace(/^Z:/,'').replaceAll('\\','/'):missing,path.join(moved,path.basename(missing.replaceAll('\\','/'))));
 await fill(studio,'#relinkDir',disk(moved));await changing(studio,()=>click(studio,'#relinkRun'),'relink moved');
 await text(studio,'#relinkNote','找回');await click(studio,'[data-close=archiveDialog]');
 await click(studio,'#add');await click(studio,'[data-close=addDialog]');
 assert.deepEqual(bugs,[]);
 const mainClicks=await main.evaluate(()=>window.__qaButtonClicks);
 const studioClicks=await studio.evaluate(()=>window.__qaButtonClicks);
 const leftMain=mainStatic.filter(x=>!mainClicks.includes(x)&&x!=='quit'&&!x.startsWith('model-'));
 const leftStudio=studioStatic.filter(x=>!studioClicks.includes(x));
 await click(main,'#quit');
 const summary={testedLogical:log.length,mainStaticButtons:mainStatic.length,studioStaticButtons:studioStatic.length,windowsRegistryMocked:!launcher,untestedMainButtonIds:leftMain,untestedStudioButtonIds:leftStudio,clickLog:log,dynamicViewer:[...new Set(mainClicks.filter(x=>x.startsWith('button:')))],dynamicStudio:[...new Set(studioClicks.filter(x=>x.startsWith('button:')))]};
 fs.writeFileSync('build/button-coverage.json',JSON.stringify(summary,null,2));
 console.log(JSON.stringify({...summary,clickLog:undefined,dynamicViewer:undefined,dynamicStudio:undefined}));
 assert.deepEqual(leftStudio,[]);
 assert.deepEqual(leftMain,[]);
})().catch(e=>{console.error(e);console.error('last clicks',log.slice(-13));process.exitCode=1}).finally(async()=>{if(browser)await browser.close();proc.kill()});
