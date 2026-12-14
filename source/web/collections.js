/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
'use strict';
{
 const d=$('collections-dialog'), selector=$('collections-album'), status=$('collections-status');
 let data={favorites:[],albums:[]}, busy=false, loaded=false;
 const selected=()=>v.f?[v.f.path]:st.list?.photos.filter(x=>st.picked.has(x.path)).map(x=>x.path)||[];
 const marked=()=>[...currentPicks()?.keys()||[]];
 const album=()=>data.albums.find(x=>x.name===selector.value);
 const button=(label,style,handler)=>{const b=el('button',style,label);b.type='button';b.onclick=handler;b.disabled=busy;return b};
 function row(host,path,label,open,remove,style){
  const r=el('div','collection-row');const link=button(label,style,open);link.title=path;
  const x=button('移除','collection-remove',remove);x.setAttribute('aria-label','移除 '+label);
  r.append(link,x);host.append(r);
 }
 function paint(target=selector.value){
  const fav=$('collections-favorites'), photos=$('collections-photos');fav.replaceChildren();photos.replaceChildren();selector.replaceChildren();
  for(const a of data.albums){const o=el('option','',a.name);o.value=a.name;selector.append(o)}
  if(data.albums.some(a=>a.name===target))selector.value=target;
  const a=album();
  for(const path of data.favorites)row(fav,path,pathParts(path).at(-1)||path,()=>openPlace(path),()=>change({op:'favorite-remove',path},'已移除文件夹快捷方式'),'collection-open-folder');
  for(const path of a?.paths||[])row(photos,path,pathParts(path).at(-1)||path,()=>openPlace(path.replace(/[^\\/]+$/u,''),path),()=>change({op:'album-remove',album:a.name,path},'已移出相册，原图未改'),'collection-open-photo');
  if(!fav.children.length)fav.append(el('small','',loaded?'还没有收藏的文件夹':''));
  if(!photos.children.length)photos.append(el('small','',loaded?(a?'这个相册还没有照片':'先新建一个相册'):''));
  $('collections-favorite-add').disabled=busy||!loaded||!st.list?.path;
  $('collections-create').disabled=busy||!loaded;
  $('collections-album-delete').disabled=busy||!a;
  $('collections-add-selection').disabled=busy||!a||!selected().length;
  $('collections-add-marks').disabled=busy||!a||!marked().length;
  selector.disabled=busy||!data.albums.length;
 }
 async function openPlace(dir,path){
  if(busy)return;busy=true;paint();status.textContent='正在打开…';
  try{
   if(!await openDir(dir))throw Error(path?'原图所在文件夹找不到，保留相册记录。':'收藏的文件夹已找不到，保留记录。');
   if(path){
    const f=st.list.photos.find(x=>x.path===path||(/^[a-z]:/i.test(path)&&x.path.toLowerCase()===path.toLowerCase()));
    if(!f)throw Error('原图已移走或改名，保留相册记录。');
    if(reviewPicks)togglePickReview();
    $('search').value='';draw();d.close();view(f);
   }else{d.close();$('browser').focus({preventScroll:true})}
  }catch(e){status.textContent=e.message}
  finally{busy=false;paint()}
 }
 async function change(input,success){
  if(busy||!loaded)return false;busy=true;paint();status.textContent='正在保存…';
  try{
   const r=await fetch('api/collections',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(input)});
   if(!r.ok)throw Error((await r.text()).trim());
   const target=input.op==='album-create'?input.album.trim():selector.value;
   data=await r.json();status.textContent=success;busy=false;paint(target);return true;
  }catch(e){status.textContent=e.message;busy=false;paint();return false}
 }
 $('collections-open').onclick=async()=>{
  if(d.open||busy)return;
  busy=true;status.textContent='正在读取…';d.showModal();paint();
  try{data=await get('collections');loaded=true;status.textContent=''}
  catch(e){loaded=false;data={favorites:[],albums:[]};status.textContent=e.message}
  finally{busy=false;paint()}
 };
 $('collections-close').onclick=()=>{if(!busy)d.close()};
 d.addEventListener('cancel',e=>{if(busy)e.preventDefault()});
 selector.onchange=()=>{paint();status.textContent=''};
 $('collections-favorite-add').onclick=()=>change({op:'favorite-add',path:st.list.path},'已收藏当前文件夹');
 $('collections-form').onsubmit=async e=>{
  e.preventDefault();const field=$('collections-name');
  if(await change({op:'album-create',album:field.value},'相册已建立'))field.value='';
 };
 $('collections-album-delete').onclick=()=>{const a=album();if(a&&confirm('删除相册「'+a.name+'」？原照片不会删除。'))change({op:'album-delete',album:a.name},'已删除相册，原照片未改')};
 $('collections-add-selection').onclick=()=>{const a=album();if(a)change({op:'album-add',album:a.name,paths:selected()},'当前选中的照片已加入相册')};
 $('collections-add-marks').onclick=()=>{const a=album();if(a)change({op:'album-add',album:a.name,paths:marked()},'空格标记的照片已加入相册')};
 window.zhuiguangCollection=async arg=>{
  if(!d.open)await $('collections-open').onclick();
  const mode=typeof arg==='string'?arg:arg?.mode;
  if(mode==='state'||!mode)return {favorites:data.favorites,albums:data.albums,selected:selector.value};
  if(!loaded||busy)throw Error('收藏还没读取完成。');
  const name=arg.name||selector.value;
  if(mode==='select'&&data.albums.some(a=>a.name===name)){selector.value=name;paint();return {selected:name};}
  if(mode==='open-favorite'&&data.favorites.includes(arg.path)){await openPlace(arg.path);return {directory:st.list?.path};}
  if(mode==='open-photo'&&data.albums.find(a=>a.name===name)?.paths.includes(arg.path)){await openPlace(arg.path.replace(/[^\\/]+$/u,''),arg.path);return {photo:v.f?.name};}
  const calls={
   'add-favorite':()=>change({op:'favorite-add',path:st.list?.path},'已收藏当前文件夹'),
   'remove-favorite':()=>data.favorites.includes(arg.path)&&change({op:'favorite-remove',path:arg.path},'已移除'),
   'create':()=>change({op:'album-create',album:arg.name},'相册已建立'),
   'remove':()=>data.albums.some(a=>a.name===name)&&change({op:'album-delete',album:name},'已移除相册，原图未改'),
   'add-selection':()=>change({op:'album-add',album:name,paths:selected()},'照片已加入'),
   'add-marks':()=>change({op:'album-add',album:name,paths:marked()},'选片已加入'),
   'remove-photo':()=>data.albums.find(a=>a.name===name)?.paths.includes(arg.path)&&change({op:'album-remove',album:name,path:arg.path},'已移出相册，原图未改')
  };
  if(!Object.hasOwn(calls,mode)||!await calls[mode]())throw Error(status.textContent||'收藏操作没有完成。');
  return {favorites:data.favorites,albums:data.albums,selected:selector.value};
 };

}
