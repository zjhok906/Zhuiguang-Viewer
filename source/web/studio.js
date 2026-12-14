/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
(()=> {
'use strict';
const $=id=>document.getElementById(id);
const base=location.pathname.replace(/[^/]*$/,'');
const bridge=new BroadcastChannel("zhuiguang-studio:"+base);
const preset=[['A4',210,297],['5 寸 · 3.5×5',88.9,127],['6 寸 · 4×6',101.6,152.4],['大 6 寸 · 4.5×6',114.3,152.4],['7 寸 · 5×7',127,177.8],['6×8',152.4,203.2],['8×10',203.2,254],['8×12',203.2,304.8]];
const unitFactors={mm:1, cm:10, in:25.4};
let replaceID='';
const tileDragType='application/x-zhuiguang-studio-tile';
let state=null, selected='', page=0, mode=location.hash==='#layout'?'layout':'edit', avant=false, picker='', busy=false, series=Promise.resolve(), init=null, drag=null, refreshSeq=0;
const current=()=>state?.items.find(a=>a.id===selected);
const sq=(path,args={})=>'api/'+path+'?'+new URLSearchParams(args);
const msg=(t,err=false)=>{$('status').textContent=t;$('status').dataset.error=String(err)};
const factor=()=>unitFactors[$('unit').value]||1;
const f=v=>Number((v/factor()).toFixed(4));
const n=id=>Number($(id).value)*factor();
function setSafe(id,v){if(document.activeElement!==$(id))$(id).value=v}
function node(tag,txt){const e=document.createElement(tag);if(txt)e.textContent=txt;return e}
async function get(path,args){const r=await fetch(sq(path,args));if(!r.ok)throw Error((await r.text()).trim());return r.json();}
async function refresh(){const j=await get('studio');if(!state||j.revision>=state.revision){state=j;render()}}
function invoke(op,args={}){
 const work=async ()=>{
  if(!state)await refresh();
  const request=crypto.randomUUID();const body=JSON.stringify({op,expected:state.revision,request,...args});
  let response;
  for(let i=0;i<2;i++){try{response=await fetch('api/studio',{method:'POST',headers:{'Content-Type':'application/json'},body});break}catch(e){if(i)throw e;}}
  if(response.status===409){await refresh();throw Error('作业刚有更新，请重新操作。')}
  if(!response.ok)throw Error((await response.text()).trim());
  const result=await response.json();
  if(op!=='export'){state=result;render()}
  return result;
 };
 const p=series.then(work);series=p.catch(()=>{});return p;
}
function action(op,args={},label='已保存'){return invoke(op,args).then(v=>{msg(v?.notice||label);return v;}).catch(e=>{msg(e.message,true);});}
function tabs(m){mode=m==='layout'?'layout':'edit';$('editing').hidden=mode!=='edit';$('layout').hidden=mode!=='layout';$('editTools').hidden=mode!=='edit';$('layoutTools').hidden=mode!=='layout';$('editTab').setAttribute('aria-pressed',String(mode==='edit'));$('layoutTab').setAttribute('aria-pressed',String(mode==='layout'));render()}
function photoURL(a,orig=false){return sq('studio/preview',{id:a.id,original:orig?'1':'0',v:state.revision})}
function render(){
 $('proColor').setAttribute('aria-pressed',String(!!current()?.adjust.photoCraft));
 if(!state)return;
 let a=current();if(!a&&state.items.length){selected=state.items[0].id;a=current()}
 page=Math.max(0,Math.min(page,state.pageCount-1));$('replaceTile').disabled=!a||a.locked;$('packageOpen').disabled=!a||a.locked;$('proofOpen').disabled=!state.pageCount;
 $('gridGuide').checked=!!state.Grid;$('snapGuide').checked=!!state.Snap;
 $('auto').textContent='自动校色：'+(state.auto?'开':'关');$('auto').setAttribute('aria-pressed',String(state.auto));
 $('assist').setAttribute('aria-pressed',String(state.assistant));
 $('assist').textContent=state.assistant?'助手接口：已授权':'助手接口';
 const items=document.createDocumentFragment();
 for(const [i,p] of state.items.entries()){
  const r=node('div');r.className='row';r.setAttribute('aria-current',String(p.id===selected));
  const choose=node('button',i+1+'  '+p.name);choose.title=p.name;choose.draggable=true;choose.ondragstart=e=>{e.dataTransfer.setData(tileDragType,p.id);e.dataTransfer.effectAllowed='copy';};
  if(p.review||p.locked)choose.append(node('small',(p.review?'校色待复核 ':'')+(p.locked?'已锁定':'')));
  choose.onclick=()=>pick(p.id);const remove=node('button','×'); remove.title='仅从作业移除';remove.setAttribute('aria-label','移除 '+p.name);
  remove.onclick=()=>action('remove',{id:p.id},'已从工作台移除，原图未动');
  r.append(choose,remove);items.append(r);
 }
 $('items').replaceChildren(items);
 $('empty').hidden=!!a;$('editPhoto').hidden=!a;
 $('editMeta').textContent=a?a.name+(a.review?' · 校色待复核':''):'选一张照片开始';
 if(a){
  const u=photoURL(a,avant);if($('editPhoto').dataset.u!==u){$('editPhoto').dataset.u=u;$('editPhoto').src=u}
  $('toneNote').textContent='黄 '+(a.adjust.yellow||0)+'  洋红 '+(a.adjust.magenta||0)+'  青 '+(a.adjust.cyan||0)+'  亮暗 '+(a.adjust.density||0);
  setSafe('exp',a.adjust.exposure||0);setSafe('contrast',a.adjust.contrast||0);setSafe('curve',a.adjust.curve||0);setSafe('crop',a.mode);setSafe('straight',a.adjust.straight||0);setSafe('cropZoom',a.zoom||1);
  setSafe('tw',f(a.W));setSafe('th',f(a.H));
  if($('cropPhoto').dataset.u!==photoURL(a)){$('cropPhoto').dataset.u=photoURL(a);$('cropPhoto').src=photoURL(a)}
  const ratio=a.W/a.H;$('cropStage').style.aspectRatio=ratio.toFixed(4);$('cropPhoto').style.objectFit=a.mode==='fit'?'contain':'cover';$('cropPhoto').style.width='100%';$('cropPhoto').style.height='100%';
  $('cropPhoto').style.transform=a.mode==='manual'?'scale('+(a.zoom||1)+')':'';$('cropPhoto').style.objectPosition=((.5+a.DX)*100)+'% '+((.5+a.DY)*100)+'%';
  $('lockTile').textContent=a.locked?'解除锁定':'锁定此格';
 }
 setSafe('pw',f(state.PaperW));setSafe('ph',f(state.PaperH));setSafe('margin',f(state.Margin));setSafe('gap',f(state.Gap));setSafe('dpi',state.dpi);
 $('pageInfo').textContent=state.pageCount?(page+1)+' / '+state.pageCount+' 页 · '+state.items.length+' 张': '还没有出片页';
 $('paper').hidden=!state.pageCount;
 if(mode==='layout')renderPaper();
}
function renderPaper(force=false){
 if(!state||!state.pageCount)return;
 const q=$('paperStage'),r=state.PaperW/state.PaperH;
 const w=Math.max(80,Math.min(q.clientWidth-40,(q.clientHeight-24)*r));
 $('paper').style.width=w+'px';$('paper').style.height=(w/r)+'px';
 const guide=$('guideLayer'),m=state.Margin,zoom=w/state.PaperW;
 guide.hidden=!state.Grid;
 Object.assign(guide.style,{inset:(m*zoom)+'px',backgroundSize:(10*zoom)+'px '+(10*zoom)+'px'});
 const overlay=document.createDocumentFragment();
 state.items.filter(a=>a.page===page).forEach(a=>{
   const cell=node('button');cell.className='frame';cell.title=a.name;cell.setAttribute('aria-label',a.name+' 出片格');cell.setAttribute('aria-current',String(a.id===selected));
   const R=a.rect;Object.assign(cell.style,{left:R.X/state.PaperW*100+'%',top:R.Y/state.PaperH*100+'%',width:R.W/state.PaperW*100+'%',height:R.H/state.PaperH*100+'%'});
   cell.onclick=()=>{selected=a.id;render()};
   cell.ondragover=e=>{if(!a.locked&&e.dataTransfer.types.includes(tileDragType)){e.preventDefault();e.dataTransfer.dropEffect='copy';cell.classList.add('can-replace')}};
   cell.ondragleave=()=>cell.classList.remove('can-replace');
   cell.ondrop=e=>{
    cell.classList.remove('can-replace');
    if(a.locked||!e.dataTransfer.types.includes(tileDragType))return;
    e.preventDefault();
    const id=e.dataTransfer.getData(tileDragType);
    if(id&&id!==a.id&&state.items.some(x=>x.id===id)){
     selected=a.id;action('replace',{id:a.id,mode:'from-tile',name:id},'已原位换图，位置和尺寸不变');
    }
   };

   cell.onpointerdown=e=>{
    if(a.locked||e.button!==0)return;
    e.preventDefault();const startX=e.clientX,startY=e.clientY;cell.setPointerCapture(e.pointerId);
    const scale=w/state.PaperW;let dx=0,dy=0;
    cell.onpointermove=o=>{dx=(o.clientX-startX)/scale;dy=(o.clientY-startY)/scale;cell.style.transform='translate('+((o.clientX-startX))+'px,'+(o.clientY-startY)+'px)'};
    cell.onpointerup=()=>{cell.onpointermove=null;cell.onpointerup=null;cell.style.transform='';selected=a.id;if(Math.abs(dx)+Math.abs(dy)>.5)action('place',{id:a.id,page:page+1,x:R.X+dx,y:R.Y+dy,enabled:true});else render()};
   };
   overlay.append(cell);
 });
 $('frameLayer').replaceChildren(overlay);
 const u=sq('studio/page',{p:page,v:state.revision});
 if(!force&&$('sheet').dataset.u===u)return;
 $('sheet').dataset.u=u;
 const seriesID=++refreshSeq;
 fetch(u).then(async r=>{
  if(!r.ok)throw Error((await r.text()).trim());
  const warning=Number(r.headers.get('X-Zhuiguang-Review')||0), b=await r.blob();
  if(seriesID!==refreshSeq)return;
  if($('sheet').dataset.blob)URL.revokeObjectURL($('sheet').dataset.blob);
  const id=URL.createObjectURL(b);$('sheet').dataset.blob=id;$('sheet').src=id;
  if(warning)msg('本页 '+warning+' 格可能切到人脸，请手动挪框、用完整显示或尝试简单背景补边。',true);
 }).catch(e=>msg(e.message,true))
}
function pick(i,goPage=true){selected=i;const p=current();if(p&&goPage)page=p.page;avant=false;$('compare').setAttribute('aria-pressed','false');render()}
function shift(delta){if(!state?.items.length)return;const i=state.items.findIndex(a=>a.id===selected),j=Math.max(0,Math.min(state.items.length-1,i+delta));pick(state.items[j].id)}
function localStep(ch,d){const a=current();if(!a)return;action('step',{id:a.id,mode:ch,delta:d})}
function beforeAfter(){avant=!avant;$('compare').textContent=avant?'看校色后':'看原色';$('compare').setAttribute('aria-pressed',String(avant));render()}
function paperPage(d){page=Math.max(0,Math.min(state.pageCount-1,page+d));const first=state.items.find(a=>a.page===page);if(first)selected=first.id;render()}
function pickMode(k){picker=picker===k?'':k;$('sample').setAttribute('aria-pressed',String(picker==='color'));$('group').setAttribute('aria-pressed',String(picker==='reference-group'));if(picker)msg('请点照片中有细节、应该是灰白的地方。'+(picker==='reference-group'?'仅用于同灯光的当前工作台照片。':''))}
$('editPhoto').onclick=e=>{
 if(!picker||!current())return;const r=e.currentTarget.getBoundingClientRect(),p=picker;
 if(p==='reference-group'&&!window.confirm('把这张的参考色偏用于本作业内尚未手调的照片？只适合同一光线。'))return;
 pickMode(p);action(p,{id:selected,reference:true,x:(e.clientX-r.left)/r.width,y:(e.clientY-r.top)/r.height},'校色参数已保存');
};
$('editTab').onclick=()=>tabs('edit');$('layoutTab').onclick=()=>tabs('layout');
$('auto').onclick=()=>{if(state)action('auto',{enabled:!state.auto},'自动校色开关已记住')};
$('proBatch').onclick=async()=>{if(busy)return;busy=true;try{msg('正在进行 PhotoCraft 专业批量校色，跳过已手调或锁定的照片…');const currentCount=state?.items.filter(a=>a.adjust.photoCraft).length||0;const s=await invoke('pro-batch');msg('专业校色已应用 '+Math.max(0,s.items.filter(a=>a.adjust.photoCraft).length-currentCount)+' 张；请复核带提示的照片。');}catch(e){msg(e.message,true)}finally{busy=false}};
$('undo').onclick=()=>action('undo');$('newJob').onclick=()=>{if(state?.items.length&&!confirm('清空当前工作台作业另开新单？不会改变原图或已导出的文件。'))return;action('new')};
$('assist').onclick=async()=>{
 if(!state)return;
 if(!state.assistant&&!confirm('允许同一台电脑上的已配置助手访问这个正在打开的工作台？可控制看图、修图和排版；导入新文件、保存到磁盘等需另行确认。'))return;
 action('assistant',{enabled:!state.assistant},'助手接口权限已更新');
};
$('prev').onclick=()=>shift(-1);$('next').onclick=()=>shift(1);$('compare').onclick=beforeAfter;
$('sample').onclick=()=>pickMode('color');$('group').onclick=()=>pickMode('reference-group');
$('manualAuto').onclick=()=>{if(current())action('color',{id:selected})};
$('proColor').onclick=()=>{const a=current();if(a){msg('正在运行 PhotoCraft 专业校色…');return action('pro-color',{id:a.id,enabled:!a.adjust.photoCraft},'专业校色已更新，可按 5 对比原色。');}};
document.querySelectorAll('[data-step]').forEach(b=>b.onclick=()=>{const [ch,d]=b.dataset.step.split(':');localStep(ch,+d)});
for(const k of ['exp','contrast','curve','straight'])$(k).onchange=()=>{if(current())action('tone',{id:selected,mode:k,value:Number($(k).value)})};
$('rotate').onclick=()=>{if(current())action('tone',{id:selected,mode:'rotate'})};
$('resetTone').onclick=()=>{if(current())action('tone',{id:selected,mode:'reset-tone'})};
document.addEventListener('keydown',e=>{
 if(mode!=='edit'||!current()||e.altKey||e.ctrlKey||e.metaKey||document.querySelector('dialog[open]')||e.target.closest?.('input,select,textarea,[contenteditable]'))return;
 const steps={Numpad7:['y',-1],Numpad9:['y',1],Numpad4:['m',-1],Numpad6:['m',1],Numpad1:['c',-1],Numpad3:['c',1],NumpadSubtract:['d',-1],NumpadAdd:['d',1]};
 if(/^Numpad[1-9]$/.test(e.code)&&!e.getModifierState('NumLock')&&!/^\d$/.test(e.key))return;
 if(steps[e.code]){const [c,d]=steps[e.code];e.preventDefault();if(!e.repeat)localStep(c,e.shiftKey?d*5:d);}
 else if(e.code==='Numpad8'||e.code==='Numpad2'){e.preventDefault();shift(e.code==='Numpad8'?-1:1);}
 else if(e.code==='Numpad5'&&!e.repeat){e.preventDefault();beforeAfter();}
});
$('pagePrev').onclick=()=>paperPage(-1);$('pageNext').onclick=()=>paperPage(1);
$('reflow').onclick=()=>{if(confirm('重新安排没有锁定的出片格？锁住的格子不动。'))action('reflow')};
$('printPreview').onclick=()=>renderPaper(true);
$('gridGuide').onchange=()=>action('guides',{mode:'grid',enabled:$('gridGuide').checked},'网格显示已更新');
$('snapGuide').onchange=()=>action('guides',{mode:'snap',enabled:$('snapGuide').checked},'拖动吸附已更新');
let proofAbort,proofURL;
function showProof(){
 proofAbort?.abort();const controller=new AbortController();proofAbort=controller;
 const x=+$('proofX').value/100,y=+$('proofY').value/100;
 $('proofInfo').textContent='正在生成成品像素…';$('proofPhoto').hidden=true;
 fetch(sq('studio/proof',{p:page,v:state.revision,x,y}),{signal:controller.signal}).then(async r=>{
  if(!r.ok)throw Error((await r.text()).trim());
  const blob=await r.blob();if(controller.signal.aborted)return;
  if(proofURL)URL.revokeObjectURL(proofURL);
  proofURL=URL.createObjectURL(blob);$('proofPhoto').src=proofURL;$('proofPhoto').hidden=false;
  const [left,top,w,h]=r.headers.get('X-Zhuiguang-Region').split(',');
  const warnings=+r.headers.get('X-Zhuiguang-Review');
  $('proofInfo').textContent=w+' × '+h+' 像素 · '+state.dpi+' DPI · 从 '+left+', '+top+' 开始'+(warnings?' · 有裁切风险':'');
 }).catch(e=>{if(!controller.signal.aborted)$('proofInfo').textContent=e.message});
}
$('proofOpen').onclick=()=>{
 if(!state.pageCount)return;
 $('proofMap').src=sq('studio/page',{p:page,v:state.revision});
 const a=current(),r=a?.page===page?a.rect:null;
 $('proofX').value=r?Math.round((r.X+r.W/2)/state.PaperW*100):50;
 $('proofY').value=r?Math.round((r.Y+r.H/2)/state.PaperH*100):50;
 $('proofDialog').showModal();showProof();
};
$('proofMap').onclick=e=>{
 e.preventDefault();const b=e.currentTarget.getBoundingClientRect();
 if(e.detail===0){$('proofX').value=50;$('proofY').value=50;}
 else {$('proofX').value=Math.round(100*(e.clientX-b.left)/b.width);$('proofY').value=Math.round(100*(e.clientY-b.top)/b.height);}
 showProof();
};
for(const id of ['proofX','proofY'])$(id).onchange=showProof;
$('proofOne').onchange=()=>$('proofStage').classList.toggle('fit',!$('proofOne').checked);
$('proofDialog').onclose=()=>{proofAbort?.abort();if(proofURL)URL.revokeObjectURL(proofURL);proofURL=undefined;$('proofPhoto').hidden=true};
function packageRow(w,h,count){
 const row=node('div');row.className='package-row';
 for(const [title,val,step] of [['宽（英寸）',w,'any'],['高（英寸）',h,'any'],['份数',count,'1']]){
  const label=node('label',title),input=node('input');input.type='number';input.step=step;input.min=step==='1'?'1':'.04';if(step==='1')input.max='100';
  input.required=true;input.value=val;label.append(input);row.append(label);
 }
 const remove=node('button','移除');remove.type='button';remove.onclick=()=>{if($('packageRows').childElementCount>1)row.remove()};row.append(remove);
 $('packageRows').append(row);
}
function packagePreset(){
 $('packageRows').replaceChildren();
 const rows={common:[[4,6,2],[5,7,1]],mixed:[[3.5,5,1],[4,6,1],[5,7,1]],custom:[[4,6,1]]};
 rows[$('packagePreset').value].forEach(r=>packageRow(...r));
}
$('packageOpen').onclick=()=>{packagePreset();$('packageDialog').showModal()};
$('packagePreset').onchange=packagePreset;
$('packageMore').onclick=()=>{if($('packageRows').childElementCount<12)packageRow(4,6,1)};
$('packageForm').onsubmit=async e=>{
 e.preventDefault();const a=current();if(!a)return;
 const sizes=[...$('packageRows').children].map(row=>{const [w,h,count]=[...row.querySelectorAll('input')].map(i=>+i.value);return {w:w*25.4,h:h*25.4,count};});
 try{await invoke('size-package',{id:a.id,sizes});$('packageDialog').close();pick(a.id);msg('套装已应用：'+sizes.reduce((n,r)=>n+r.count,0)+' 份。');}
 catch(e){let out=$('packageError');if(!out){out=node('p');out.id='packageError';out.setAttribute('role','alert');$('packageForm').append(out)}out.textContent=e.message;}
};
$('packageDialog').onclose=()=> $('packageError')?.remove();

$('unit').onchange=()=>render();
for(const id of ['paperPreset','tilePreset']){
 const sel=$(id);sel.add(new Option('自定义',''));preset.forEach((p,i)=>sel.add(new Option(p[0],String(i))));
 sel.onchange=()=>{if(sel.value==='')return;const p=preset[+sel.value];const a=id==='paperPreset'?['pw','ph']:['tw','th'];$(a[0]).value=f(p[1]);$(a[1]).value=f(p[2]);};
}
$('setPaper').onclick=()=>action('paper',{w:n('pw'),h:n('ph'),margin:n('margin'),gap:n('gap'),dpi:Number($('dpi').value)});
$('setSize').onclick=()=>{if(current())action('size',{id:selected,w:n('tw'),h:n('th')})};
$('sizeTurn').onclick=()=>{const x=$('tw').value;$('tw').value=$('th').value;$('th').value=x;};
$('crop').onchange=()=>{if(current())action('crop',{id:selected,mode:$('crop').value,dx:0,dy:0})};
$('cropZoom').onchange=()=>{const a=current();if(a)action('crop',{id:a.id,mode:'manual',dx:a.DX,dy:a.DY,value:Number($('cropZoom').value)})};
$('resetCrop').onclick=()=>{if(current())action('crop',{id:selected,mode:'fit',dx:0,dy:0},'已恢复完整画面')};
$('lockTile').onclick=()=>{if(current())action('lock',{id:selected,enabled:!current().locked})};
$('duplicate').onclick=()=>{if(current())action('copies',{id:selected,copies:Number($('copies').value)})};
$('cropStage').onpointerdown=e=>{
 if(!current()||current().locked||e.button!==0)return;
 const t=e.currentTarget;pivot(e,t);
};
function pivot(e,t){
 const a=current(),b=t.getBoundingClientRect(),x=e.clientX,y=e.clientY;
 t.setPointerCapture(e.pointerId);let dx=a.DX,dy=a.DY;
 t.onpointermove=o=>{dx=Math.max(-.5,Math.min(.5,a.DX+(o.clientX-x)/b.width));dy=Math.max(-.5,Math.min(.5,a.DY+(o.clientY-y)/b.height));$('cropPhoto').style.objectFit='cover';$('cropPhoto').style.objectPosition=((.5+dx)*100)+'% '+((.5+dy)*100)+'%'};
 t.onpointerup=()=>{t.onpointerup=null;t.onpointermove=null;action('crop',{id:a.id,mode:'manual',dx,dy,value:current()?.zoom||1});};
}
async function openFileChooser(target=''){
 replaceID=target;
 if(!init)init=await get('start').catch(()=>null);
 $('dir').value=$('dir').value||init?.home||'';
 $('paths').value='';$('paths').rows=target?2:4;
 $('addHeading').textContent=target?'替换当前出片格 · 保留位置和尺寸':'添加本机照片';
 $('addSubmit').textContent=target?'原位替换':'添加选中照片';
 if(!$('addDialog').open)$('addDialog').showModal();
 await browse();
}
$('add').onclick=()=>openFileChooser();
$('replaceTile').onclick=()=>{const a=current();if(a&&!a.locked)return openFileChooser(a.id);};

async function browse(){
 try{const dir=await get('list',{p:$('dir').value.trim()});const f=document.createDocumentFragment();
 if(dir.parent){const up=node('button','↑ 上一级');up.type='button';up.onclick=()=>{$('dir').value=dir.parent;browse()};f.append(up)}
 for(const d of dir.dirs){const b=node('button','📁 '+d.name);b.type='button';b.onclick=()=>{$('dir').value=d.path;browse()};f.append(b)}
 for(const p of dir.photos.slice(0,2000)){const l=node('label');const c=node('input');c.type=replaceID?'radio':'checkbox';c.name='studio-incoming';c.value=p.path;l.append(c,document.createTextNode(' '+p.name));f.append(l)}
 $('filerows').replaceChildren(f);
 }catch(e){msg(e.message,true)}
}
$('browse').onclick=browse;
$('addForm').onsubmit=async e=>{
 e.preventDefault();if(busy)return;busy=true;
 const paths=[...new Set([...$('filerows').querySelectorAll(':checked')].map(x=>x.value).concat($('paths').value.split(/\r?\n/).map(x=>x.trim()).filter(Boolean)))];
 if(!paths.length){busy=false;return}
 const id=replaceID;
 if(id&&paths.length!==1){msg('原位换图一次只能选一张。',true);busy=false;return}
 msg(id?'正在检查替换照片的裁切…':'正在分析选中的照片…');
 try{
  await invoke(id?'replace':'add',id?{id,paths}:{paths});$('paths').value='';$('addDialog').close();
  if(!id)tabs(paths.length>1?'layout':'edit');else pick(id);
  msg(id?'已原位换图，位置和尺寸不变。':'已添加照片。');
 }catch(e){msg(e.message,true)}finally{busy=false}
};
$('export').onclick=async()=>{if(!init)init=await get('start').catch(()=>null);$('exportDir').value=$('exportDir').value||init?.home||'';$('exportDialog').showModal()};
$('exportForm').onsubmit=async e=>{
 e.preventDefault();if(busy)return;busy=true;$('receipt').textContent='正在生成全尺寸合成图…';
 try{const a=await invoke('export',{dir:$('exportDir').value.trim(),name:$('exportName').value.trim(),format:$('format').value,page:$('current').checked?page+1:0});
  $('receipt').textContent=[...a.files.map(x=>'已保存 '+x),...a.failed.map(x=>'未保存 '+x)].join('\n');
  msg('导出完成：成功 '+a.files.length+' 页，未保存 '+a.failed.length+' 页。',a.failed.length>0);
 }catch(e){$('receipt').textContent=e.message;msg(e.message,true)}finally{busy=false}
};

async function libraryView(){
 const a=await get('studio/library');for(const [id,items] of [['recentJobs',a.Jobs],['recentTemplates',a.Templates]]){
  const select=$(id);select.replaceChildren(new Option('请选择',''));for(const n of items)select.add(new Option(n,n));
 }
}
$('archives').onclick=()=>{libraryView().then(()=>{$('archiveName').value=state.Name==='追光出片'?'':state.Name;$('archiveDialog').showModal()}).catch(e=>msg(e.message,true))};
for(const [id,op,sel] of [['saveJob','job-save','recentJobs'],['saveTemplate','template-save','recentTemplates']]){
 $(id).onclick=async()=>{const name=$('archiveName').value.trim();if(!name)return msg('请先输入名称。',true);
 if([...$(sel).options].some(a=>a.value===name)&&!confirm('更新同名保存项？原照片不会改。'))return;
 if(await action(op,{name},'已保存 '+name))await libraryView();
 };
}
$('relinkRun').onclick=async()=>{
 const dir=$('relinkDir').value.trim();if(!dir){$('relinkNote').textContent='请输入移动后的本机目录。';return;}
 $('relinkRun').disabled=true;$('relinkNote').textContent='正在核对文件…';
 try{const v=await invoke('relink',{dir});$('relinkNote').textContent=v.notice;msg(v.notice);renderPaper(true)}
 catch(e){$('relinkNote').textContent=e.message}
 finally{$('relinkRun').disabled=false}
};
$('loadJob').onclick=async()=>{const name=$('recentJobs').value;if(!name)return;if(await action('job-load',{name},'已打开 '+name))$('archiveDialog').close()};
$('loadTemplate').onclick=async()=>{const name=$('recentTemplates').value;if(!name||!confirm('套用模板会调整当前出片格位置。继续？'))return;if(await action('template-load',{name},'已套用 '+name)){$('archiveDialog').close();tabs('layout');}};
document.querySelectorAll('[data-close]').forEach(b=>b.onclick=()=>$(b.dataset.close).close());
bridge.onmessage=({data})=>{if(data.error)msg(data.error,true);if(data.refresh){if(data.mode)tabs(data.mode);refresh().catch(e=>msg(e.message,true))}};
window.addEventListener('focus',()=>refresh().catch(()=>{}));window.addEventListener('resize',()=>{if(mode==='layout')renderPaper()});
window.zhuiguangStudioUI=async function(op,a,preview){
 const snapshot=()=>({app:'studio',revision:state?.revision,selected,page:page+1,tab:mode,compare:avant,unit:$('unit').value,photo:current()?.name,status:$('status').textContent,instructions:{'select-photo':'作业中的照片 id','paper-page':'1 起','studio-tab':'edit / layout','compare':'true=原色','preview':'original / adjusted / page / {kind:proof,x:0..1,y:0..1}'}});
 if(op==='state'){await refresh();return snapshot()}
 if(op==='select-photo'&&state?.items.some(x=>x.id===a))pick(a);
 else if(op==='paper-page'&&Number.isInteger(a)&&a>=1&&a<=state?.pageCount){page=a-1;const f=state.items.find(x=>x.page===page);if(f)pick(f.id,false);render();}
 else if(op==='studio-tab'&&['edit','layout'].includes(a))tabs(a);
 else if(op==='compare'&&typeof a==='boolean'){if(a!==avant)beforeAfter();}
 else if(op==='preview'){if(a?.kind==='proof')return preview(sq('studio/proof',{p:page,v:state.revision,x:a.x,y:a.y,compact:1}));return preview(a==='page'?sq('studio/page',{p:page}):current()?photoURL(current(),a==='original'):'');}
 else throw Error('此修图窗口指令或参数错误。');
 return snapshot();
};
tabs(mode);refresh().then(()=>msg('工作台已就绪。')).catch(e=>msg(e.message,true));
})();
