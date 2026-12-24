/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
(() => {
'use strict';
const by=id=>document.getElementById(id);
const target=by('idCanvas')?'id-photo':by('editing')?'studio':'viewer';
const base=location.pathname.replace(/[^/]*$/,'');
const call=(leaf,body)=>fetch('api/'+leaf,body===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}).then(async r=>{if(!r.ok)throw Error((await r.text()).trim());return r.json()});
const alias={replace:'原位替换照片',relink:'在指定目录找回作业照片',add:'导入照片',new:'新建修图作业',export:'保存合成图','job-save':'保存作业','job-load':'打开作业','template-save':'保存模板','template-load':'套用模板'};
const uiChannel=new BroadcastChannel('zhuiguang-studio:'+base);
let enabled=false,exiting=false;
async function authStatus(){const s=await call('app-status?target='+target); enabled=s.assistant;if(target==='viewer'){const b=by('assistantFull');b.textContent=enabled?'助手控制：开':'助手控制：关';b.setAttribute('aria-pressed',String(enabled));}return s;}
if(target==='viewer'){
 const b=document.createElement('button');b.type='button';b.id='assistantFull';b.textContent='助手控制：关';by('studio-open').after(b);
 b.onclick=async e=>{if(!e.isTrusted)return;try{
  const s=await authStatus();
  if(!s.assistant&&!window.confirm('允许已配置的本机助手控制追光看图和修图排版？它能查看当前工作内容并调整；读入新目录、导出和改动本机文件须在窗口确认。退出程序或点关闭可撤回。'))return;
  await call('studio',{op:'assistant',enabled:!s.assistant,expected:s.revision,request:crypto.randomUUID()});await authStatus();uiChannel.postMessage({refresh:true});
 }catch(e){window.alert(e.message)}};
}
function visible(e){return !!e&&e.getClientRects().length>0&&getComputedStyle(e).visibility!=='hidden'&&!e.closest('[hidden]');}
function modalAllows(e){
 const opened=[...document.querySelectorAll('dialog[open]')].filter(x=>x.id!=='assistantModal');
 return !opened.length||opened.at(-1).contains(e);
}
function inAppControl(e){
 return !!e?.id&&!e.id.startsWith("model-")&&!['assistantFull','assist','approveAssistant','denyAssistant','assoc-system','quit'].includes(e.id)&&
  (e.matches('button,input,select,textarea,details')||e.matches('dialog'));
}
function fieldSummary(node){
 const {id,tagName,type,value,checked,disabled}=node;
 return {id,kind:tagName.toLowerCase(),type,label:(node.labels?.[0]?.textContent||node.getAttribute('aria-label')||node.textContent||node.title||'').trim().slice(0,160),
   value:node.matches('input,textarea,select')?(node.type==='checkbox'||node.type==='radio'?checked:String(value).slice(0,300)):undefined,
   disabled:!!disabled,pressed:node.getAttribute('aria-pressed'),options:node.matches('select')?[...node.options].slice(0,200).map(o=>({label:o.textContent,value:o.value})):undefined};
}
function controls(){
 return [...document.querySelectorAll('button[id],input[id],textarea[id],select[id],details[id],dialog[id]')].filter(x=>inAppControl(x)&&visible(x)&&modalAllows(x)).map(fieldSummary);
}
function showApproval(title,info){
 return new Promise(resolve=>{
  const d=document.createElement('dialog');d.id='assistantModal';d.style.maxWidth='min(660px, 90vw)';d.style.padding='22px';
  const h=document.createElement('h2');h.textContent=title;
  const p=document.createElement('pre');p.style.whiteSpace='pre-wrap';p.style.maxHeight='48vh';p.style.overflow='auto';p.textContent=info;
  const a=document.createElement('button'),b=document.createElement('button');a.type=b.type='button';a.id='approveAssistant';b.id='denyAssistant';a.textContent='批准这一次';b.textContent='不批准';
  d.append(h,p,b,a);document.body.append(d);const timeout=setTimeout(()=>finish(false),120000);
  function finish(yes){clearTimeout(timeout);d.close();d.remove();resolve(yes);}
  a.onclick=e=>{if(e.isTrusted)finish(true)};
  b.onclick=e=>{if(e.isTrusted)finish(false)};
  d.oncancel=e=>{e.preventDefault();if(e.isTrusted)finish(false)};
  d.showModal();b.focus();
 });
}
function dangerous(k){
 return /^(?:batch-run|pick-use|pick-create|folder-create|assoc-save|collections-album-delete|studio-open|go|home|pc|up|back|forward|pick-go|pick-drives|pick-near|pick-parent|browse|newJob|saveJob|loadJob|saveTemplate|loadTemplate|reflow|group|fullscreen|idChoose|idSingle|idSheet|idSaveTemplate|idRemoveTemplate)$/u.test(k);
}
function detail(e){
 const arr=[...document.querySelectorAll('dialog[open]')].filter(m=>m.id!=='assistantModal');
 const m=arr.at(-1);
 const state=target==='viewer'?{directory:st.list?.path,active:v.f?.name||st.active?.name,marked:currentPicks()?.size||0,selection:[...st.picked].slice(0,120)}:target==='id-photo'?window.zhuiguangIDPhotoUI?.('state'):window.zhuiguangStudioUI?.('state');
 return JSON.stringify({action:fieldSummary(e),state,dialog:m?[...m.querySelectorAll('select,input,textarea')].filter(visible).map(fieldSummary):[]},null,2);
}
async function interact(c){
 const e=by(c.id);
 if(!inAppControl(e)||!visible(e)||!modalAllows(e)||e.disabled)throw Error('控件不可用；请先读取当前 controls。');
 if(c.op==='set'){
  if(!e.matches('input,select,textarea,details')||e.readOnly||['file','hidden','password'].includes(e.type))throw Error('不是可输入的控件。');
  if(e.matches('details')){e.open=c.value===true;return {control:fieldSummary(e)}}
  if(e.type==='checkbox'||e.type==='radio'){
   if(typeof c.value!=='boolean')throw Error('请传入布尔值。');
   e.checked=c.value;
  }else{
   if(!['string','number'].includes(typeof c.value)||String(c.value).length>32760)throw Error('输入值无效。');
   if(e.matches('select')&&![...e.options].some(o=>o.value===String(c.value)&&!o.disabled))throw Error('没有该选项。');
   e.value=String(c.value);
   if(!e.checkValidity())throw Error('输入值不符合控件的合法范围。');
  }
  e.dispatchEvent(new Event('input',{bubbles:true}));e.dispatchEvent(new Event('change',{bubbles:true}));
 }else {
  if(e.matches('input:not([type=button]):not([type=submit]):not([type=checkbox]):not([type=radio]),select,textarea'))throw Error('请用 set 修改该控件。');
  if(dangerous(c.id)){
   const text=detail(e);
   if(!await showApproval('助手请求操作：'+(fieldSummary(e).label||c.id),text))throw Error('本机没有批准该操作。');
   if(text!==detail(e)||!(await authStatus()).assistant||!visible(e)||e.disabled)throw Error('确认时窗口内容已变，请重新请求。');
  }
  if(e.matches('details'))e.open=!e.open;
  else if(e.matches('dialog')){if(e.open)e.requestClose();else throw Error('此处不能直接打开该弹窗。');}
  else if(e.matches('button[type=submit]')&&e.form&&['addForm','exportForm'].includes(e.form.id))throw Error('用作业操作 add / export 触发文件确认。');
  else if(e.onclick&&e.type!=='submit'&&!['studio-open','fullscreen'].includes(e.id)){
   await e.onclick(new MouseEvent('click'));
  }else e.click();
 }
 await new Promise(r=>setTimeout(r,55));
 return {control:fieldSummary(e),status:(by('idStatus')||by('status'))?.textContent,detail:document.querySelector('dialog[open] [role=status]')?.textContent};
}
const finite=(n,l,h)=>typeof n==='number'&&Number.isFinite(n)&&n>=l&&n<=h;
function viewerState(){
 return {app:'viewer',directory:st.list?.path,subdirs:st.list?.dirs.slice(0,500).map(f=>f.name)||[],count:st.filtered.length,
   active:st.active?.name,visiblePictures:st.filtered.slice(0,500).map(f=>f.name),marked:[...(currentPicks()?.values()||[])].map(f=>f.name).slice(0,500),
   selected:selection().map(f=>f.name).slice(0,500),browserMode:st.viewMode,search:by('search').value,sort:by('sort').value,descending:st.rev,
   image:v.f?{name:v.f.name,ready:v.ready,width:v.w,height:v.h,zoom:v.z,x:v.x,y:v.y,angle:v.angle,sizeMode:v.mode,decode:v.query,locked:v.lock}:null,
   batch:by('batch-dialog').open?{op:batch.op,busy:batch.busy,previewReady:!!batch.plan,status:by('batch-status').textContent}:null,
   dialog:([...document.querySelectorAll('dialog[open]')].filter(x=>x.id!=='assistantModal').at(-1))?.id,status:by('status').textContent,
   commands:{select:'文件名或文件名数组',open:'当前目录的文件名',navigate:'本机目录，需要本机批准',view:['fit','width','height','actual','zoom','pan','rotate','prev','next','first','last','fullscreen','lock','decode','close','slide','style','panel','sort'],mark:['mode','toggle','review','clear','select-all','select-none','inverse','all'],batch:['convert','resize','rotate','copy','move','rename','pick-copy'],context:['properties','folder','copy','cut','paste','layout','about','associations'],preview:'当前照片'}}
}
async function imagePreview(url){
 if(!url)throw Error('没有当前照片可预览。');
 const r=await fetch(url);if(!r.ok)throw Error((await r.text()).trim());
 const b=await r.blob();if(b.size>470000)throw Error('预览超出上限。');if(!/^image\/(?:jpeg|png|webp)$/.test(b.type))throw Error('不能读取这种预览。');
 const data=await new Promise((ok,no)=>{const d=new FileReader;d.onload=()=>ok(String(d.result).split(',')[1]);d.onerror=no;d.readAsDataURL(b)});
 return {preview:{mimeType:b.type,data}};
}
async function viewer(c){
 const a=c.value;
 const vobj=a&&typeof a==='object'?a:{};
 const mode=typeof a==='string'?a:vobj.mode;
 const find=n=>st.list?.photos.find(f=>f.name===n);
 if(c.op==='state')return viewerState();
 if(c.op==='controls')return controls();
 if(c.op==='navigate'){
  if(typeof a!=='string'||a.length>32760||!a.trim())throw Error('请给出完整的本机图片目录。');
  if(st.list?.path!==a&&(!await showApproval('助手请求浏览此文件夹',a)||!enabled))throw Error('没有批准读取该文件夹。');
  if(v.f)quitView();
  if(!await openDir(a))throw Error(by('status').textContent);
 }
 else if(c.op==='open'){
  const f=find(a);if(!f)throw Error('照片不在当前目录。');view(f);
 }
 else if(c.op==='select'){
  if(v.f)quitView();
  const names=Array.isArray(a)?a:[a];const entries=names.map(find);
  if(!names.length||names.length>2000||entries.some(x=>!x))throw Error('部分照片不在当前目录。');
  st.picked=new Set(entries.map(f=>f.path));st.anchor=entries[0].path;select(entries[0],true,true);paintWindow(true);
 }
 else if(c.op==='view'){
  const simple={fit:()=>focusSize('fit'),width:()=>focusSize('width'),height:()=>focusSize('height'),actual:()=>focusSize('actual'),prev:()=>step(-1),next:()=>step(1),first:()=>jump(0),last:()=>jump(st.filtered.length-1),fullscreen:full,lock:zoomLock,decode:()=>by('decode').click(),close:quitView,slide:toggleSlide};
  if(Object.hasOwn(simple,mode)){
   if(!v.f&&mode!=='slide')throw Error('先打开一张照片。');
   if(mode==='fullscreen'){
    if(!await showApproval('助手请求切换全屏','在本机窗口切换全屏或退出全屏。'))throw Error('本机没有批准。');
   }
   await simple[mode]();
  }else if(mode==='style'&&modeButtons.some(b=>b.dataset.viewMode===vobj.style))style(vobj.style);
  else if(mode==='panel'&&['preview','nav','toolbar','address','status'].includes(vobj.panel)){
   if(v.f&&['toolbar','status'].includes(vobj.panel)){const bar=vobj.panel==='toolbar'?viewMenu.nextElementSibling:by('type').parentElement;bar.hidden=!bar.hidden;}else panel(vobj.panel);
  }
  else if(mode==='sort'&&[...by('sort').options].some(o=>o.value===vobj.field))sortAs(vobj.field,typeof vobj.descending==='boolean'?vobj.descending:null);
  else if(mode==='zoom'&&v.ready&&finite(vobj.percent,2,1200)){v.z=vobj.percent/100;v.mode='manual';paint()}
  else if(mode==='pan'&&v.ready&&finite(vobj.x,-100000,100000)&&finite(vobj.y,-100000,100000)){v.x=vobj.x;v.y=vobj.y;paint()}
  else if(mode==='rotate'&&v.ready&&[90,180,270,-90].includes(vobj.deg))rotate(vobj.deg);
  else throw Error('查看指令或参数不正确；请读取 state。');
 }
 else if(c.op==='mark'){
  const map={mode:togglePickMode,toggle:togglePhotoPick,review:togglePickReview,clear:clearPicks,'select-all':()=>pickAll('files'),'select-none':()=>pickAll('none'),inverse:()=>pickAll('inverse'),all:()=>pickAll('all')};
  if(!Object.hasOwn(map,mode))throw Error('选片指令未知。');await map[mode]();
 }
 else if(c.op==='batch'){
  if(by('batch-dialog').open)throw Error('请先关闭当前批处理窗口。');
  if(mode==='pick-copy')await choosePickDestination();
  else if(Object.hasOwn(batchLabels,mode))showBatch(mode);
  else throw Error('批处理种类未知。');
 }
 else if(c.op==='collection'||c.op==='album'){
  if(['open-favorite','open-photo','remove'].includes(mode)&&(!await showApproval('助手请求操作收藏或相册',JSON.stringify(a,null,2))||!(await authStatus()).assistant))throw Error('本机没有批准。');
  return window.zhuiguangCollection(a);
 }
 else if(c.op==='shortcuts')return window.zhuiguangShortcutUI(a);
 else if(c.op==='appearance')return window.zhuiguangAppearanceUI(a);
 
 else if(c.op==='context'){
  const f=v.f||st.active;
  if(mode==='properties'&&f)properties(f);
  else if(mode==='folder')newFolder(st.list?.path);
  else if(mode==='copy'||mode==='cut')saveClipboard(mode==='cut'?'move':'copy');
  else if(mode==='paste')pasteClipboard(st.list?.path);
  else if(mode==='layout'&&f){
   if(!await showApproval('助手请求把照片送入工作台',selection().map(f=>f.path).join('\n')||f.path)||!enabled)throw Error('本机没有批准。');
   window.zhuiguangSendToLayout(f);
  }else if(mode==='about')by('about-dialog').showModal();
  else if(mode==='associations')await openAssociations();
  else throw Error('未知菜单动作，或没有适用照片。');
 }
 else if(c.op==='preview'){const f=v.f||st.active;if(!f||f.kind==='folder')throw Error('请先选择照片。');return imagePreview(img(f,384))}
 else if(c.op==='window'){
  if(mode==='close-view'){quitView();}
  else if(mode==='quit'){
   if(!await showApproval('助手请求退出追光看图','程序会关闭，已写入的作业仍保留。')||!(await authStatus()).assistant)throw Error('本机没有批准。');
   setTimeout(()=>by('quit').onclick(),1800);return {closing:true};
  }else if(mode==='system-file-associations'){
   if(!await showApproval('打开系统默认应用设置','助手仅打开 Windows 的设置页面，不替你修改任何系统默认项。')||!(await authStatus()).assistant)throw Error('本机没有批准。');
   await openAssociations();if(by('assoc-system').disabled)throw Error('当前平台不支持 Windows 关联。');await by('assoc-system').onclick();
   return {status:by('assoc-status').textContent};
  }else if(mode==='network-browser'){
   if(!await showApproval('用系统资源管理器打开网络位置','只打开系统窗口，不读取其中的文件，也不发出网络登录请求。')||!(await authStatus()).assistant)throw Error('本机没有批准。');
   await openNetwork();return {status:by('status').textContent};
  }else throw Error('未知的窗口命令。');
 }
 else throw Error('此操作不适用于看图窗口。');
 return viewerState();
}
let running=false;
async function perform(job){
 const c=job.command;
 try{
  if(!enabled)throw Error('授权已关闭。');
  const out=c.op==='controls'?controls():['click','set'].includes(c.op)?await interact(c):target==='viewer'?await viewer(c):target==='id-photo'?await window.zhuiguangIDPhotoUI(c.op,c.value):await window.zhuiguangStudioUI(c.op,c.value,imagePreview);
  return {ok:true,result:out};
 }catch(e){return {ok:false,error:e.message||String(e)}}
}
async function tick(){
 if(running||exiting)return;
 running=true;
 try{
  const health=await authStatus();
  if(!enabled)return;
  if(!by('assistantModal')&&health.showsApprovals){
    const pending=await call('studio-approval');
    if(pending.length){
     const q=pending[0],c=q.command;
     const items=c.Paths?.filter(Boolean)||[];
     const info=[c.Dir?'目标：'+c.Dir:'',c.Name?(c.Op==='replace'?'源格编号：':'名称：')+c.Name:'',c.Op==='replace'&&c.ID?'目标格编号：'+c.ID:'',c.Format?'格式：'+c.Format:'',c.Page?'页码：'+c.Page:'',c.Op==='export'&&!c.Page?'页码：全部':'',items.length?items.length+' 张照片：\n'+items.slice(0,150).join('\n'):'',items.length>150?'其余 '+(items.length-150)+' 项未显示，请缩小批次后核对。':''].filter(Boolean).join('\n')||'操作针对当前修图排版作业。';
     const allow=items.length<=150&&await showApproval('助手请求：'+(alias[c.Op]||c.Op),info);
     await call('studio-approval',{id:q.id,allow});
    }
  }
  const job=await call('app-ui?target='+target);
  if(job&&!exiting){
   const result=await perform(job);
   for(let i=0;i<3;i++){try{await call('app-ui',{id:job.id,result});break}catch(e){if(i===2)throw e}}
  }
 }catch(e){/* Session may be closing; never replay the UI operation automatically. */}
 finally{running=false;}
}
const timer=setInterval(tick,520);
window.addEventListener('pagehide',()=>{exiting=true;clearInterval(timer)});
tick();
})();
