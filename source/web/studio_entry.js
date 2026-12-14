/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
(()=> {
 const base=location.pathname.replace(/[^/]*$/,'');
 const bridge = new BroadcastChannel("zhuiguang-studio:"+base);
 function openStudio(set,viewMode){
  const child=window.open('studio.html#'+viewMode,'ZhuiguangStudio','popup,width=1300,height=840');
  if(child)child.focus();
  if(!child){window.alert("浏览器拦截了工作台窗口，请允许本机弹出窗口。");return;}
  if(!set.length)return;
  fetch('api/studio').then(r=>r.json()).then(v=>fetch('api/studio',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({op:'add',expected:v.revision,request:crypto.randomUUID(),paths:set})})).then(async r=>{if(!r.ok)throw Error((await r.text()).trim()); bridge.postMessage({mode:viewMode,refresh:true});}).catch(e=>{bridge.postMessage({error:e.message});window.alert('没有送入工作台：'+e.message);});
 }
 function paths(){const picked=[...st.picked];if(picked.length)return picked;if(v.f?.path)return [v.f.path];if(st.active?.path&&st.active.kind!=='folder')return [st.active.path];return []}
 document.getElementById('studio-open').addEventListener('click',()=>{const p=paths();openStudio(p,p.length>1?'layout':'edit')});
 window.zhuiguangSendToLayout=f=>openStudio(st.picked.size?[...st.picked]:f?.path?[f.path]:paths(),'layout');
})();
