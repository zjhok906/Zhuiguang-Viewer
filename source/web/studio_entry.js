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
