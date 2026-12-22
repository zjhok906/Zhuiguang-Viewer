/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
'use strict';
(() => {
 const $=id=>document.getElementById('id'+id);
 const api='api/id-photo/';
 const canvas=$('Canvas'),ctx=canvas.getContext('2d',{alpha:false});
 const clamp=(v,l,u)=>Math.max(l,Math.min(u,v));
 const val=k=>Number($(k).value);
 const paper={'4x6':[101.6,152.4],'5x7':[127,177.8],a4:[210,297]};
 let presets=[],templates=[],source=null,bitmap=null,file=null,crop=null,landmarks=null,marked=[],view=null,drag=null,marking=false,guides=true,request=0,busy=false;
 let matte=null, portrait=null, matteWorker=null, matteBusy=false, matteAvailable=false, compare=false;
 const matteState=(text='',error=false)=>{$('MatteStatus').textContent=text;$('MatteStatus').dataset.error=String(error)};
 const useMatte=()=>!!(matte&&!compare);
 function buildPortrait(){
  if(!matte||!bitmap){portrait=null;return}
  const ratio=Math.min(1,1400/Math.max(source.Width,source.Height)), c=document.createElement('canvas');
  c.width=Math.max(1,Math.round(source.Width*ratio));c.height=Math.max(1,Math.round(source.Height*ratio));
  const cx=c.getContext('2d');cx.drawImage(bitmap,0,0,c.width,c.height);
  const m=document.createElement('canvas');m.width=matte.w;m.height=matte.h;
  const mc=m.getContext('2d'),a=new ImageData(m.width,m.height);
  for(let i=0;i<matte.alpha.length;i++)a.data[4*i+3]=matte.alpha[i];
  mc.putImageData(a,0,0);cx.globalCompositeOperation='destination-in';cx.drawImage(m,0,0,c.width,c.height);
  portrait=c;
 }
 function paintPhoto(out,box,x,y,w,h){
  if(!bitmap||!source)return;
  const active=useMatte()&&portrait, picture=active?portrait:bitmap;
  if(active){
   out.fillStyle=$('Background').value==='transparent'?'#d5dae1':$('Background').value;
   out.fillRect(x,y,w,h);
   if($('Background').value==='transparent'){
    out.save();out.beginPath();out.rect(x,y,w,h);out.clip();
    out.fillStyle='#edf0f3';for(let yy=0;yy<Math.ceil(h/12);yy++)for(let xx=0;xx<Math.ceil(w/12);xx++)if((xx+yy)%2)out.fillRect(x+12*xx,y+12*yy,12,12);
    out.restore();
   }
  }
  const kx=picture.width/source.Width,ky=picture.height/source.Height;
  out.drawImage(picture,box.x*kx,box.y*ky,box.w*kx,box.h*ky,x,y,w,h);
 }
 function resetMatte(){
  if(matteBusy){matteWorker?.terminate();matteWorker=null}
  matte=null;portrait=null;matteBusy=false;compare=false;matteState();
 }
 async function matteRun(){
  if(!bitmap||busy||matteBusy||!matteAvailable)return;
  if(source.Faces.length>1||(!source.Faces.length&&!landmarks?.Manual)){matteState('请先用单人正脸照，或手动标记头位。',true);return}
  const v=request,scale=Math.min(512/Math.min(source.Width,source.Height),960/Math.max(source.Width,source.Height));
  const w=Math.max(32,Math.round(source.Width*scale/32)*32),h=Math.max(32,Math.round(source.Height*scale/32)*32);
  matteBusy=true;matteState('正在本机分析背景…');render();
  let timer;
  try{
   if(!matteWorker)matteWorker=new Worker('id-matte-worker.js');
   const worker=matteWorker, c=document.createElement('canvas');c.width=w;c.height=h;
   const cx=c.getContext('2d',{willReadFrequently:true});cx.drawImage(bitmap,0,0,w,h);
   const pixels=cx.getImageData(0,0,w,h).data.buffer;
   const data=await new Promise((ok,no)=>{
    timer=setTimeout(()=>{worker.terminate();if(matteWorker===worker)matteWorker=null;no(Error('抠图超时，已保留原图。'));},35000);
    worker.onmessage=e=>{if(e.data.error)no(Error(e.data.error));else ok(e.data)};
    worker.onerror=()=>{worker.terminate();if(matteWorker===worker)matteWorker=null;no(Error('本机抠图组件未能启动。'));};
    worker.postMessage({pixels,w,h},[pixels]);
   });
   if(v!==request||worker!==matteWorker)return;
   matte={w:data.w,h:data.h,alpha:new Uint8Array(data.alpha)};
   compare=false;buildPortrait();matteState('已生成预览，请对照发丝和肩膀。');
  }catch(e){if(v===request)matteState(e.message,true)}
  finally{clearTimeout(timer);if(v===request){matteBusy=false;render()}}
 }
 function matteBody(){
  const fd=new FormData(),bytes=new Uint8Array(4+matte.alpha.length),head=new DataView(bytes.buffer);
  head.setUint16(0,matte.w);head.setUint16(2,matte.h);bytes.set(matte.alpha,4);
  fd.append('photo',file);fd.append('alpha',new Blob([bytes]),'alpha.bin');return fd;
 }
 const rawPreset=()=>presets.find(x=>x.ID===$('Preset').value)||presets.find(x=>x.ID==='custom')||{};
 const templateInput=()=>({Name:$('TemplateName').value.trim(),Unit:$('Unit').value,W:val('W'),H:val('H'),DPI:val('DPI'),HeadMin:val('HeadMin'),HeadMax:val('HeadMax'),TopMin:val('TopMin'),TopMax:val('TopMax'),Center:val('Center')});
 const p=()=>({...rawPreset(),...templateInput()});
 function templateError(t=p()){
  if(!dims(t))return '成品尺寸有误';
  if(!(t.Center>=25&&t.Center<=75))return '人物中心须在 25%–75%';
  if(!t.HeadMin&&!t.HeadMax&&!t.TopMin&&!t.TopMax)return '';
  return t.HeadMin>0&&t.HeadMin<=t.HeadMax&&t.TopMin>=0&&t.TopMin<=t.TopMax&&t.HeadMax+t.TopMax<t.H?'':'头高、留白范围不成立，不能用于自动取景';
 }
 function templateSelect(){const v=$('Preset').value;return v.startsWith('tpl:')?templates.find(t=>'tpl:'+t.Name===v):null}
 function showOptions(value){$('Preset').replaceChildren();
  for(const t of presets){const o=document.createElement('option');o.value=t.ID;o.textContent=t.Label;$('Preset').append(o)}
  if(templates.length){const g=document.createElement('optgroup');g.label='我保存的证件照模板';for(const t of templates){const o=document.createElement('option');o.value='tpl:'+t.Name;o.textContent=t.Name;g.append(o)}$('Preset').append(g)}
  $('Preset').value=value;if(!$('Preset').value)$('Preset').value='custom';
 }
 const unitFields=['W','H','HeadMin','HeadMax','TopMin','TopMax'];
 let unitBase=null;
 function snapshotUnit(unit){
  const display=Object.fromEntries(unitFields.map(k=>[k,String($(k).value)]));
  return {unit,dpi:val('DPI'),display,origin:Object.fromEntries(unitFields.map(k=>[k,{unit,value:display[k]}]))};
 }
 function applyTemplate(t){for(const k of ['Unit',...unitFields,'DPI','Center'])$(k).value=t[k]??'';$('TemplateName').value=t.Name||'';unitBase=snapshotUnit($('Unit').value)}
 const blankTemplate=()=>({Name:'',Unit:'mm',W:33,H:48,DPI:300,Center:50});
 async function changeTemplate(method){
  const t=templateInput();
  if(method==='POST'&&(!t.Name||templateError())){msg(!t.Name?'请给模板起个名字。':templateError(),true);return}
  const name=method==='POST'?t.Name:templateSelect()?.Name;
  if(!name||busy)return;busy=true;render();
  try{const r=await fetch(api+'templates'+(method==='DELETE'?'?'+new URLSearchParams({name}):''),{method,...(method==='POST'?{headers:{'Content-Type':'application/json'},body:JSON.stringify(t)}:{})});
   if(!r.ok)throw Error((await r.text()).trim());templates=await r.json();showOptions(method==='POST'?'tpl:'+name:'custom');msg(method==='POST'?'模板已保存，下次启动还可用。':'已移除模板；当前取景不变。');
  }catch(e){msg(e.message,true)}finally{busy=false;render()}
 }
 const msg=(s,error=false)=>{$('Status').textContent=s;$('Status').dataset.error=String(error)};
 function dims(t=p()){
  if(t.ID){const {W:w,H:h,Unit:u}=t;
   return u==='px'?(Number.isInteger(w)&&Number.isInteger(h)&&w>=120&&w<=2300&&h>=120&&h<=3500?[w,h]:null):w>=10&&w<=100&&h>=10&&h<=150?[w,h]:null}

  return t.W>0&&t.H>0?[t.W,t.H]:null;
 }
 function fit(){
  const d=dims();if(!source||!d)return null;
  const a=d[0]/d[1];const h=Math.min(source.Height,source.Width/a),w=h*a;
  return {x:(source.Width-w)/2,y:(source.Height-h)/2,w,h};
 }
 function canFrame(){return !!(source&&dims())}
 function framed(){
  if(!crop||!source)return null;
  const w=Math.round(crop.w),h=Math.round(crop.h);
  return {x:clamp(Math.round(crop.x),0,source.Width-w),y:clamp(Math.round(crop.y),0,source.Height-h),cw:w,ch:h};
 }
 function setCrop(a){
  if(!source||!a){crop=null;return}
  crop={x:clamp(a.x,0,source.Width-a.w),y:clamp(a.y,0,source.Height-a.h),w:a.w,h:a.h};
  const b=fit();
  if(b){$('Zoom').value=clamp(b.h/crop.h,1,4);$('ShiftX').value=Math.round((source.Width-crop.w>1?crop.x/(source.Width-crop.w):.5)*100);$('ShiftY').value=Math.round((source.Height-crop.h>1?crop.y/(source.Height-crop.h):.5)*100)}
 }
 function auto(){
  if(!canFrame())return;
  if(templateError()){msg(templateError(),true);return}
  if(!landmarks){msg(source.Faces.length>1?'找到不止一张脸，未自动裁切。请另选单人照，或先手动定位。':'没找到可靠的单人正脸。可拖动取景框或手动标记头顶、下巴。',true);return}
  if(landmarks.Clipped){msg('头部可能碰到原照边缘，不自动截掉。请换一张留白更多的照片，或手动确认取景。',true);return}
  const t=p(),d=dims();
  const fill=t.HeadMin?(t.HeadMin+t.HeadMax)/2/d[1]:.69;
  const top=(t.TopMin||t.TopMax)?(t.TopMin+t.TopMax)/2/d[1]:.09;
  const center=t.Center/100;
  const h=(landmarks.Chin-landmarks.Crown)/fill,w=h*d[0]/d[1],base=fit();
  if(w>source.Width||h>source.Height||h<base.h/4){msg('原图留白或人物像素不够，未自动裁切。请换原图或手动调整。',true);return}
  const x=clamp(landmarks.X-w*center,0,source.Width-w),y=clamp(landmarks.Crown-h*top,0,source.Height-h);
  if(landmarks.Crown<y||landmarks.Chin>y+h||Math.abs((landmarks.X-x)/w-center)>.10||
   ((t.TopMin||t.TopMax)&&((landmarks.Crown-y)/h*d[1]<t.TopMin-.03||(landmarks.Crown-y)/h*d[1]>t.TopMax+.03))||
   (t.BottomMin&&(y+h-landmarks.Chin)/h*d[1]<t.BottomMin-.03)){
    msg('此张照片没有找到满足留白的裁切。未拉伸或添加空白，请换照片或手动对照。',true);return
  }
  setCrop({x,y,w,h});msg(landmarks.Manual?'已按标记自动取景。':'已按单人面部自动取景，头顶和下巴是估测，请确认。');render();
 }
 function preview(){
  canvas.hidden=!bitmap;$('Empty').hidden=!!bitmap;if(!bitmap)return;
  const w=canvas.width,h=canvas.height,s=Math.min(w/source.Width,h/source.Height);
  const x=(w-source.Width*s)/2,y=(h-source.Height*s)/2;view={x,y,s};
  ctx.fillStyle='#161d28';ctx.fillRect(0,0,w,h);
  paintPhoto(ctx,{x:0,y:0,w:source.Width,h:source.Height},x,y,source.Width*s,source.Height*s);
  if(crop&&canFrame()){
   const l=x+crop.x*s,t=y+crop.y*s,cw=crop.w*s,ch=crop.h*s,b=t+ch,r=l+cw;
   ctx.fillStyle='rgba(5,12,23,.67)';
   ctx.fillRect(x,y,source.Width*s,t-y);ctx.fillRect(x,b,source.Width*s,y+source.Height*s-b);
   ctx.fillRect(x,t,l-x,ch);ctx.fillRect(r,t,x+source.Width*s-r,ch);
   ctx.strokeStyle='#70c3ff';ctx.lineWidth=3;ctx.strokeRect(l,t,cw,ch);
   if(guides){
    ctx.save();ctx.beginPath();ctx.rect(l,t,cw,ch);ctx.clip();
    ctx.lineWidth=2;ctx.setLineDash([8,6]);
    ctx.beginPath();ctx.moveTo(l+cw/2,t);ctx.lineTo(l+cw/2,b);ctx.stroke();
    if(landmarks){ctx.strokeStyle='#ffdc79';for(const yy of [landmarks.Crown,landmarks.Chin]){ctx.beginPath();ctx.moveTo(l,y+yy*s);ctx.lineTo(r,y+yy*s);ctx.stroke();}}
    ctx.restore()
   }
  }
  if(marking&&marked.length){ctx.strokeStyle='#fff579';ctx.lineWidth=3;ctx.beginPath();ctx.moveTo(x,y+marked[0].y*s);ctx.lineTo(x+source.Width*s,y+marked[0].y*s);ctx.stroke()}
 }
 function checks(){
  const t=p(),m=$('Metrics');m.textContent='';m.dataset.error='false';
  if(!source)return;
  if(!crop||!landmarks||!canFrame())return;
  const d=dims(), f=landmarks,h=(f.Chin-f.Crown)/crop.h*d[1], crown=(f.Crown-crop.y)/crop.h*d[1], bottom=(crop.y+crop.h-f.Chin)/crop.h*d[1], width=f.Width/crop.w*d[0];
  const errors=[];
  if(crown<0||bottom<0)errors.push('头部超框');
  if(t.HeadMin&&(h<t.HeadMin||h>t.HeadMax))errors.push('头高超出建议范围');
  if((t.TopMin||t.TopMax)&&(crown<t.TopMin||crown>t.TopMax))errors.push('头顶留白不符');
  if(t.BottomMin&&bottom<t.BottomMin)errors.push('下方留白不足');
  if(t.FaceMin&&width&&(width<t.FaceMin||width>t.FaceMax))errors.push('估测脸宽不符，须人工核对');
  const size=h.toFixed(1)+(t.Unit==='px'?' 像素':' 毫米');
  m.textContent=(f.Manual?'手动标记':'自动估测')+'：头高 '+size+(errors.length?' · '+errors.join('；'):'。');
  m.dataset.error=String(!!errors.length);
 }
 function printPreview(){
  const root=$('Proof');root.replaceChildren();
  if(!dims())return 0;
  const dpi=val('DPI');if(!Number.isInteger(dpi)||dpi<150||dpi>600)return 0;
  const px=v=>Math.round(v*dpi/25.4);
  const [w,h]=dims().map(v=>p().Unit==='px'?v*25.4/dpi:v),[pw,ph]=paper[$('Paper').value],n=val('Count');
  const nc=Math.floor((pw+2+1e-9)/(w+2)),nr=Math.floor((ph+2+1e-9)/(h+2));
  if(!nc||!nr||!Number.isInteger(n)||n<1||n>100){root.textContent='纸张或份数不合适';return 0}
  const count=Math.min(n,nc*nr),cols=Math.min(nc,count),rows=Math.ceil(count/cols),x0=(pw-cols*w-(cols-1)*2)/2,y0=(ph-rows*h-(rows-1)*2)/2;
  const pixelW=px(pw),pixelH=px(ph),tileW=px(w),tileH=px(h),s=100/pixelH;
  const sheet=document.createElement('div');sheet.className='id-proof-paper';sheet.style.width=pixelW*s+'px';sheet.style.height='100px';
  let thumb=null;
  if(bitmap&&crop){
   const sample=document.createElement('canvas'),scale=100/Math.max(crop.w,crop.h);
   sample.width=Math.max(1,Math.round(crop.w*scale));sample.height=Math.max(1,Math.round(crop.h*scale));
   paintPhoto(sample.getContext('2d',{alpha:false}),crop,0,0,sample.width,sample.height);
   thumb=sample;
  }
  for(let i=0;i<count;i++){
   const tile=document.createElement(thumb?'canvas':'div');tile.className='id-proof-tile';
   if(thumb){tile.width=thumb.width;tile.height=thumb.height;tile.setAttribute('aria-hidden','true');tile.getContext('2d').drawImage(thumb,0,0);}
   const left=clamp(px(x0+(i%cols)*(w+2)),0,pixelW-tileW),top=clamp(px(y0+Math.floor(i/cols)*(h+2)),0,pixelH-tileH);
   Object.assign(tile.style,{left:left*s+'px',top:top*s+'px',width:tileW*s+'px',height:tileH*s+'px'});sheet.append(tile);
  }
  root.append(sheet,document.createTextNode(n>count?'　当前纸张最多 '+count+' 份':'　'+count+' 份 · 以实际尺寸出片'));return n<=count?n:0;
 }
 function render(){
  const t=p(),b=canFrame();
  $('Custom').hidden=!t.ID;$('Print').hidden=!t.ID;$('Sheet').hidden=!t.ID;
  $('RemoveTemplate').disabled=!templateSelect()||busy;$('SaveTemplate').disabled=busy;
  $('Single').hidden=!t.ID;
  $('Controls').hidden=!t.ID;
  for(const k of ['Auto','Reset','Zoom','ShiftX','ShiftY','Mark'])$(k).disabled=!b||busy;
  const c=framed(),d=dims(),dpi=val('DPI');
  const target=d?d.map(v=>t.Unit==='px'?v:Math.round(v*dpi/25.4)):[Infinity,Infinity];
  const resolution=c&&c.cw>=target[0]&&c.ch>=target[1]&&(!templateError()&&Number.isInteger(dpi)&&dpi>=150&&dpi<=600);
  const capacity=printPreview();
  const transparent=useMatte()&&$('Background').value==='transparent';
  $('Matte').disabled=!source||!matteAvailable||busy||matteBusy;$('MatteCompare').disabled=!matte||busy||matteBusy;$('MatteRestore').disabled=!matte||busy||matteBusy;
  $('MatteCompare').textContent=compare?'显示抠图':'显示原图';
  $('Single').disabled=!source||!resolution||busy||matteBusy;$('Sheet').disabled=!source||!resolution||!capacity||busy||matteBusy||transparent;
  $('Single').textContent=transparent?'保存透明 PNG':'保存单张';
  $('ExportHint').textContent='可另存单张或合成图。冲印请选择实际尺寸，并关闭“适应页面”。';
  if(transparent)$('ExportHint').textContent='透明背景只用于单张 PNG；印版请选择底色。';
  if(source&&!resolution)$('ExportHint').textContent='裁切内像素不足或尺寸无效。请放宽裁切、降低尺寸 / DPI，或换照片。';
  checks();preview();
 }
 function reset(){setCrop(fit());marking=false;marked=[];$('Mark').setAttribute('aria-pressed','false');canvas.dataset.mark='false';render()}
 function fromControls(){if(!canFrame())return;const b=fit(),z=val('Zoom'),w=b.w/z,h=b.h/z;setCrop({w,h,x:(source.Width-w)*val('ShiftX')/100,y:(source.Height-h)*val('ShiftY')/100});render()}
 const locate=e=>{const box=canvas.getBoundingClientRect();return {x:((e.clientX-box.left)*canvas.width/box.width-view.x)/view.s,y:((e.clientY-box.top)*canvas.height/box.height-view.y)/view.s}};
 canvas.onpointerdown=e=>{
  if(!crop||!canFrame()||busy||!view)return;
  const d=locate(e);if(d.x<0||d.y<0||d.x>source.Width||d.y>source.Height)return;
  if(marking){
   marked.push(d);
   if(marked.length===1){msg('再点一下下巴最低处。');preview();return;}
   const [a,b]=marked;if(b.y-a.y<Math.max(8,source.Height*.02)){msg('下巴须明显低于头顶，请重新点头顶。',true);marked=[];preview();return;}
   landmarks={X:(a.x+b.x)/2,Crown:a.y,Chin:b.y,Width:0,Manual:true,Clipped:false};
   marking=false;marked=[];$('Mark').setAttribute('aria-pressed','false');canvas.dataset.mark='false';auto();render();return;
  }
  if(d.x<crop.x||d.y<crop.y||d.x>crop.x+crop.w||d.y>crop.y+crop.h)return;
  drag={x:d.x,y:d.y,cx:crop.x,cy:crop.y};canvas.setPointerCapture(e.pointerId);
 };
 canvas.onpointermove=e=>{if(!drag)return;const d=locate(e);setCrop({...crop,x:drag.cx+d.x-drag.x,y:drag.cy+d.y-drag.y});render()};
 canvas.onpointerup=canvas.onpointercancel=()=>{drag=null};
 async function load(f){
  if(!f)return;
  resetMatte();
  const v=++request;file=null;source=null;if(bitmap)bitmap.close();bitmap=null;landmarks=null;crop=null;marking=false;marked=[];canvas.dataset.mark='false';$('Mark').setAttribute('aria-pressed','false');busy=true;render();msg('正在本机读图、查找人物…');$('FileName').textContent=f.name;
  try{
   if(f.size>28*1024*1024)throw Error('照片超过 28 MiB，请使用较小的原图');
   const r=await fetch(api+'analyze',{method:'POST',body:f});if(!r.ok)throw Error((await r.text()).trim());
   const m=await r.json();if(v!==request)return;
   const im=await createImageBitmap(f,{imageOrientation:'from-image'});if(v!==request){im.close();return}
   if(im.width!==m.Width||im.height!==m.Height){im.close();throw Error('浏览器与解码器读取的方向不一致；请换用无旋转标记的原照')}
   bitmap=im;source=m;file=f;landmarks=m.Faces.length===1?m.Faces[0]:null;setCrop(fit());busy=false;msg(m.Width+' × '+m.Height+' 像素 · '+(m.Bytes/1024).toFixed(0)+' KB');render();if(canFrame())auto();
  }catch(e){if(v===request){busy=false;msg(e.message,true);render()}}
 }
 async function save(kind){
  if(!file||busy)return;
  const v=request,t=p(),c=framed(),d=dims();
  const q=new URLSearchParams({id:t.ID,kind,dpi:$('DPI').value,count:$('Count').value,paper:$('Paper').value});
  if(c)for(const [k,value] of Object.entries(c))q.set(k,String(value));
  if(d){q.set('w',String(d[0]));q.set('h',String(d[1]));q.set('unit',t.Unit);if($('Color').checked)q.set('color','1');}
  const body=useMatte()?matteBody():file;if(useMatte())q.set('background',$('Background').value);
  busy=true;render();msg('正在生成成品…');
  try{const r=await fetch(api+'export?'+q,{method:'POST',body});if(!r.ok)throw Error((await r.text()).trim());
   const data=await r.blob();if(v!==request)return;
   const url=URL.createObjectURL(data),a=document.createElement('a');a.href=url;
   a.download=decodeURIComponent(r.headers.get('content-disposition')?.split("UTF-8''")[1]||'证件照.jpg');document.body.appendChild(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),3000);msg('已生成 '+a.download+' · '+(data.size/1024).toFixed(0)+' KB');
  }catch(e){if(v===request)msg(e.message,true)}
  finally{if(v===request){busy=false;render();}}
 }
 function applyPreset(){const t=rawPreset(),u=t.Unit||'mm';
  applyTemplate(templateSelect()||(t.ID==='custom'?blankTemplate():{...t,Unit:u,Name:'',DPI:300,Center:50}));
 }
 $('Preset').onchange=()=>{applyPreset();reset();if(canFrame())auto();else if(source)msg('正在检查原照规格')};
 for(const k of ['W','H','HeadMin','HeadMax','TopMin','TopMax','Center'])$(k).onchange=()=>{reset();if(canFrame()&&landmarks)auto()};
 $('Unit').onchange=()=>{
  const t=p(),target=t.Unit,prev=unitBase;
  if(!prev||prev.unit===target)return;
  const current=snapshotUnit(prev.unit), before={...t,Unit:prev.unit};
  const fromError=templateError(before);
  const reject=reason=>{$('Unit').value=prev.unit;render();msg('未切换单位：'+reason+'；已保留原规格和取景。',true)};
  if((target!=='px'&&target!=='mm')||!Number.isInteger(t.DPI)||t.DPI<150||t.DPI>600){reject('请先填写 150–600 之间的整数 DPI');return}
  if(fromError){reject(fromError);return}
  const converted={}, origin={};
  for(const k of unitFields){
   // An actual edit anchors only its field. A changed DPI keeps the current native unit fixed.
   const source=prev.dpi===current.dpi&&prev.display[k]===current.display[k]?prev.origin[k]:current.origin[k];
   origin[k]=source;
   const v=Number(source.value);
   converted[k]=!source.value||source.unit===target?source.value:
    String(target==='px'?Math.round(v*t.DPI/25.4):Number((v*25.4/t.DPI).toFixed(2)));
  }
  const error=templateError({...t,...Object.fromEntries(unitFields.map(k=>[k,Number(converted[k])]))});
  if(error){reject(error);return}
  // Match the existing export crop check in source/idphoto_http.go.
  const c=framed();
  if(c&&Math.abs(c.cw-c.ch*Number(converted.W)/Number(converted.H))>1.01){reject('换算后的比例与现有取景框不匹配');return}
  for(const k of unitFields)$(k).value=converted[k];
  unitBase={unit:target,dpi:t.DPI,display:converted,origin};
  render();msg('已切换显示单位，取景未改变。');
 };
 $('SaveTemplate').onclick=()=>void changeTemplate('POST');$('RemoveTemplate').onclick=()=>void changeTemplate('DELETE');
 $('Choose').onclick=()=>$('File').click();
 $('File').onchange=()=>void load($('File').files[0]);
 $('Zoom').oninput=$('ShiftX').oninput=$('ShiftY').oninput=fromControls;
 $('Auto').onclick=auto;$('Reset').onclick=()=>{reset();msg('已恢复到最大取景范围，原图不变。')};
 $('Guides').onclick=()=>{guides=!guides;$('Guides').setAttribute('aria-pressed',String(guides));$('Guides').textContent='参考线：'+(guides?'开':'关');preview()};
 $('Mark').onclick=()=>{marking=!marking;marked=[];canvas.dataset.mark=String(marking);$('Mark').setAttribute('aria-pressed',String(marking));msg(marking?'请先点头顶，再点下巴。':'已取消标记');preview()};
 $('Paper').onchange=$('Count').oninput=$('DPI').oninput=render;
 $('DPI').onchange=()=>{if(unitBase&&unitBase.dpi!==val('DPI'))unitBase=snapshotUnit($('Unit').value);render()};
 $('Background').onchange=()=>{if(matte)compare=false;render()};
 $('Matte').onclick=matteRun;
 $('MatteCompare').onclick=()=>{compare=!compare;matteState(compare?'正在对照原图；保存将使用此原背景。':'正在预览抠图。');render()};
 $('MatteRestore').onclick=()=>{resetMatte();matteState('已恢复原背景。');render()};
 $('Single').onclick=()=>save('photo');$('Sheet').onclick=()=>save('sheet');
 window.zhuiguangIDPhotoUI=(op,a)=>{
  const state=()=>({app:'id-photo',status:$('Status').textContent,source:source?{width:source.Width,height:source.Height,faces:source.Faces.length}:null,preset:$('Preset').value,template:templateInput(),crop:framed(),paper:$('Paper').value,count:val('Count'),color:$('Color').checked,background:useMatte()?$('Background').value:'original',guides,busy:busy||matteBusy});
  if(op==='state')return state();
  if(op==='preview'){
   if(!source||!bitmap||!crop)throw Error('先在证件照窗口打开照片。');
   const b=document.createElement('canvas'),s=Math.min(1,384/Math.max(crop.w,crop.h));
   b.width=Math.max(1,Math.round(crop.w*s));b.height=Math.max(1,Math.round(crop.h*s));
   paintPhoto(b.getContext('2d',{alpha:false}),crop,0,0,b.width,b.height);
   return {preview:{mimeType:'image/jpeg',data:b.toDataURL('image/jpeg',.78).split(',')[1]}};
  }
  if(!source||busy||!a||typeof a!=='object')throw Error('先打开照片并等当前操作完成。');
  const ok=(n,l,h)=>typeof n==='number'&&Number.isFinite(n)&&n>=l&&n<=h;
  if(op==='photo-crop'){
   const [x,y,w,h]=['x','y','w','h'].map(k=>a[k]),d=dims();
   if(!d||!ok(w,2,source.Width)||!ok(h,2,source.Height)||!ok(x,0,source.Width-w)||!ok(y,0,source.Height-h)||Math.abs(w-h*d[0]/d[1])>1)throw Error('裁切须在原图内，并保持选定成片比例。');
   setCrop({x,y,w,h});msg('已按指定框取景。');render();return state();
  }
  if(op==='photo-mark'){
   const {centerX,crownY,chinY}=a;
   if(!ok(centerX,0,source.Width)||!ok(crownY,0,source.Height)||!ok(chinY,crownY+Math.max(8,source.Height*.02),source.Height))throw Error('请在图内提供横向中心、头顶和下巴像素。');
   landmarks={X:centerX,Crown:crownY,Chin:chinY,Width:0,Manual:true,Clipped:false};auto();render();return state();
  }
  throw Error('此操作不适用于证件照窗口。');
 };
 (async()=>{
  try{
   const spec=await fetch(api+'presets');if(!spec.ok)throw Error('无法加载证件规格');
   presets=await spec.json();
   const saved=await fetch(api+'templates');
   if(!saved.ok)msg('已加载自带规格；保存的模板读取失败。',true);
   else templates=await saved.json();
   showOptions('custom');applyPreset();render();
   try{matteAvailable=!!(await fetch(api+'engine/available').then(r=>r.json())).available}catch{}
   if(!matteAvailable)matteState('此安装包未包含本机抠图组件，可继续裁切和排版。');render();
  }catch(e){msg(e.message,true)}
 })();
})();
