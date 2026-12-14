/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
'use strict';

// Scopes: browsing, any single-photo view, ordinary single-photo view, and picking.
const KS=[];
const register=(id,label,scope,keys,run,repeat=false)=>KS.push({id,label,scope,keys:keys.split(' '),run,repeat});
const both=['browse','view','pick'], browserOnly=['browse'], pic=['view','pick'];
const add=(id,label,sc,k,fun,r)=>register(id,label,sc,k,fun,r);
const focusBrowser=()=>$('browser').focus({preventScroll:true});
add('next','下一张',pic,'pagedown arrowright',()=>step(1),true);
add('prev','上一张',pic,'pageup arrowleft backspace',()=>step(-1),true);
add('next-space','空格翻下一张（非选照片）',['view'],'space',()=>step(1),true);
add('mark','标记／取消／移出（选照片）',['pick'],'space',togglePhotoPick);
add('first','第一张',pic,'home',()=>jump(0));
add('last','最后一张',pic,'end',()=>jump(st.filtered.length-1));
add('close-view','返回浏览',pic,'enter escape ctrl+f4',quitView);
add('full-photo','单张全屏',pic,'f',full);
add('full-browser','浏览全屏',browserOnly,'ctrl+f4',toggleViewFull);
add('zoom-adjust','缩放为指定比例',pic,'z',zoomCustom);
add('zoom-plus','放大',pic,'+ = numpadadd',()=>zoomKey(1.25),true);
add('zoom-minus','缩小',pic,'- _ numpadsubtract',()=>zoomKey(.8),true);
add('zoom-fit','适合图像',pic,'* 0',()=>focusSize('fit'));
add('zoom-actual','原始大小',pic,'/ 1',()=>focusSize('actual'));
add('zoom-width','适合宽度',pic,'alt+arrowright',()=>focusSize('width'));
add('zoom-height','适合高度',pic,'alt+arrowdown',()=>focusSize('height'));
add('zoom-lock','锁定缩放',pic,'ctrl+numpaddivide',zoomLock);
add('angle-right','向右预览旋转',pic,'r',()=>rotate(90));
add('angle-left','向左预览旋转',pic,'l',()=>rotate(-90));
add('reload','刷新／重新载入',both,'f5',()=>v.f?view(v.f,v.query):$('refresh').click());
add('slide-view','单张播放／暂停幻灯片',pic,'pause',toggleSlide);
add('slide-folder','文件夹播放幻灯片',browserOnly,'ctrl+s',toggleSlide);
for(const [id,name,key] of [['resize','批量调整大小','ctrl+r'],['convert','批量格式转换','ctrl+f'],['rotate','旋转／翻转另存','ctrl+j'],['copy','复制到','alt+c'],['move','移动到','alt+m']])add(id,name,both,key,()=>showBatch(id));
add('rename','重命名',both,'f2',()=>showBatch('rename',true));
add('rename-many','批量重命名',browserOnly,'alt+r',()=>showBatch('rename'));
add('props','属性',both,'alt+enter',()=>properties(v.f||st.active));
add('open','打开路径',both,'ctrl+o',focusBrowserPath);
add('quit','退出轻览',both,'alt+x',()=>$('quit').click());
add('cut','剪切图片（轻览内）',browserOnly,'ctrl+x',()=>saveClipboard('move'));
add('clip-copy','复制图片（轻览内）',browserOnly,'ctrl+c',()=>saveClipboard('copy'));
add('paste','粘贴图片（轻览内）',browserOnly,'ctrl+v',()=>pasteClipboard(st.list?.path));
add('files','选择所有文件',browserOnly,'ctrl+a',()=>pickAll('files'));
add('all','全选',browserOnly,'ctrl+shift+a',()=>pickAll('all'));
add('none','不选',browserOnly,'ctrl+shift+d',()=>pickAll('none'));
add('inverse','反选',browserOnly,'ctrl+shift+i',()=>pickAll('inverse'));
add('search','搜索当前文件夹',browserOnly,'f3',()=>$('search').focus());
add('back','后退',browserOnly,'alt+arrowleft',()=>travel(-1));
add('forward','前进',browserOnly,'alt+arrowright',()=>travel(1));
add('parent','返回上一级',browserOnly,'backspace alt+arrowup',()=>$('up').click());
add('open-selected','打开当前项目',browserOnly,'enter',()=>activate(st.active));
for(const [id,name,key] of [['nav','导航面板','n'],['toolbar','工具栏','t'],['status','状态栏','b'],['preview','预览面板','p'],['address','地址栏','l']]){
 const shared=id==='toolbar'||id==='status';
 add('panel-'+id,name,shared?both:browserOnly,'ctrl+shift+'+key,()=>{
  if(v.f){const bar=id==='toolbar'?viewMenu.nextElementSibling:$('type').parentElement;bar.hidden=!bar.hidden}
  else panel(id);
 });
}
for(const [i,[title,mode]] of [['缩略图和说明','described'],['缩略图','thumbs'],['大图标','large-icons'],['小图标','small-icons'],['列表','list'],['详细信息','details']].entries()){
 add('layout-'+mode,title,browserOnly,'f'+(i+7),()=>{closeBars();style(mode);focusBrowser()});
}
for(const [id,name,k,fn] of [
 ['format','按格式排序','numpad0 numpad3',()=>sortAs('ext')],['name','按名称排序','numpad1',()=>sortAs('name')],
 ['size','按大小排序','numpad2',()=>sortAs('size')],['mod','按修改日期排序','numpad4',()=>sortAs('mod')],
 ['up','升序','numpadadd',()=>sortAs(null,false)],['down','降序','numpadsubtract',()=>sortAs(null,true)]])add('sort-'+id,name,browserOnly,k,fn);
for(const [key,name] of [['arrowright','右选'],['arrowleft','左选'],['arrowdown','下选'],['arrowup','上选'],['home','选第一项'],['end','选最后一项']]){
 add('browse-'+key,name,browserOnly,key,()=>selectByKey(key),true);
}
add('context','打开右键菜单',both,'contextmenu shift+f10',()=>showKeyboardContext());

const shortcutDialog=$('shortcut-dialog'), modifierNames=['ctrl','alt','shift','meta'];
const keyLabels={ctrl:'Ctrl',alt:'Alt',shift:'Shift',meta:'Win',space:'空格',pageup:'Page Up',pagedown:'Page Down',arrowleft:'←',arrowright:'→',arrowup:'↑',arrowdown:'↓',escape:'Esc',backspace:'Backspace',contextmenu:'菜单键',numpaddivide:'数字键盘 /',numpadadd:'数字键盘 +',numpadsubtract:'数字键盘 −'};
let shortcuts={},draft={},capturing='',pendingSave=false,loadShortcutError=false;
function shortcutScope(){return v.f?(pickMode||reviewPicks?'pick':'view'):'browse'}
function bindings(row,settings=shortcuts){return Object.hasOwn(settings,row.id)?[settings[row.id]]:row.keys}
function labelKey(k){return k.replace(/(ctrl|alt|shift|meta)\+/g,(_,m)=>keyLabels[m]+'+').replace(/[^+]*$/,m=>keyLabels[m]||m.replace(/^numpad(\d)$/,'数字键盘 $1')||m).replace(/(^|\+)([a-z])$/i,(_,a,b)=>a+b.toUpperCase()).replace(/(^|\+)f(\d+)$/i,'$1F$2')}
function encodeShortcut(e){
 let k=e.code?.startsWith('Numpad')&&/^(Numpad[0-9]|Numpad(Add|Subtract|Multiply|Divide|Decimal|Enter))$/.test(e.code)?e.code.toLowerCase():e.key?.toLowerCase();
 if(!k||['shift','control','alt','meta','dead','unidentified','process','altgraph','capslock','numlock','scrolllock','tab','escape'].includes(k)&&k!=='escape')return '';
 if(k===' ')k='space';
 const charSymbol=k.length===1&&!/^[a-z0-9]$/.test(k);
 return [e.ctrlKey?'ctrl':'',e.altKey?'alt':'',e.shiftKey&&!charSymbol?'shift':'',e.metaKey?'meta':'',k].filter(Boolean).join('+');
}
function conflictFor(row,code,settings){
 return KS.find(r=>r!==row&&r.scope.some(s=>row.scope.includes(s))&&bindings(r,settings).includes(code));
}
function runShortcut(e,textFocus){
 if(e.defaultPrevented||e.isComposing||textFocus)return false;
 const code=encodeShortcut(e),scope=shortcutScope();
 const row=KS.find(r=>r.scope.includes(scope)&&bindings(r).includes(code));
 if(!row)return false;
 if(['cut','clip-copy','paste'].includes(row.id)&&window.getSelection()?.toString())return false;
 if((row.id.startsWith('browse-')||row.id==='open-selected'||row.id==='parent')&&['BUTTON','SUMMARY'].includes(e.target.tagName)&&!code.includes('+'))return false;
 e.preventDefault();if(!e.repeat||row.repeat)row.run();return true;
}
function openShortcuts(){
 if(shortcutDialog.open)return;
 if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});
 draft={...shortcuts};capturing='';renderShortcuts();
 $('shortcut-status').textContent=loadShortcutError?'原设置读取失败，当前使用默认值。':'';
 shortcutDialog.showModal();
}
function renderShortcuts(){
 const list=$('shortcut-list'), scroll=list.scrollTop, frag=document.createDocumentFragment();
 for(const row of KS){
  const a=el('div','shortcut-row');a.dataset.shortcut=row.id;
  const group=row.scope.length===3?'通用':row.scope.includes('browse')?'浏览':row.scope.includes('pick')?'单张／选片':'单张';
  a.append(el('span','',row.label+' · '+group),el('kbd','',bindings(row,draft).map(labelKey).join(' / ')));
  const bk=el('button','',capturing===row.id?'等你按键…':'修改');
  bk.type='button';bk.onclick=()=>{capturing=row.id;renderShortcuts();$('shortcut-status').textContent='按新的快捷键，Esc 取消这次修改。'};
  const def=el('button','','默认');def.type='button';def.disabled=!Object.hasOwn(draft,row.id);
  def.onclick=()=>{
   const conflict=row.keys.map(k=>conflictFor(row,k,draft)).find(Boolean);
   if(conflict){$('shortcut-status').textContent='与「'+conflict.label+'」冲突，请先改那一项或全部恢复默认。';return}
   delete draft[row.id];capturing='';renderShortcuts();
  };
  a.append(bk,def);frag.append(a);
 }
 list.replaceChildren(frag);list.scrollTop=scroll;
 if(capturing)list.querySelector('[data-shortcut='+capturing+'] button')?.focus({preventScroll:true});
}
function listShortcutFocus(id){$('shortcut-list').querySelector('[data-shortcut='+id+'] button')?.focus({preventScroll:true})}
shortcutDialog.addEventListener('keydown',e=>{
 if(!capturing||pendingSave)return;
 e.preventDefault();e.stopPropagation();
 if(e.key==='Escape'){capturing='';renderShortcuts();$('shortcut-status').textContent='已取消这次修改。';return}
 const code=encodeShortcut(e),row=KS.find(r=>r.id===capturing);
 if(!code||e.repeat)return;
 const other=conflictFor(row,code,draft);
 if(other){$('shortcut-status').textContent='按键冲突：已用于「'+other.label+'」，请按其他键。';return}
 draft[row.id]=code;capturing='';renderShortcuts();listShortcutFocus(row.id);$('shortcut-status').textContent='已修改，点击保存后生效。';
});
$('shortcut-reset').onclick=()=>{if(!pendingSave){capturing='';draft={};renderShortcuts();$('shortcut-status').textContent='已恢复默认，点击保存后生效。'}};
$('shortcut-cancel').onclick=()=>{if(!pendingSave)shortcutDialog.close()};
shortcutDialog.addEventListener('cancel',e=>{if(pendingSave)e.preventDefault()});
$('shortcut-save').onclick=async()=>{
 if(pendingSave||capturing)return;
 pendingSave=true;$('shortcut-save').disabled=true;
 try{
  const r=await fetch('api/shortcuts',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(draft)});
  if(!r.ok)throw Error((await r.text()).trim());
  shortcuts={...draft};loadShortcutError=false;updateShortcutHints();shortcutDialog.close();
  (v.f?$('return'):$('browser')).focus({preventScroll:true});
 }catch(e){$('shortcut-status').textContent=e.message}
 finally{pendingSave=false;$('shortcut-save').disabled=false}
};

const hintCodes={'Page Down':'pagedown','Page Up':'pageup','Alt+→':'alt+arrowright','Alt+←':'alt+arrowleft','Alt+↓':'alt+arrowdown','Ctrl+Num /':'ctrl+numpaddivide','−':'-'};
function hintFor(code,mode){
 const key=hintCodes[code]||code.toLowerCase();
 const row=KS.find(r=>r.scope.includes(mode)&&r.keys.includes(key));
 return row?bindings(row).map(labelKey).join(' / '):code;
}
function updateShortcutHints(){
 for(const b of document.querySelectorAll('kbd[data-default-shortcut]')){
  const menu=b.closest('#viewer-menubar'), ctx=b.closest('#context-menu');
  b.textContent=hintFor(b.dataset.defaultShortcut,menu||ctx&&v.f?'view':'browse');
 }
}
(async()=>{
 try{
  const saved=await get('shortcuts');
  if(!saved||Array.isArray(saved)||typeof saved!=='object')throw Error();
  const candidate={};
  for(const row of KS)if(Object.hasOwn(saved,row.id)&&typeof saved[row.id]==='string')candidate[row.id]=saved[row.id];
  for(const row of KS)if(Object.hasOwn(candidate,row.id)&&conflictFor(row,candidate[row.id],candidate))throw Error();
  shortcuts=candidate;updateShortcutHints();
 }catch(_){loadShortcutError=true}
})();

window.zhuiguangShortcutUI=async arg=>{
 if(!shortcutDialog.open)openShortcuts();
 const mode=typeof arg==='string'?arg:arg?.mode;
 if(mode==='get'||!mode)return KS.map(row=>({id:row.id,label:row.label,scope:row.scope,keys:bindings(row,draft)}));
 if(pendingSave)throw Error('正保存快捷键。');
 if(mode==='set'||mode==='default'){
  const row=KS.find(r=>r.id===arg.id);
  if(!row)throw Error('未知快捷键功能。');
  const code=arg.key?.toLowerCase();
  if(mode==='set'&&(!code||code.length>48||!/^(?:(?:ctrl|alt|shift|meta)\+)*(?:[a-z][a-z0-9]*|[0-9]|[+*\/=_-])$/u.test(code)))throw Error('快捷键格式不正确。');
  const other=(mode==='set'?[code]:row.keys).map(k=>conflictFor(row,k,draft)).find(Boolean);
  if(other)throw Error('与「'+other.label+'」冲突。');
  if(mode==='set')draft[row.id]=code;else delete draft[row.id];
  capturing='';renderShortcuts();return {id:row.id,keys:bindings(row,draft),saved:false};
 }
 if(mode==='save'){await $('shortcut-save').onclick();if(shortcutDialog.open)throw Error($('shortcut-status').textContent||'未保存');return {saved:true};}
 if(mode==='reset'){$('shortcut-reset').onclick();return {saved:false};}
 if(mode==='close'){$('shortcut-cancel').onclick();return {closed:true};}
 throw Error('未知快捷键操作。');
};
