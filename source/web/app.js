/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
'use strict';
const $=x=>document.getElementById(x);
function el(t,c,s){const n=document.createElement(t);if(c)n.className=c;if(s!==undefined)n.textContent=s;return n}
const pathParts=p=>p.split(/[\\/]/).filter(Boolean);
const coll=new Intl.Collator('zh-CN',{numeric:true,sensitivity:'base'});
const sizeText=n=>!n?'':n<1024?n+' B':n<1048576?(n/1024).toFixed(1)+' KB':(n/1048576).toFixed(1)+' MB';
const fmt=t=>t?new Date(t).toLocaleString('zh-CN',{hour12:false}):'';
const type=f=>f.kind==='folder'?'文件夹':(f.ext||'').slice(1).toUpperCase();
const icon=d=>el('span',d?'icon disk':'icon');
const url=(k,args={})=>'api/'+k+'?'+new URLSearchParams(args);
const img=(f,s=0,mode='')=>url('image',{p:f.path,s,mode});
async function get(k,args){const a=await fetch(url(k,args));if(!a.ok)throw Error((await a.text()).trim());return a.json()}
const st={home:'',codec:false,list:null,active:null,picked:new Set,anchor:null,dirs:new Map,wide:new Set(['','quick']),hist:[],idx:-1,filtered:[],scroll:new Map,rev:false,viewMode:'thumbs',ticket:0,thumb:142,display:[],cols:1,pitch:26,virt:'',frame:0};
const v={f:null,query:'',id:0,w:0,h:0,x:0,y:0,z:1,angle:0,mode:'fit',ready:false,drag:null,lastWheel:0,lock:false,read:null,objectURL:null};
let stopThumbs=()=>{},previewID=0,previewTimer;
function select(f,scroll=false,keep=false){
 if(!keep){st.picked=new Set(f?[f.path]:[]);st.anchor=f?.path||null}
 st.active=f||null;
 $('selected').textContent=st.picked.size>1?'已选 '+st.picked.size+' 项':f?.name||'';
 if(f&&scroll)keepVisible(f.path);
 for(const row of $('items').querySelectorAll('.tile')){
  const yes=st.picked.has(row.dataset.path);row.classList.toggle('sel',yes);row.setAttribute('aria-selected',String(yes));if(row.dataset.path===f?.path&&scroll)row.scrollIntoView({block:'nearest'});
 }
 previewSelection(f);
}
function previewSelection(f){
 const seq=++previewID, p=$('preview'), e=$('empty');
 clearTimeout(previewTimer);
 p.onload=p.onerror=null;p.hidden=true;e.hidden=false;p.removeAttribute('src');
 $('info').textContent=f?f.name+'\n'+type(f)+(f.size?' · '+sizeText(f.size):''):'';
 if(!f||f.kind==='folder'){e.textContent=f?'双击打开放文件的目录':'选一张照片';return}
 if(!$('viewer').hidden||$('main').classList.contains('no-preview')){e.textContent='';return}
 e.textContent='正在读取…';
 p.onload=()=>{if(previewID!==seq)return;p.hidden=false;e.hidden=true;if(f.kind==='raw')$('info').append(' · RAW 内嵌预览')};
 p.onerror=()=>{if(previewID!==seq)return;e.textContent=f.kind==='raw'?'没有可读的 RAW 预览':'这张图没有可读预览'};
 // Let a double-click reach the main viewer before queuing another resize.
 p.fetchPriority='low';
 previewTimer=setTimeout(()=>{if(previewID===seq&&$('viewer').hidden)p.src=img(f,480)},120);
}
function groupPick(f,e){
 if(e.shiftKey&&st.anchor){
  const a=st.display.findIndex(x=>x.path===st.anchor), b=st.display.indexOf(f);
  if(a>=0&&b>=0){const range=st.display.slice(Math.min(a,b),Math.max(a,b)+1).map(x=>x.path);st.picked=new Set(e.ctrlKey||e.metaKey?[...st.picked,...range]:range);select(f,false,true);return}
 }
 if(e.ctrlKey||e.metaKey){
  if(st.picked.has(f.path))st.picked.delete(f.path);else st.picked.add(f.path);
  st.anchor=f.path;select(st.picked.has(f.path)?f:st.display.find(x=>st.picked.has(x.path)),false,true);return;
 }
 select(f);
}
function pickAll(scope){
 if(!st.list)return;
 let selectFrom=scope==='files'?st.filtered:st.display;
 if(scope==='inverse')selectFrom=selectFrom.filter(x=>!st.picked.has(x.path));
 if(scope==='none')selectFrom=[];
 st.picked=new Set(selectFrom.map(x=>x.path));st.anchor=selectFrom[0]?.path||null;
 select(selectFrom.find(x=>x.path===st.active?.path)||selectFrom[0],false,true);
}
async function openNetwork(){
 try{
  const response=await fetch('api/navigation/network',{method:'POST'});
  if(!response.ok)throw Error((await response.text()).trim());
  $('status').textContent='已请求 Windows 资源管理器打开网络位置';
 }catch(e){$('status').textContent=e.message}
}
function tree(){
 const a=$('tree'), y=a.scrollTop;a.replaceChildren();
 const places=(st.navigation||[]).filter(f=>f.kind==='folder');
 const quick=['桌面','下载','文档','图片'].map(name=>places.find(f=>f.name===name)).filter(Boolean);
 function row(f,depth,section='',children){
  if(depth>22)return;
  const key=section?section+':'+f.path:f.path;
  const on=st.wide.has(key), n=el('div','row'+(st.list?.path===f.path?' sel':''));
  if(section)n.dataset.section=section;
  n.style.paddingInlineStart=depth*13+'px';
  const x=el('button','tw',on?'▾':'▸');x.setAttribute('aria-label',(on?'折叠 ':'展开 ')+f.name);
  x.onclick=async()=>{
   if(st.wide.delete(key)){tree();return}
   try{if(!st.dirs.has(f.path))st.dirs.set(f.path,(await get('list',{p:f.path})).dirs);st.wide.add(key);tree()}catch(e){$('status').textContent=e.message}
  };
  const b=el('button','branch');b.append(icon(!section&&depth<=1),document.createTextNode(f.name));b.title=f.path||'此电脑';b.onclick=()=>openDir(f.path);b.oncontextmenu=e=>{e.preventDefault();openContext(e,[cmd('打开文件夹','',()=>openDir(f.path)),newFolderItem(f.path),pasteItem(f.path,'在这里粘贴…'),cmd('属性…','',()=>properties(f))])};
  n.append(x,b);a.append(n);
  if(on){
   if(children)children();
   for(const d of st.dirs.get(f.path)||[])row(d,depth+1,section);
  }
 }
 function actionRow(label,title,action,toggle){
  const n=el('div','row'), x=toggle?el('button','tw',toggle.on?'▾':'▸'):el('span','tw'), b=el('button','branch');
  if(toggle){x.setAttribute('aria-label',(toggle.on?'折叠 ':'展开 ')+label);x.onclick=action}
  else x.setAttribute('aria-hidden','true');
  b.append(icon(!toggle),document.createTextNode(label));b.title=title;b.onclick=action;
  n.append(x,b);a.append(n);
 }
 if(quick.length){
  const expanded=st.wide.has('quick');
  actionRow('快速访问','常用文件夹',()=>{if(!st.wide.delete('quick'))st.wide.add('quick');tree()},{on:expanded});
  if(expanded)for(const f of quick)row(f,1,'quick');
 }
 row({name:'此电脑',path:''},0,'',()=>{
  for(const f of places)row(f,1,'computer');
 });
 for(const f of st.navigation||[])if(f.kind==='network')actionRow(f.name,'在 Windows 资源管理器中打开网络位置',openNetwork);
 a.scrollTop=y;
}
async function reveal(path,ticket){
 let p=[''];
 if(path){
  const a=pathParts(path), win=/^[a-z]:/i.test(path);
  if(!win)p.push('/');
  for(let i=1;i<=a.length;i++)p.push(win?a.slice(0,i).join('\\')+(i===1?'\\':''):'/'+a.slice(0,i).join('/'));
 }
 for(const one of p){if(ticket!==st.ticket)return;st.wide.add(one);if(!st.dirs.has(one))try{st.dirs.set(one,(await get('list',{p:one})).dirs)}catch(_){}}
 if(ticket===st.ticket)tree();
}
async function openDir(path,how='new',file=''){
 const t=++st.ticket;$('status').textContent='读取文件夹…';
 try{
  const dirs=await get('list',{p:path});if(t!==st.ticket)return false;
  const prev=st.list?.path;
  if(prev!==undefined)st.scroll.set(prev,$('browser').scrollTop);
  if(prev!==dirs.path){reviewPicks=false;reviewSearch='';$('search').value='';st.active=null;st.picked.clear();st.anchor=null}
  if(how==='new'&&(prev!==dirs.path||st.idx<0)){st.hist.splice(st.idx+1);st.hist.push(dirs.path);st.idx=st.hist.length-1}
  await recheckPicks(dirs,t);if(t!==st.ticket)return false;
  st.list=dirs;st.dirs.set(dirs.path,dirs.dirs);
  $('back').disabled=st.idx<=0;$('forward').disabled=st.idx>=st.hist.length-1;$('up').disabled=dirs.path==='';
  $('path').value=dirs.path;$('title').textContent=dirs.path?pathParts(dirs.path).at(-1)||dirs.path:'此电脑';$('title').title=dirs.path;
  draw();paintPicks();if(st.active)select(st.active,false,true);tree();reveal(dirs.path,t);$('browser').scrollTop=st.scroll.get(dirs.path)||0;paintWindow(true);
  if(file){const f=st.filtered.find(f=>f.path.toLowerCase()===file.toLowerCase());if(f)view(f)}
  return true;
 }catch(e){if(t===st.ticket)$('status').textContent=e.message;return false}
}
async function travel(d){const old=st.idx, i=old+d;if(i>=0&&i<st.hist.length){st.idx=i;if(!await openDir(st.hist[i],'history'))st.idx=old}}
function draw(){
 if(!st.list)return;
 const browser=$('browser');
 const val=$('search').value.trim().toLowerCase(), sort=$('sort').value;
 let cmp=(a,b)=>{
  const r=sort==='mod'||sort==='size'?(a[sort]||0)-(b[sort]||0):sort==='ext'?coll.compare(a.ext||'',b.ext||''):0;
  return (st.rev?-1:1)*(r||coll.compare(a.name,b.name)||(a.name<b.name?-1:a.name>b.name?1:0));
 };
 const filter=x=>x.name.toLowerCase().includes(val);
 const marks=reviewPicks?currentPicks():null;
 const dirs=reviewPicks?[]:st.list.dirs.filter(filter).sort(cmp);
 st.filtered=st.list.photos.filter(f=>(!reviewPicks||marks?.has(f.path))&&filter(f)).sort(cmp);
 st.display=dirs.concat(st.filtered);
 browser.dataset.mode=st.viewMode;
 browser.classList.toggle('details',st.viewMode==='details');
 const cols=$('columns');cols.replaceChildren();cols.hidden=st.viewMode!=='details'||!st.display.length;
 if(!cols.hidden){for(const n of ['名称','格式','修改时间','大小'])cols.append(el('span',n==='修改时间'?'date':'',n))}
 $('notice').hidden=!!st.display.length;$('notice').textContent=val?'没有匹配的文件':reviewPicks?'已选照片为空，点“返回全部”继续选。':'没有可显示的图片或文件夹';
 const stale=stalePickCount();
 $('status').textContent=(reviewPicks?'已选照片 · '+st.filtered.length+' 张 · 不改原图':dirs.length+' 个文件夹 · '+st.filtered.length+' 张图片')+(stale?' · '+stale+' 张旧选片需重选':'');
 const visible=new Set(st.display.map(o=>o.path));
 for(const path of st.picked)if(!visible.has(path))st.picked.delete(path);
 if(st.active&&!visible.has(st.active.path))select(st.display.find(x=>st.picked.has(x.path)),false,true);
 if(st.anchor&&!visible.has(st.anchor))st.anchor=null;
 if(st.display.length<st.cols||val)browser.scrollTop=0;
 paintWindow(true);
}
function layout(){
 const b=$('browser'), list=$('items');
 const width=list.clientWidth||Math.max(140,(b.clientWidth||880)-20);
 const mode=st.viewMode, line=mode==='details'||mode==='list';
 const tile=mode==='large-icons'?114:mode==='small-icons'?138:st.thumb;
 const cols=line?1:Math.max(1,Math.floor((width+8)/(tile+8)));
 const row=line?26:mode==='large-icons'?70:mode==='small-icons'?28:Math.ceil(tile*.74)+33+(mode==='described'?20:0);
 return {cols,pitch:row+(line?0:8),row,tile};
}
function keepVisible(path){
 const i=st.display.findIndex(q=>q.path===path); if(i<0)return;
 const b=$('browser'), top=Math.floor(i/st.cols)*st.pitch, h=b.clientHeight||660;
 if(top<b.scrollTop+8||top+st.pitch>b.scrollTop+h-18){
   b.scrollTop=Math.max(0,top-Math.max(0,h-st.pitch)/2);paintWindow(true);
 }
}
function observeThumbnails(browser){
 const limit=2, read=new AbortController(), pending=[], blobs=new Set();
 let active=0;
 function drain(){
  while(active<limit&&pending.length&&!read.signal.aborted){
   const i=pending.shift();
   if(!i.isConnected)continue;
   active++;
   fetch(i.dataset.src,{signal:read.signal,priority:'low'})
    .then(r=>{if(!r.ok)throw Error('thumbnail unavailable');return r.blob()})
    .then(blob=>{
     if(!read.signal.aborted&&i.isConnected){
      const src=URL.createObjectURL(blob);blobs.add(src);i.src=src;
     }
    }).catch(()=>{if(!read.signal.aborted&&i.isConnected)i.onerror?.()})
    .finally(()=>{active--;drain()});
  }
 }
 const io=new IntersectionObserver(es=>{
  for(const e of es)if(e.isIntersecting){io.unobserve(e.target);pending.push(e.target)}
  drain();
 },{root:browser,rootMargin:'110px'});
 stopThumbs=()=>{io.disconnect();read.abort();pending.length=0;for(const src of blobs)URL.revokeObjectURL(src);blobs.clear()};
 return io;
}
function paintWindow(force=false){
 const list=$('items'), browser=$('browser');
 const {cols,pitch,row,tile}=layout();
 const mode=st.viewMode, withPhoto=mode==='thumbs'||mode==='described'||mode==='details';
 st.cols=cols;st.pitch=pitch;
 const total=Math.ceil(st.display.length/cols);
 const height=browser.clientHeight||660;
 const y=Math.max(0,Math.min(browser.scrollTop,total*pitch));
 const first=Math.max(0,Math.min(total-1,Math.floor(y/pitch))-4);
 const last=Math.min(total,Math.ceil((y+height)/pitch)+5);
 const range=[first,last,cols,pitch].join('/');
 if(!force&&range===st.virt)return;
 st.virt=range;
 stopThumbs();
 const local=$('viewer').hidden?observeThumbnails(browser):null;
 if(!local)stopThumbs=()=>{};
 list.replaceChildren();
 list.style.setProperty('--cols',cols);list.style.setProperty('--row',row+'px');list.style.setProperty('--tile',tile+'px');
 list.style.paddingBlockStart=(first*pitch)+'px';list.style.paddingBlockEnd=(Math.max(0,total-last)*pitch)+'px';
 const nodes=document.createDocumentFragment();
 for(const f of st.display.slice(first*cols,last*cols)){
  const on=st.picked.has(f.path);
  const a=el('div',on?'tile sel':'tile');a.dataset.path=f.path;a.title=f.name;a.setAttribute('role','option');a.setAttribute('aria-label',f.name);a.setAttribute('aria-selected',String(on));a.tabIndex=-1;
  const thumb=el('div','thumb');
  if(f.kind==='folder')thumb.append(icon(st.list.path===''));
  else if(withPhoto){
   const i=el('img');i.alt='';i.decoding='async';i.dataset.src=img(f,Math.ceil(st.thumb*1.25/32)*32);
   i.onerror=()=>{i.hidden=true;if(!thumb.querySelector('small'))thumb.append(el('small','',f.kind==='extra'?'打开看详情':'无预览'))};
   thumb.append(i);if(f.kind!=='photo')thumb.append(el('b','',f.kind==='raw'?'RAW':type(f)));local?.observe(i);
  } else thumb.append(el('span','file-icon',type(f)));
  if(currentPicks()?.has(f.path)){thumb.append(el('b','pick-check','✓'));a.title+=' · 已入选'}
  a.append(thumb,el('div','filename',f.name),el('span','extra',type(f)),el('span','extra date',fmt(f.mod)),el('span','extra',sizeText(f.size)));
  if(mode==='described')a.append(el('div','summary',[type(f),sizeText(f.size),fmt(f.mod)].filter(Boolean).join(' · ')));
  a.onclick=e=>{groupPick(f,e);browser.focus({preventScroll:true})};a.ondblclick=()=>activate(f);a.oncontextmenu=e=>{e.preventDefault();e.stopPropagation();if(!st.picked.has(f.path))select(f);openContext(e,fileActions(f))};
  nodes.append(a);
 }
 list.append(nodes);
}
$('browser').addEventListener('scroll',()=>{
 if(st.frame)return;
 st.frame=window.requestAnimationFrame(()=>{st.frame=0;paintWindow()});
},{passive:true});
function activate(f){if(f)f.kind==='folder'?openDir(f.path):view(f)}
function clearViewerImage(){
 v.read?.abort();v.read=null;
 $('big').removeAttribute('src');
 if(v.objectURL){URL.revokeObjectURL(v.objectURL);v.objectURL=null}
}
function view(f,query=''){
 v.f=f;v.query=query;v.ready=false;v.drag=null;$('canvas').classList.remove('drag');
 if(!v.lock){v.mode='fit';v.z=1}v.w=v.h=v.x=v.y=v.angle=0;
 $('viewer').hidden=false;stopThumbs();select(f,true);$('return').focus({preventScroll:true});
 $('name').textContent=f.name;paintPicks();
 const a=st.filtered.findIndex(x=>x.path===f.path);
 $('prev').disabled=a<=0;$('next').disabled=a>=st.filtered.length-1;
 const nativeRaw=f.kind==='raw'&&st.rawFull;
 const psd=['.psd','.psb','.psdt'].includes(f.ext);
 $('decode').hidden=psd||(!st.codec&&!nativeRaw)||f.kind==='photo';$('decode').textContent=query?'返回快速预览':nativeRaw?'RAW 原始显影':'PhotoCraft 渲染';
 $('type').textContent=type(f)+(psd?'':query==='raw-full'?' · RAW 传感器显影':query?' · PhotoCraft（部分机型仍是预览）':f.kind==='raw'?' · 相机内嵌预览':'');
 $('resolution').textContent=sizeText(f.size);$('zoom').textContent='';
 const i=$('big'), msg=$('loading'), id=++v.id;
 i.hidden=true;msg.hidden=false;msg.textContent=query==='raw-full'?'正在从 RAW 传感器数据显影…'+(f.ext==='.raf'?' 这类文件可能较慢，可以直接翻到下一张。':''):query?'PhotoCraft 正在读取…':'正在打开…';clearViewerImage();
 let source='';
 i.onload=()=>{if(id!==v.id)return;v.ready=true;v.w=i.naturalWidth;v.h=i.naturalHeight;
  if(psd)$('type').textContent=type(f)+(source==='preview'?' · 仅内嵌缩略图（未能读取原尺寸）':source==='photocraft'?' · PhotoCraft 渲染':source==='psd-merged'?' · 文件合成图（原尺寸）':source==='psd-layers'?' · 从图层重建':'');
  i.hidden=false;msg.hidden=true;$('resolution').textContent=v.w+' × '+v.h+' · '+sizeText(f.size);paint()};
 i.onerror=()=>{if(id!==v.id)return;msg.hidden=false;msg.textContent=query==='raw-full'?'RAW 显影失败，可切回快速预览。':query?'PhotoCraft 读取失败':f.kind==='raw'?'没有可读的 RAW 内嵌图。'+(st.codec?'可尝试 PhotoCraft 渲染。':''):f.kind==='extra'?'没有可读的缩览，或需要配置 PhotoCraft 解码器。':'图片不可读取。'};
 if(!psd&&query!=='raw-full'){i.fetchPriority='high';i.src=img(f,0,query);return}
 const read=new AbortController();v.read=read;
 fetch(img(f,0,query),{signal:read.signal}).then(async response=>{
  if(!response.ok){
   const message=(await response.text()).trim();
   if(id===v.id&&!read.signal.aborted&&message&&message.length<=160){
    msg.textContent=message;return;
   }
   throw Error('image request failed');
  }
  const blob=await response.blob();
  if(id!==v.id||read.signal.aborted)return;
  source=response.headers.get('X-Image-Source');
  v.objectURL=URL.createObjectURL(blob);i.src=v.objectURL;
 }).catch(()=>{if(id===v.id&&!read.signal.aborted)i.onerror()})
 .finally(()=>{if(v.read===read)v.read=null});
}
function jump(i){const f=st.filtered[i];if(f)view(f)}
function step(n){jump(st.filtered.findIndex(q=>q.path===v.f?.path)+n)}
function zoomKey(r){if(v.ready){v.z=Math.max(.02,Math.min(12,v.z*r));v.mode='manual';paint()}}
function quitView(){stopSlide();closeContext();v.id++;v.f=null;v.ready=false;clearViewerImage();$('viewer').hidden=true;paintPicks();paintWindow(true);previewSelection(st.active);if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});$('browser').focus({preventScroll:true})}
function fitRatio(axis){
 const p=$('canvas');const swap=v.angle%180!==0, w=(p.clientWidth-18)/(swap?v.h:v.w), h=(p.clientHeight-18)/(swap?v.w:v.h);
 return Math.max(.02,Math.min(1,axis==='width'?w:axis==='height'?h:Math.min(w,h)));
}
function paint(){
 if(!v.ready)return;
 if(['fit','width','height'].includes(v.mode))v.z=fitRatio(v.mode);
 const i=$('big');i.style.width=v.w+'px';i.style.height=v.h+'px';
 i.style.transform='translate(-50%,-50%) translate('+v.x+'px,'+v.y+'px) rotate('+v.angle+'deg) scale('+v.z+')';
 $('zoom').textContent=Math.round(v.z*100)+'%'+({fit:' · 适合窗口',width:' · 适合宽度',height:' · 适合高度'}[v.mode]||'')+(v.lock?' · 锁定':'');$('canvas').classList.toggle('zoomed',v.z>fitRatio()*1.01);
}
function focusSize(mode){v.mode=mode;v.z=1;v.x=v.y=0;paint()}
function rotate(a){v.angle=(v.angle+a)%360;paint()}
const zoomDialog=$('zoom-dialog');
function zoomCustom(){if(!v.ready)return;if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});$('zoom-value').value=String(Math.round(v.z*100));zoomDialog.showModal();$('zoom-value').select()}
function zoomLock(){v.lock=!v.lock;paint()}
$('zoom-form').onsubmit=e=>{e.preventDefault();const n=+$('zoom-value').value;if(n>=2&&n<=1200){v.mode='manual';v.z=n/100;v.x=v.y=0;paint();zoomDialog.close()}};
$('zoom-cancel').onclick=()=>zoomDialog.close();

function full(){if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});else $('viewer').requestFullscreen().catch(()=>{})}
$('return').onclick=quitView;$('prev').onclick=()=>step(-1);$('next').onclick=()=>step(1);
$('rot').onclick=()=>rotate(90);$('zoom-out').onclick=()=>zoomKey(.8);$('zoom-in').onclick=()=>zoomKey(1.25);$('fit').onclick=()=>focusSize('fit');$('actual').onclick=()=>focusSize('actual');$('fullscreen').onclick=full;$('decode').onclick=()=>v.f&&view(v.f,v.query?'':v.f.kind==='raw'&&st.rawFull?'raw-full':'decode');
const canvas=$('canvas');
canvas.addEventListener('wheel',e=>{
 if(e.shiftKey)return;
 if(!e.ctrlKey){e.preventDefault();const t=Date.now();if(e.deltaY&&t-v.lastWheel>160){v.lastWheel=t;step(e.deltaY>0?1:-1)}return}
 if(!v.ready)return;e.preventDefault();
 const a=canvas.getBoundingClientRect(), x=e.clientX-a.left-a.width/2, y=e.clientY-a.top-a.height/2;
 const z=Math.min(12,Math.max(.02,v.z*Math.exp(Math.max(-200,Math.min(200,-e.deltaY))*.0028))), k=z/v.z;
 v.x=x+k*(v.x-x);v.y=y+k*(v.y-y);v.z=z;v.mode='manual';paint();
},{passive:false});
canvas.onpointerdown=e=>{if(e.button===0&&v.ready&&v.z>fitRatio()*1.01){v.drag=[e.clientX,e.clientY,v.x,v.y];canvas.setPointerCapture(e.pointerId);canvas.classList.add('drag')}};
canvas.onpointermove=e=>{if(v.drag){v.x=v.drag[2]+e.clientX-v.drag[0];v.y=v.drag[3]+e.clientY-v.drag[1];paint()}};
canvas.onlostpointercapture=()=>{v.drag=null;canvas.classList.remove('drag')};canvas.ondblclick=quitView;canvas.onauxclick=e=>{if(e.button===1){e.preventDefault();full()}};
window.addEventListener('resize',()=>{paint();if(st.list)paintWindow(true)});document.addEventListener('fullscreenchange',paint);
$('pc').onclick=()=>openDir('');$('up').onclick=()=>st.list&&openDir(st.list.parent);$('home').onclick=()=>openDir(st.home);
$('back').onclick=()=>travel(-1);$('forward').onclick=()=>travel(1);$('refresh').onclick=()=>st.list&&openDir(st.list.path,'refresh');
$('go').onclick=()=>openDir($('path').value.trim().replace(/^"|"$/g,''));$('path').onkeydown=e=>{if(e.key==='Enter')$('go').click()};
$('search').oninput=draw;$('sort').onchange=draw;$('order').onclick=()=>{st.rev=!st.rev;$('order').textContent=st.rev?'↓':'↑';draw()};
const menu=$('mode-menu'), modeButtons=[...menu.querySelectorAll('[data-view-mode]')];
function style(mode){
 st.viewMode=mode;$('grid').setAttribute('aria-pressed',String(mode==='thumbs'));
 $('list').setAttribute('aria-pressed',String(mode==='details'));
 modeButtons.forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.viewMode===mode)));
 $('browser').scrollTop=0;draw();if(st.active)keepVisible(st.active.path);
}
$('grid').onclick=()=>style('thumbs');$('list').onclick=()=>style('details');
for(const b of modeButtons)b.onclick=()=>{style(b.dataset.viewMode);menu.open=false;$('browser').focus({preventScroll:true})};
document.addEventListener('click',e=>{if(menu.open&&!menu.contains(e.target))menu.open=false});
$('size').oninput=()=>{st.thumb=+$('size').value;paintWindow(true)};
$('quit').onclick=async()=>{try{const q=await fetch('api/quit',{method:'POST'});if(q.ok){$('status').textContent='已退出，可以关闭窗口';window.close()}}catch(_){}};
const dialog=$('batch-dialog'), batch={op:'',names:[],dir:'',plan:null,busy:false,serial:0,single:false};
const batchLabels={resize:'调整大小…',convert:'格式转换…',rename:'批量重命名…',copy:'复制到…',move:'移动到…',rotate:'旋转/翻转…'};
function selection(){return v.f?[v.f]:st.filtered.filter(f=>st.picked.has(f.path))}
function showBatch(op,single=false,clip=null,dest=''){
 const files=clip?.files||(single?[v.f||st.active].filter(f=>f&&f.kind!=='folder'):selection());
 if(!files.length||files.length>300){note('请选择 1 至 300 张图片，再执行此操作。');return}
 if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});
 closeContext();closeBars();
 batch.op=op;batch.names=files.map(x=>x.name);batch.dir=clip?.dir||st.list.path;batch.plan=null;batch.single=single;batch.clip=clip;
 ++batch.serial;$('batch-title').textContent=single?'重命名':batchLabels[op].replace('…','');
 $('batch-count').textContent='已选 '+files.length+' 张 · '+batch.dir;
 $('batch-destination').value=dest;
 $('batch-resize').hidden=op!=='resize';$('batch-rename').hidden=op!=='rename';
 $('batch-export').hidden=['rename','copy','move'].includes(op);$('batch-rotate').hidden=op!=='rotate';
 $('batch-transfer').hidden=!['copy','move'].includes(op);
 $('batch-transfer-note').textContent=op==='move'?'同名不覆盖。跨盘先复制并校验；若原件没能挪走，会单独标出来。':'逐个校验复制件，不改原图，不覆盖任何文件。';
 $('batch-format').querySelector('option[value=same]').disabled=op==='convert';
 $('batch-format').value=op==='convert'?'jpg':'same';$('batch-output').value={resize:'追光看图-调整大小',rotate:'追光看图-旋转翻转',convert:'追光看图-格式转换'}[op]||'';
 if(op==='rename'){
  $('batch-pattern').value=single?files[0].name.replace(/(\.xcf\.gz|\.[^.]+)$/i,''):'照片-###';
  $('batch-start').value='1';$('batch-case').value='';
 }
 syncSizing();batchReset();dialog.showModal();
 if(op==='rename')$('batch-pattern').select();
}
function syncSizing(){
 const percent=$('batch-use-percent').checked;
 $('batch-percent-row').hidden=!percent;$('batch-pixel-row').hidden=percent;
}
function batchReset(){
 ++batch.serial;batch.plan=null;$('batch-run').disabled=true;
 $('batch-rows').replaceChildren();$('batch-status').textContent='先预览，再执行。';
}
function batchParams(){
 const isPixels=$('batch-use-pixels').checked, isResize=batch.op==='resize';
 return {
  dir:batch.dir,names:batch.names,op:batch.op,pattern:$('batch-pattern').value,start:+$('batch-start').value,
  casing:$('batch-case').value,output:$('batch-output').value.trim(),format:$('batch-format').value,quality:+$('batch-quality').value,
  width:isResize&&isPixels?+$('batch-width').value:0,height:isResize&&isPixels?+$('batch-height').value:0,
  percent:isResize&&!isPixels?+$('batch-percent').value:0,exact:isResize&&isPixels&&!$('batch-keep').checked,
  destination:['copy','move'].includes(batch.op)?$('batch-destination').value.trim():'',
  transform:batch.op==='rotate'?$('batch-transform').value:''
 };
}
async function batchAPI(op,body){
 const res=await fetch('api/batch/'+op,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
 if(!res.ok){const e=Error((await res.text()).trim());e.status=res.status;throw e}
 return res.json();
}
function showRows(items){
 const frag=document.createDocumentFragment();
 for(const x of items){const row=el('tr');row.append(el('td','',x.from),el('td','',x.to),el('td',x.error?'failed':'',x.error||''));frag.append(row)}
 $('batch-rows').replaceChildren(frag);
}
$('batch-form').addEventListener('input',()=>{if(!batch.busy){syncSizing();batchReset()}});
$('batch-form').onsubmit=async e=>{
 e.preventDefault();if(batch.busy)return;
 const ticket=++batch.serial, params=batchParams();batch.plan=null;$('batch-run').disabled=true;
 $('batch-status').textContent='正在生成预览…';
 try{
  const p=await batchAPI('plan',params);if(ticket!==batch.serial||!dialog.open)return;
  showRows(p.items);batch.plan={params,token:p.token};$('batch-run').disabled=p.items.every(i=>i.error);
  $('batch-status').textContent=(batch.op==='rename'?'核对新旧名字后再执行。':'输出到：'+p.output)+(batch.op==='convert'?'。转换时不主动缩放。NEF 用原始显影，PNG／TIFF 为 16 位，JPG 为 8 位；无法解码会逐项提示，不用预览代替。':['resize','rotate'].includes(batch.op)?'。可识别的 DPI 和色彩配置按输出格式保留。':'');
 }catch(err){if(ticket===batch.serial){$('batch-status').textContent=err.message;$('batch-rows').replaceChildren()}}
};
$('batch-run').onclick=async()=>{
 if(!batch.plan||batch.busy)return;
 const {params,token}=batch.plan;batch.plan=null;batch.busy=true;
 const controls=Array.from($('batch-form').querySelectorAll('button,input,select'));
 const states=controls.map(x=>x.disabled);controls.forEach(x=>x.disabled=true);
 $('batch-status').textContent='正在处理，请勿关闭程序…';let r,err;
 try{r=await batchAPI('run',{...params,token})}catch(e){err=e}
 finally{batch.busy=false;controls.forEach((x,i)=>x.disabled=states[i]);$('batch-run').disabled=true}
 if(err){$('batch-status').textContent=err.message+'。请重新预览。';return}
 showRows(r.items);
 const failures=r.items.length-r.ok;
 $('batch-status').textContent='成功 '+r.ok+' 项'+(failures?'，未完成 '+failures+' 项':'')+(r.warning?'。'+r.warning:'')+(params.op==='rename'||!r.ok?'':'。输出：'+r.output);
 if(r.ok||r.warning){
  if(['rename','move'].includes(params.op)&&v.f)quitView();
  if(batch.clip&&r.ok&&params.op==='move'&&batch.clip===fileClipboard){
   const moved=new Set(r.items.filter(x=>!x.error).map(x=>x.from));
   fileClipboard.files=fileClipboard.files.filter(x=>!moved.has(x.name));
   if(!fileClipboard.files.length)fileClipboard=null;
  }
  const current=st.list?.path;
  if(current&&(current===params.dir||current===params.destination))await openDir(current,'refresh');
 }
};
$('batch-close').onclick=()=>{if(!batch.busy){++batch.serial;dialog.close()}};
dialog.addEventListener('cancel',e=>{if(batch.busy)e.preventDefault();else ++batch.serial});
function note(message,title='追光看图'){
 const d=$('text-dialog');if(d.open)return;
 if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});
 $('text-title').textContent=title;$('text-body').textContent=message;d.showModal();
}
function properties(f){
 if(!f){note('请先选一张图片或一个文件夹。','属性');return}
 const details=[f.name,f.path,type(f),sizeText(f.size),fmt(f.mod)];
 if(v.f?.path===f.path&&v.ready)details.push(v.w+' × '+v.h+' 像素');
 note(details.filter(Boolean).join('\n'),'属性');
}
const cmd=(label,keys,fn)=>({label,keys,fn});
const menuNodes=new Set([menu]);
function closeBars(except){for(const d of menuNodes)if(d!==except)d.open=false}
function buttons(target,items){
 for(const x of items){
  if(!x){target.append(el('hr'));continue}
  const b=el('button','menu-entry');b.type='button';b.setAttribute('aria-label',x.label);b.append(el('span','',x.label));
  if(x.keys){const k=el('kbd','',x.keys);k.dataset.defaultShortcut=x.keys; if(typeof hintFor==='function')k.textContent=hintFor(x.keys,target===context&&v.f?'view':'browse');b.append(k)}
  b.onclick=()=>{closeContext();closeBars();x.fn()};target.append(b);
 }
}
function appendMenu(target,label,items,before=null){
 const d=el('details','classic-menu');d.append(el('summary','',label));
 const box=el('div','mode-pop');buttons(box,items);d.append(box);
 target.insertBefore(d,before);menuNodes.add(d);return d;
}
let slide=0;
function stopSlide(){if(slide){clearInterval(slide);slide=0}}
function toggleSlide(){
 if(slide){stopSlide();return}
 if(!v.f){const f=selection()[0]||st.filtered[0];if(!f){note('这个文件夹还没有可播放的图片。');return}view(f)}
 slide=setInterval(()=>{const i=st.filtered.indexOf(v.f);jump(i>=st.filtered.length-1?0:i+1)},3200);
}
function panel(key){
 const host=$('main');
 host.classList.toggle({preview:'no-preview',nav:'no-navigation',toolbar:'no-toolbar',address:'no-address',status:'no-status'}[key]);paintWindow(true)
 if(key==='preview')previewSelection(st.active);
}
function sortAs(field,desc=null){
 if(field)$('sort').value=field;
 if(desc!==null)st.rev=desc;
 $('order').textContent=st.rev?'↓':'↑';draw();
}

const toggleViewFull=()=>{if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});else document.documentElement.requestFullscreen().catch(()=>{})};
const toolsItems=()=>[
 cmd('幻灯片…','Ctrl+S',toggleSlide),null,
 cmd(batchLabels.convert,'Ctrl+F',()=>showBatch('convert')),
 cmd(batchLabels.rotate,'Ctrl+J',()=>showBatch('rotate')),
 cmd(batchLabels.resize,'Ctrl+R',()=>showBatch('resize'))
];
const viewerMove=()=>[cmd('下一张图像','Page Down',()=>step(1)),cmd('上一张图像','Page Up',()=>step(-1)),
 cmd('第一张','Home',()=>jump(0)),cmd('最后一张','End',()=>jump(st.filtered.length-1))];
const zoomItems=()=>[cmd('放大','+',()=>zoomKey(1.25)),cmd('缩小','−',()=>zoomKey(.8)),null,
 cmd('完整大小','/',()=>focusSize('actual')),cmd('适合图像','*',()=>focusSize('fit')),
 cmd('适合宽度','Alt+→',()=>focusSize('width')),cmd('适合高度','Alt+↓',()=>focusSize('height')),cmd('锁定','Ctrl+Num /',zoomLock),null,cmd('缩放为…','Z',zoomCustom)];
const pickFolders=new Map(), pickDialog=$('pick-destination');
let pickMode=false, reviewPicks=false, reviewSearch='', dest=null, pickExport=null, destTicket=0, destBusy=false;
function currentPicks(){
 const saved=pickFolders.get(st.list?.path);
 return new Map([...(saved||[])].filter(([,f])=>f.pickSHA&&f.pickValid===true));
}
function pendingPickCount(dir=st.list?.path){return [...(pickFolders.get(dir)||[]).values()].filter(f=>f.pending===true).length}
function pickSnapshotMatches(x){
 if(!x||st.list?.path!==x.dir||pendingPickCount(x.dir))return false;
 const marks=[...currentPicks().values()];
 return marks.length===x.names.length&&marks.every((f,i)=>f.name===x.names[i]&&f.pickSHA===x.pickSHA[i]);
}
function stalePickCount(){return [...(pickFolders.get(st.list?.path)||[])].filter(([,f])=>!f.pending&&f.pickValid!==true).length}
async function identityForPick(dir,name){
 const r=await fetch('api/pick/identity',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({dir,name})});
 if(!r.ok)throw Error('无法核对原选片');
 const {sha256}=await r.json();
 if(!/^[a-f0-9]{64}$/.test(sha256))throw Error('无法核对原选片');
 return sha256;
}
async function recheckPicks(dirs,t){
 const marks=pickFolders.get(dirs.path);if(!marks?.size)return;
 const visible=new Set(dirs.photos.map(f=>f.path));
 for(const [path,f] of marks){
  if(t!==st.ticket)return;
  if(!f.pickSHA||!visible.has(path)){f.pickValid=false;continue}
  let valid=false;
  try{valid=(await identityForPick(dirs.path,f.name))===f.pickSHA}catch{}
  if(t!==st.ticket)return;
  if(marks.get(path)===f)f.pickValid=valid;
 }
}
function paintPicks(){
 const pending=pendingPickCount();
 const marks=currentPicks(), count=marks?.size||0, marked=!!v.f&&!!marks?.has(v.f.path);
 $('view-pick-badge').hidden=!marked;
 for(const id of ['pick-review-browser','pick-review-viewer']){
  const b=$(id);b.hidden=!reviewPicks&&!count;b.setAttribute('aria-pressed',String(reviewPicks));
  b.textContent=reviewPicks?'返回全部':'只看已选（'+count+'）';
 }
 $('pick-mode').disabled=reviewPicks;
 $('pick-mode').setAttribute('aria-pressed',String(pickMode||reviewPicks));
 $('pick-mode').textContent=reviewPicks?'已选照片':pickMode?'选照片：开':'选照片';
 for(const id of ['pick-copy-browser','pick-copy-viewer']){
  const b=$(id);b.hidden=!(count||pending);b.disabled=!!pending;b.textContent=pending?'正在核对 '+pending+' 张选片…':'复制入选照片（'+count+'）…';
 }
 const status=$('pick-status');status.hidden=!(pickMode||count||pending);status.classList.toggle('marked',marked);
 const stale=stalePickCount();
 status.hidden=status.hidden&&!stale;
 status.textContent=(marked?'✓ 本张已选':'本张未选')+' · 已选 '+count+' 张'+(reviewPicks?' · 空格移出本张':pickMode?' · 空格标记 / 取消':'')+(stale?' · '+stale+' 张需重选':'')+(pending?' · 正在核对 '+pending+' 张，核对完成后可复制':'');
}
function togglePickReview(){
 if(!st.list||(!reviewPicks&&!currentPicks()?.size))return;
 const was=v.f;
 if(reviewPicks){$('search').value=reviewSearch;reviewSearch=''}else{reviewSearch=$('search').value;$('search').value=''}
 reviewPicks=!reviewPicks;stopSlide();
 draw();paintPicks();
 if(was){const next=st.filtered.find(x=>x.path===was.path)||st.filtered[0];if(next)view(next);else quitView()}
 else $('browser').focus({preventScroll:true});
}
function togglePickMode(){
 if(!v.f||reviewPicks)return;pickMode=!pickMode;
 if(pickMode)stopSlide();
 paintPicks();$('return').focus({preventScroll:true});
}
async function togglePhotoPick(){
 const dir=st.list?.path,f=v.f;if(!f||!dir)return;
 let marks=pickFolders.get(dir);
 if(!marks){marks=new Map;pickFolders.set(dir,marks)}
 const at=st.filtered.findIndex(x=>x.path===f.path), prior=marks.get(f.path);
 if(prior&&(prior.pickValid||prior.pending)){marks.delete(f.path)}
 else if(!reviewPicks){
  const mark={...f,pending:true,pickValid:false};
  marks.set(f.path,mark);
  paintPicks();
  try{
   const hash=await identityForPick(dir,f.name);
   if(pickFolders.get(dir)===marks&&marks.get(f.path)===mark){
    mark.pickSHA=hash;mark.pickValid=true;
    if(st.list?.path===dir)paintWindow(true);
   }
  }catch{}
  mark.pending=false;
 }
 if(!marks.size&&pickFolders.get(dir)===marks)pickFolders.delete(dir);
 if(st.list?.path!==dir)return;
 if(reviewPicks){draw();const next=st.filtered[Math.min(Math.max(0,at),st.filtered.length-1)];if(next)view(next);else quitView()}
 paintPicks();
}
function clearPicks(){
 if(st.list?.path)pickFolders.delete(st.list.path);
 if(reviewPicks){draw();if(v.f)quitView()}else paintWindow(true);
 paintPicks();
}
let pickDestPlan=null;
const pickCopyChunkSize=200; // per request only; the complete selection stays intact
function pickCopyParams(job,offset){
 return {op:'copy',dir:job.dir,names:job.names.slice(offset,offset+pickCopyChunkSize),pickSHA:job.pickSHA.slice(offset,offset+pickCopyChunkSize),destination:job.destination};
}
function syncPickDestination(){
 const input=$('pick-path'), chosen=!!dest?.path&&input.value===dest.path;
 $('pick-go').disabled=destBusy||!input.value.trim();
 $('pick-parent').disabled=destBusy||!dest?.path;
 $('pick-near').disabled=destBusy||!pickExport?.parent;
 $('pick-drives').disabled=destBusy;
 $('pick-cancel').disabled=destBusy;
 input.disabled=destBusy;
 $('pick-use').disabled=destBusy||!chosen||!pickDestPlan||!pickSnapshotMatches(pickExport);
 $('pick-new').hidden=!chosen;
 $('pick-create').disabled=destBusy||!chosen||!$('pick-new-name').value.trim();
 $('pick-new-name').disabled=destBusy;
 for(const b of $('pick-directories').children)b.disabled=destBusy;
}
async function visitPickDir(path){
 const t=++destTicket,input=$('pick-path'),status=$('pick-dest-status');
 const preserveFocus=document.activeElement;
 dest=null;pickDestPlan=null;input.value=path;$('pick-new').open=false;$('pick-new-name').value='';
 status.textContent=path?'正在读取文件夹…':'从下方选择磁盘，或者输入目标文件夹路径。';
 $('pick-directories').replaceChildren();syncPickDestination();
 if(!preserveFocus?.isConnected && pickDialog.open)input.focus();
 try{
  const info=await get('list',{p:path});
  if(t!==destTicket||!pickDialog.open||input.value!==path)return;
  dest=info;input.value=info.path;
  for(const d of info.dirs){
   const b=el('button','',d.name);b.type='button';b.title=d.path;b.onclick=()=>{if(!destBusy)visitPickDir(d.path)};$('pick-directories').append(b);
  }
  syncPickDestination();
  if(!info.path)return;
  if(info.path===pickExport.dir){status.textContent='不能复制回来源文件夹。请选择其他文件夹，或在这里新建一个。';return}
  status.textContent='正在检查目标文件夹…';
  const job={dir:pickExport.dir,names:pickExport.names,pickSHA:pickExport.pickSHA,destination:info.path};
  const plan=await batchAPI('plan',pickCopyParams(job,0));
  if(t!==destTicket||!pickDialog.open||input.value!==info.path)return;
  pickDestPlan={job,token:plan.token};
  status.textContent='目标已就绪，只复制原文件，不覆盖。';
  syncPickDestination();
 }catch(e){
  if(t!==destTicket||!pickDialog.open)return;
  status.textContent=e.message.includes('同一文件夹')?'不能复制回来源文件夹。请选择其他文件夹，或在这里新建一个。':e.message;
  syncPickDestination();
 }
}
async function choosePickDestination(){
 if(pendingPickCount())return;
 const marks=currentPicks();if(!marks.size||pickDialog.open)return;
 const snapshot={dir:st.list.path,parent:st.list.parent,names:[...marks.values()].map(f=>f.name),pickSHA:[...marks.values()].map(f=>f.pickSHA)};
 if(document.fullscreenElement)await document.exitFullscreen().catch(()=>{});
 if(pickDialog.open||!pickSnapshotMatches(snapshot))return;
 pickExport=snapshot;
 $('pick-copy-summary').textContent='已选 '+marks.size+' 张 · 原照片保留不变';
 $('pick-use').textContent='复制 '+marks.size+' 张到这里';
 $('pick-cancel').textContent='取消';
 pickDialog.showModal();void visitPickDir('');$('pick-path').focus();
}
$('pick-drives').onclick=()=>{if(!destBusy)visitPickDir('')};
$('pick-near').onclick=()=>{if(!destBusy&&pickExport?.parent)visitPickDir(pickExport.parent)};
$('pick-parent').onclick=()=>{if(!destBusy&&dest)visitPickDir(dest.parent)};
$('pick-go').onclick=()=>{
 const path=$('pick-path').value.trim().replace(/^"|"$/g,'');
 if(!destBusy&&path)visitPickDir(path);
};
$('pick-path').onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();$('pick-go').click()}};
$('pick-path').oninput=()=>{
 ++destTicket;pickDestPlan=null;
 $('pick-dest-status').textContent='输入完整路径后按回车，或点击「前往」。';
 syncPickDestination();
};
$('pick-cancel').onclick=()=>{if(!destBusy)pickDialog.close()};
pickDialog.addEventListener('cancel',e=>{if(destBusy)e.preventDefault()});
pickDialog.addEventListener('close',()=>{++destTicket;pickDestPlan=null;dest=null});
$('pick-use').onclick=async()=>{
 if(destBusy||!pickDestPlan||!dest?.path||$('pick-path').value!==dest.path)return;
 if(!pickSnapshotMatches(pickExport)){
  pickDestPlan=null;syncPickDestination();$('pick-dest-status').textContent='选片已变化，请关闭后重新打开复制。';return;
 }
 const {job,token:firstToken}=pickDestPlan,status=$('pick-dest-status'),total=job.names.length;
 pickDestPlan=null;destBusy=true;syncPickDestination();
 let copied=0,failed=0,checked=0,attempted=0;
 const reasons=new Map();
 try{
  while(checked<total){
   status.textContent='正在复制照片 · 已处理 '+checked+' / '+total+' 张';
   const params=pickCopyParams(job,checked);
   let token=checked===0?firstToken:(await batchAPI('plan',params)).token;
   attempted=checked+params.names.length;
   let result;
   try{result=await batchAPI('run',{...params,token})}
   catch(e){
    if(e.status!==409)throw e;
    // A stale preview returns 409 before any files are written.
    attempted=checked;
    token=(await batchAPI('plan',params)).token;
    attempted=checked+params.names.length;
    result=await batchAPI('run',{...params,token});
   }
   const failures=result.items.filter(i=>i.error);
   if(result.items.length!==params.names.length||result.ok+failures.length!==params.names.length)throw Error('未收到本批完整结果');
   copied+=result.ok;failed+=failures.length;
   for(const row of failures)reasons.set(row.error,(reasons.get(row.error)||0)+1);
   checked=attempted;
  }
  const details=[...reasons].map(([reason,n])=>reason+'（'+n+' 张）').join('；');
  status.textContent='已复制 '+copied+' 张'+(failed?'，'+failed+' 张未复制：'+details:'')+'。';
 }catch(e){
  const unsure=attempted-checked,remaining=total-attempted;
  status.textContent='复制中断：已确认复制 '+copied+' 张，'+failed+' 张未复制'
    +(unsure?'，本批 '+unsure+' 张结果未确认':'')+(remaining?'，剩余 '+remaining+' 张未开始':'')
    +'。'+e.message+'。原照片未移动；重新选择同一目标重试时，已有同名文件不会被覆盖。';
 }finally{
  $('pick-cancel').textContent='关闭';destBusy=false;syncPickDestination();$('pick-cancel').focus();
 }
};
$('pick-new-name').oninput=syncPickDestination;
$('pick-new-name').onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();$('pick-create').click()}};
$('pick-create').onclick=async()=>{
 if(destBusy||!dest?.path||$('pick-path').value!==dest.path||!$('pick-new-name').value.trim())return;
 const parent=dest.path,name=$('pick-new-name').value;
 destBusy=true;syncPickDestination();
 try{
  const created=await createLocalFolder(parent,name);st.dirs.delete(parent);
  if(st.list?.path===parent)await openDir(parent,'refresh');
  destBusy=false;await visitPickDir(created.path);$('pick-path').focus();
 }catch(e){$('pick-dest-status').textContent=e.message}
 finally{destBusy=false;syncPickDestination()}
};
$('pick-mode').onclick=togglePickMode;
$('pick-review-viewer').onclick=$('pick-review-browser').onclick=togglePickReview;
$('pick-copy-viewer').onclick=$('pick-copy-browser').onclick=choosePickDestination;
async function createLocalFolder(dir,name){
 const response=await fetch('api/folder/create',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({dir,name})});
 if(!response.ok)throw Error((await response.text()).trim());
 return response.json();
}
const folderDialog=$('folder-dialog');
let folderParent='',folderBusy=false,fileClipboard=null;
function newFolder(path){
 if(!path){note('请先打开要放置新文件夹的磁盘或目录。');return}
 folderParent=path;$('folder-parent').textContent=path;$('folder-status').textContent='';
 $('folder-name').value='新建文件夹';folderDialog.showModal();$('folder-name').select();
}
$('folder-cancel').onclick=()=>{if(!folderBusy)folderDialog.close()};
folderDialog.addEventListener('cancel',e=>{if(folderBusy)e.preventDefault()});
$('folder-form').onsubmit=async e=>{
 e.preventDefault();if(folderBusy)return;
 folderBusy=true;$('folder-create').disabled=$('folder-cancel').disabled=true;
 const parent=folderParent;
 try{
  await createLocalFolder(parent,$('folder-name').value);
  st.dirs.delete(parent);folderDialog.close();
  if(st.list?.path===parent)await openDir(parent,'refresh');
  else if(st.wide.has(parent)){try{st.dirs.set(parent,(await get('list',{p:parent})).dirs);tree()}catch(_){}}
  $('browser').focus({preventScroll:true});$('status').textContent='文件夹已创建';
 }catch(err){$('folder-status').textContent=err.message}
 finally{folderBusy=false;$('folder-create').disabled=$('folder-cancel').disabled=false}
};
function saveClipboard(op){
 const files=selection();
 if(!files.length||files.length>300){note('请先选择 1 至 300 张图片。');return}
 fileClipboard={op,dir:st.list.path,files:files.slice()};
 $('status').textContent='已'+(op==='move'?'剪切':'复制')+' '+files.length+' 张图片（追光看图内）';
}
function pasteClipboard(dest){
 if(!fileClipboard){note('请先在追光看图里复制或剪切图片。');return}
 if(!dest){note('请先打开要粘贴到的磁盘或文件夹。');return}
 showBatch(fileClipboard.op,false,fileClipboard,dest);
}
const newFolderItem=p=>cmd('新建文件夹…','',()=>newFolder(p??st.list?.path));
const pasteItem=(p,label='粘贴…',keys='')=>cmd(label,keys,()=>pasteClipboard(p??st.list?.path));
const clipboardItems=()=>[cmd('剪切','Ctrl+X',()=>saveClipboard('move')),cmd('复制','Ctrl+C',()=>saveClipboard('copy')),pasteItem(undefined,'粘贴…','Ctrl+V')];
const transferItems=()=>[cmd(batchLabels.copy,'Alt+C',()=>showBatch('copy')),cmd(batchLabels.move,'Alt+M',()=>showBatch('move'))];
const rename=()=>cmd('重命名','F2',()=>showBatch('rename',true));
const batchRename=()=>cmd(batchLabels.rename,'Alt+R',()=>showBatch('rename'));
const helpItems=()=>[cmd('快捷键设置…','',()=>openShortcuts()),cmd('关于追光看图','',()=>{if(!$('about-dialog').open)$('about-dialog').showModal()})];
$('about-close').onclick=()=>$('about-dialog').close();
const props=()=>cmd('属性…','Alt+Enter',()=>properties(v.f||st.active));
const viewModes=()=>[cmd('缩略图','F8',()=>style('thumbs')),cmd('列表','F11',()=>style('list')),cmd('详细资料','F12',()=>style('details'))];
const mainMenu=$('browser-menubar'), viewMenu=$('viewer-menubar');
function focusBrowserPath(){if(v.f)quitView();$('main').classList.remove('no-address');$('path').focus();$('path').select()}
appendMenu(mainMenu,'文件',[newFolderItem(),cmd('打开…','Ctrl+O',focusBrowserPath),props(),null,cmd('退出','Alt+X',()=>$('quit').click())],menu);
appendMenu(mainMenu,'编辑',[...clipboardItems(),null,...transferItems(),rename(),batchRename(),null,cmd('搜索…','F3',()=>$('search').focus()),
 cmd('不选','Ctrl+Shift+D',()=>pickAll('none')),cmd('全选','Ctrl+Shift+A',()=>pickAll('all')),
 cmd('选择所有文件','Ctrl+A',()=>pickAll('files')),cmd('反选','Ctrl+Shift+I',()=>pickAll('inverse'))],menu);
buttons(menu.querySelector('.mode-pop'),[null,
 cmd('导航面板','Ctrl+Shift+N',()=>panel('nav')),cmd('主工具栏','Ctrl+Shift+T',()=>panel('toolbar')),
 cmd('状态栏','Ctrl+Shift+B',()=>panel('status')),cmd('预览面板','Ctrl+Shift+P',()=>panel('preview')),
 cmd('地址栏','Ctrl+Shift+L',()=>panel('address')),null,cmd('后退','Alt+←',()=>travel(-1)),cmd('前进','Alt+→',()=>travel(1)),
 cmd('返回上一级','Backspace',()=>$('up').click()),cmd('刷新','F5',()=>$('refresh').click()),cmd('全屏幕','Ctrl+F4',toggleViewFull),null,cmd('外观设置…','',()=>openAppearance())]);
appendMenu(mainMenu,'工具',toolsItems());
const settingsItems=()=>[cmd('模型设置…','',()=>window.zhuiguangOpenModel()),cmd('模型对话…','',()=>window.zhuiguangOpenModelChat()),cmd('文件关联…','',()=>openAssociations()),cmd('外观设置…','',()=>openAppearance()),cmd('快捷键设置…','',()=>openShortcuts())];
appendMenu(mainMenu,'选项',settingsItems());
appendMenu(mainMenu,'动作',[cmd('切换已选照片','',togglePickReview),cmd('复制入选照片…','',choosePickDestination),cmd('清空选照片标记','',clearPicks),cmd('播放幻灯片','',toggleSlide),batchRename(),cmd('转换所选图片','',()=>showBatch('convert')),cmd('调整所选图片大小','',()=>showBatch('resize'))]);
appendMenu(mainMenu,'帮助',helpItems());
appendMenu(viewMenu,'文件',[cmd('打开…','Ctrl+O',focusBrowserPath),props(),cmd('浏览…','Enter',quitView),cmd('关闭','Ctrl+F4',quitView),cmd('退出','Alt+X',()=>$('quit').click())]);
appendMenu(viewMenu,'编辑',[...transferItems(),null,rename(),cmd('顺时针旋转 90°','R',()=>rotate(90)),cmd('逆时针旋转 90°','L',()=>rotate(-90))]);
appendMenu(viewMenu,'查看',[cmd('工具栏','Ctrl+Shift+T',()=>{const bar=viewMenu.nextElementSibling;bar.hidden=!bar.hidden}),cmd('状态栏','Ctrl+Shift+B',()=>{const bar=$('type').parentElement;bar.hidden=!bar.hidden}),null,
 cmd('全屏幕','F',full),...viewerMove(),cmd('重新载入','F5',()=>v.f&&view(v.f,v.query)),null,cmd('外观设置…','',()=>openAppearance())]);
appendMenu(viewMenu,'缩放',zoomItems());
appendMenu(viewMenu,'工具',[cmd('选照片（开／关）','',togglePickMode),cmd('切换已选照片','',togglePickReview),cmd('复制入选照片…','',choosePickDestination),cmd('清空选照片标记','',clearPicks),null,...toolsItems(),cmd('停止/继续幻灯片','Pause',toggleSlide)]);
appendMenu(viewMenu,'帮助',helpItems());
appendMenu(viewMenu,'选项',settingsItems());
for(const d of menuNodes){const summary=d.querySelector('summary');summary.addEventListener('click',()=>{closeBars(d);closeContext()})}
const context=$('context-menu');
function closeContext(focus=false){if(context.hidden)return;context.hidden=true;if(focus)(v.f?$('return'):$('browser')).focus({preventScroll:true})}
function openContext(e,items){
 closeBars();
 const parent=v.f?$('viewer'):document.body;
 if(context.parentElement!==parent)parent.append(context);
 context.replaceChildren();buttons(context,items);context.hidden=false;
 const pad=5, rect=context.getBoundingClientRect();
 context.style.left=Math.max(pad,Math.min(e.clientX,window.innerWidth-rect.width-pad))+'px';
 context.style.top=Math.max(pad,Math.min(e.clientY,window.innerHeight-rect.height-pad))+'px';
 context.querySelector('button')?.focus({preventScroll:true});
}
function fileActions(f){
 return f.kind==='folder'?[cmd('浏览','Enter',()=>activate(f)),newFolderItem(f.path),pasteItem(f.path,'在这里粘贴…'),cmd('属性…','',()=>properties(f))]:[
  cmd('查看','Enter',()=>view(f)),cmd('送入排版','',()=>window.zhuiguangSendToLayout?.(f)),null,cmd('幻灯片…','Ctrl+S',()=>{view(f);toggleSlide()}),null,
  cmd(batchLabels.convert,'Ctrl+F',()=>showBatch('convert')),cmd(batchLabels.resize,'Ctrl+R',()=>showBatch('resize')),
  cmd(batchLabels.rotate,'Ctrl+J',()=>showBatch('rotate')),null,...clipboardItems(),...transferItems(),rename(),batchRename(),null,cmd('属性…','Alt+Enter',()=>properties(f))
 ];
}
function emptyActions(){return [...viewModes(),null,newFolderItem(),pasteItem(),cmd('选择所有文件','Ctrl+A',()=>pickAll('files')),cmd('刷新','F5',()=>$('refresh').click())]}
function imageActions(){return [...viewerMove().slice(0,2),cmd('幻灯片','Pause',toggleSlide),null,cmd('全屏幕','F',full),...zoomItems(),null,
 cmd(batchLabels.convert,'Ctrl+F',()=>showBatch('convert')),cmd(batchLabels.resize,'Ctrl+R',()=>showBatch('resize')),cmd(batchLabels.rotate,'Ctrl+J',()=>showBatch('rotate')),...transferItems(),rename(),props()]}
$('browser').oncontextmenu=e=>{e.preventDefault();openContext(e,emptyActions())};
canvas.oncontextmenu=e=>{e.preventDefault();openContext(e,imageActions())};
document.addEventListener('pointerdown',e=>{if(!context.contains(e.target))closeContext();if(![...menuNodes].some(d=>d.contains(e.target)))closeBars()});

function showKeyboardContext(){
 const target=(v.f?canvas:st.active?[...$('items').querySelectorAll('.tile')].find(x=>x.dataset.path===st.active.path):$('browser'))||$('browser');
 const rect=target.getBoundingClientRect();
 openContext({clientX:rect.left+10,clientY:rect.top+12},v.f?imageActions():st.active?fileActions(st.active):emptyActions());
}
function selectByKey(key){
 const a=st.display, old=a.findIndex(f=>f.path===st.active?.path);
 if(!a.length)return;
 let i=old<0?0:old+({arrowright:1,arrowleft:-1,arrowdown:st.cols,arrowup:-st.cols}[key]||0);
 if(key==='home')i=0;if(key==='end')i=a.length-1;
 select(a[Math.max(0,Math.min(i,a.length-1))],true);
}
document.addEventListener('keydown',e=>{
 if(dialog.open||$('text-dialog').open||zoomDialog.open||folderDialog.open||pickDialog.open||$('shortcut-dialog').open||$('appearance-dialog').open||$('assoc-dialog').open||$('about-dialog').open||$('collections-dialog')?.open)return;
 const key=e.key.toLowerCase();
 const textFocus=['INPUT','SELECT','TEXTAREA'].includes(e.target.tagName)||e.target.isContentEditable;
 if(!context.hidden){
  if(key==='escape'){e.preventDefault();closeContext(true);return}
  if(key==='arrowdown'||key==='arrowup'){
   const all=[...context.querySelectorAll('button')],d=key==='arrowdown'?1:-1;
   all[(all.indexOf(document.activeElement)+d+all.length)%all.length]?.focus();e.preventDefault();return
  }
  if((key==='enter'||key===' ')&&context.contains(document.activeElement))return;
 }
 if(key==='escape'&&[...menuNodes].some(d=>d.open)){
  e.preventDefault();const d=[...menuNodes].find(d=>d.open);closeBars();d.querySelector('summary').focus();return
 }
 if(typeof runShortcut==='function')runShortcut(e,textFocus);
});
for(const b of modeButtons){const k=b.querySelector('kbd');if(k)k.dataset.defaultShortcut=k.textContent}
(async()=>{try{const s=await get('start');st.home=s.home;st.codec=s.codec;st.rawFull=!!s.rawFull;st.navigation=s.navigation;if(!await openDir(st.home,'new',s.file))await openDir('')}catch(e){$('status').textContent=e.message}})();
