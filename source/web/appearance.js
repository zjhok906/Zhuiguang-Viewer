/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
'use strict';
const appearanceDialog=document.getElementById('appearance-dialog');
const appearanceForm=document.getElementById('appearance-form');
const appearanceStatus=document.getElementById('appearance-status');
const appearanceSave=document.getElementById('appearance-save');
const appearanceCancel=document.getElementById('appearance-cancel');
const appearanceRoot=document.documentElement;
let appearanceCurrent='system',appearanceSaving=false;
function validAppearance(t){return ['system','light','dark'].includes(t)}
function applyAppearance(t){appearanceRoot.dataset.appearance=t}
const appearancePrefs=fetch('api/appearance').then(r=>r.ok?r.json():null).catch(()=>null);
const appearanceReady=appearancePrefs.then(v=>{
 if (validAppearance(v?.theme))appearanceCurrent=v.theme;
 applyAppearance(appearanceCurrent);
});
async function openAppearance(){
 await appearanceReady;
 if(appearanceDialog.open)return;
 appearanceStatus.textContent='';
 appearanceForm.elements.theme.value=appearanceCurrent;
 appearanceDialog.showModal();
}
appearanceForm.addEventListener('change',()=>{
 const t=appearanceForm.elements.theme.value;
 if(validAppearance(t))applyAppearance(t);
});
appearanceDialog.addEventListener('cancel',e=>{if(appearanceSaving)e.preventDefault()});
appearanceDialog.addEventListener('close',()=>applyAppearance(appearanceCurrent));
appearanceCancel.addEventListener('click',()=>appearanceDialog.close());
appearanceForm.addEventListener('submit',async e=>{
 e.preventDefault();
 const theme=appearanceForm.elements.theme.value;
 if(appearanceSaving||!validAppearance(theme))return;
 appearanceSaving=true;appearanceSave.disabled=true;appearanceCancel.disabled=true;
 for(const radio of appearanceForm.querySelectorAll('input'))radio.disabled=true;
 try{
  const r=await fetch('api/appearance',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({theme})});
  if(!r.ok)throw Error('save');
  appearanceCurrent=theme;applyAppearance(theme);appearanceDialog.close();
 }catch{appearanceStatus.textContent='没能保存外观设置，可以再试一次。'}
 finally{
  appearanceSaving=false;appearanceSave.disabled=false;appearanceCancel.disabled=false;
  for(const radio of appearanceForm.querySelectorAll('input'))radio.disabled=false;
 }
});

// The API stores the preferred width across launches because each launch has a new local origin.
(()=>{
 const handle=document.getElementById('folder-splitter'), pane=document.getElementById('navigation-pane'), work=handle.parentElement;
 const min=96, maxPreferred=680, step=16;
 let active=null,touched=false,pending=Promise.resolve();
 const limit=()=>Math.max(min,Math.min(maxPreferred,Math.floor(work.clientWidth*.62),work.clientWidth-245));
 const current=()=>Math.round(pane.getBoundingClientRect().width);
 function value(){
  handle.setAttribute('aria-valuemin',String(min));
  handle.setAttribute('aria-valuemax',String(limit()));
  handle.setAttribute('aria-valuenow',String(Math.max(min,Math.min(limit(),current()))));
 }
 function setWidth(width){
  work.style.setProperty('--folder-width',width+'px');
  value();
  if(typeof paintWindow==='function' && st.list)paintWindow();
 }
 function save(width){
  pending=pending.catch(()=>{}).then(()=>fetch('api/appearance',{
   method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({folderWidth:width}),keepalive:true,
  })).catch(()=>{});
 }
 appearancePrefs.then(v=>{
  if(!touched&&Number.isInteger(v?.folderWidth)&&v.folderWidth>=min&&v.folderWidth<=maxPreferred)setWidth(v.folderWidth);
 }).catch(()=>{});
 window.zhuiguangFolderWidth=width=>{
  if(width===undefined)return {width:current(),min,max:limit()};
  if(!Number.isInteger(width)||width<min||width>limit())throw Error('宽度超出当前窗口可用范围。');
  touched=true;setWidth(width);save(width);return {width,min,max:limit()};
 };
 new ResizeObserver(value).observe(pane);
 handle.addEventListener('pointerdown',e=>{
  if(e.button!==0||active)return;
  e.preventDefault();touched=true;handle.focus({preventScroll:true});
  active={id:e.pointerId,x:e.clientX,width:current(),style:work.style.getPropertyValue('--folder-width')};
  handle.setPointerCapture(e.pointerId);
  document.body.classList.add('folder-resizing');
 });
 handle.addEventListener('pointermove',e=>{
  if(e.pointerId!==active?.id)return;
  setWidth(Math.max(min,Math.min(limit(),Math.round(active.width+e.clientX-active.x))));
 });
 function finish(e,cancelled){
  if(e.pointerId!==active?.id)return;
  const start=active;active=null;document.body.classList.remove('folder-resizing');
  if(cancelled||start.width===current()){
   if(start.style)work.style.setProperty('--folder-width',start.style);
   else work.style.removeProperty('--folder-width');
   value();
   if(typeof paintWindow==='function'&&st.list)paintWindow();
  }else save(current());
 }
 handle.addEventListener('pointerup',e=>finish(e,false));
 handle.addEventListener('pointercancel',e=>finish(e,true));
 handle.addEventListener('lostpointercapture',e=>finish(e,true));
 handle.addEventListener('keydown',e=>{
  if(!['ArrowLeft','ArrowRight','Home','End'].includes(e.key)||e.altKey||e.ctrlKey||e.metaKey)return;
  e.preventDefault();touched=true;
  const old=current(), width=Math.max(min,Math.min(limit(),({Home:min,End:limit(),ArrowLeft:old-step,ArrowRight:old+step})[e.key]));
  if(width!==old){setWidth(width);save(width)}
 });
 value();
})();

// File association only advertises supported file types to Windows.
// Reading, opening, canceling and selecting checkboxes do not write.
const assocUI=(()=>{
 const by=id=>document.getElementById('assoc-'+id);
 const dialog=by('dialog'),types=by('types'),status=by('status');
 let state=null,busy=false,opening=0;
 const checked=()=>[...types.querySelectorAll('input:checked')].map(x=>x.value);
 const applyControls=()=>{
  const inputs=[...types.querySelectorAll('input')];
  for(const x of inputs)x.disabled=busy;
  for(const n of ['common','all','clear'])by(n).disabled=busy||!state?.supported;
  by('save').disabled=busy||!state?.supported||(!checked().length&&!state.registered?.length);
  by('system').disabled=busy||!state?.supported;
  by('cancel').disabled=busy;
 };
 async function request(body){
  const r=await fetch('api/associations',body?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:undefined);
  if(!r.ok)throw Error((await r.text()).trim()||'未能读取文件关联');
  return r.json();
 }
 function render(s){
  state=s;by('path').textContent=s.path||'不适用';by('path').title=s.path||'';
  types.replaceChildren();
  for(const g of s.groups||[]){
   const field=document.createElement('fieldset'),title=document.createElement('legend');
   title.textContent=g.title;field.append(title);
   for(const ext of g.types){
    const label=document.createElement('label'),input=document.createElement('input');
    input.type='checkbox';input.value=ext;input.checked=(s.registered||[]).includes(ext);
    label.append(input,document.createTextNode(ext));field.append(label);
   }
   types.append(field);
  }
  applyControls();
 }
 function select(f){
  if(!state?.supported||busy)return;
  for(const x of types.querySelectorAll('input'))x.checked=f(x.value);
  applyControls();
 }
 by('common').onclick=()=>select(v=>state.common.includes(v)||checked().includes(v));
 by('all').onclick=()=>select(()=>true);
 by('clear').onclick=()=>select(()=>false);
 types.addEventListener('change',applyControls);
 by('cancel').onclick=()=>{if(!busy)dialog.close()};
 dialog.addEventListener('cancel',e=>{if(busy)e.preventDefault()});
 by('save').onclick=async()=>{
  if(by('save').disabled)return;
  const extensions=checked();
  const wasMoved=state.moved;
  busy=true;applyControls();status.textContent='正在登记…';
  try{
   const s=await request({action:'apply',types:extensions});
   render(s);by('cancel').textContent='关闭';
   status.textContent=extensions.length?'已登记 '+extensions.length+' 种格式。'+(wasMoved?'已更新程序位置。':'')+' 可打开 Windows 默认应用确认。':'已取消追光看图的登记。若以前已设为默认，请在 Windows 默认应用里改回其他程序。';
  }catch(e){status.textContent=e.message}
  finally{busy=false;applyControls()}
 };
 by('system').onclick=async()=>{
  if(by('system').disabled)return;
  busy=true;applyControls();
  try{await request({action:'settings'});status.textContent='请在 Windows 默认应用中选择追光看图并确认。'}
  catch(e){status.textContent=e.message}
  finally{busy=false;applyControls()}
 };
 return {choose(list){
  if(!dialog.open||!state?.supported||!Array.isArray(list)||list.some(x=>![...types.querySelectorAll('input')].some(a=>a.value===x)))throw Error('不支持这样的关联选项。');
  select(x=>list.includes(x));return checked();
 }, snapshot:()=>({supported:!!state?.supported,groups:state?.groups||[],registered:state?.registered||[],selected:checked()}),open:async()=>{
   if(dialog.open)return;
   const id=++opening;
   render({supported:false});
   status.textContent='正在读取当前登记…';by('cancel').textContent='取消';
   dialog.showModal();by('cancel').focus();
   try{
    const s=await request();
    if(id!==opening||!dialog.open)return;
    render(s);
    status.textContent=s.supported?(s.moved?'程序位置已改变。保留勾选并点「确定登记」即可更新。':s.registered?.length?'当前登记 '+s.registered.length+' 种格式。':'未登记任何格式。'):'只有 Windows 支持文件关联。';
   }catch(e){if(id===opening&&dialog.open)status.textContent=e.message}
 }};
})();
function openAssociations(){return assocUI.open()}

window.zhuiguangAppearanceUI=async arg=>{
 const mode=typeof arg==='string'?arg:arg?.mode;
 if(mode==='width')return window.zhuiguangFolderWidth(arg.value);
 if(mode==='associations'||mode==='association-types'){
  await openAssociations();if(mode==='association-types')assocUI.choose(arg.types);return assocUI.snapshot();
 }
 await openAppearance();
 if(mode==='theme'){
  if(!validAppearance(arg.value))throw Error('未知主题。');
  appearanceForm.elements.theme.value=arg.value;appearanceForm.dispatchEvent(new Event('change',{bubbles:true}));
 }
 return {theme:appearanceForm.elements.theme.value,savedTheme:appearanceCurrent};
};
