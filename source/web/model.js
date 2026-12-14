/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
(() => {
'use strict';
const b=id=>document.getElementById('model-'+id);
const ui=b('dialog'), chat=b('chat'), component=b('component'), fallback=b('fallback');
const settings=b('settings');
const names=b('names'),preview=b('preview'),prompt=b('prompt'),recipient=b('recipient'),lab=b('feedback'),info=b('result');
let shownRun='',activeRun='',busy=false,opening=false,lastPref={},interval=0,consented='',historyKey='',dismissed=false;
const update=(text,error=false)=>{lab.textContent=text;lab.dataset.error=String(error);if(error&&chat.open)info.textContent=text};
customElements.whenDefined('deep-chat').then(()=>{
component.textInput={disabled:true};
component.inputAreaStyle={display:'none'};
component.connect={handler:(_body,sig)=>sig.onResponse({error:'请使用追光的任务输入框。'})};
component.chatStyle={width:'100%',height:'100%',border:'0',background:'transparent'};
component.messageStyles={default:{shared:{bubble:{fontFamily:'system-ui',fontSize:'14px'}}}};
if(chat.open)paintHistory();
});

async function request(leaf,body){
 const r=await fetch('api/model/'+leaf,body===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
 if(!r.ok)throw Error((await r.text()).trim());return r.json();
}
const labels={running:'运行中',stopping:'正在停止',done:'已结束',stopped:'已停止',error:'未完成'};
const preset={
 openai:['https://api.openai.com/v1',''],
 deepseek:['https://api.deepseek.com/v1','deepseek-chat'],
 ollama:['http://127.0.0.1:11434/v1',''],
 lmstudio:['http://127.0.0.1:1234/v1','']
};
function paint(pref){
 lastPref=pref;b('endpoint').value=pref.endpoint||'';b('id').value=pref.model||'';b('key').value='';
 b('key').placeholder=pref.sessionKey?'本次会话已提供；留空保留':'可选，仅在当前运行中使用';
 b('chat-provider').textContent=pref.endpoint?(pref.model+' · '+new URL(pref.endpoint).hostname):'还没配置模型';
 recipient.textContent=pref.endpoint?('当前服务：'+pref.endpoint+'  ·  '+pref.model):'还没有选定服务。';
}
function display(r){
 const running=r?.status==='running'||r?.status==='stopping';
 b('stop').disabled=!running;b('start').disabled=busy||running;b('save').disabled=busy||running;b('check').disabled=busy||running;
 if(!r){info.textContent='还没有运行任务。';return}
 const parts=[labels[r.status]||r.status,'本机成功回执：'+r.completed+' 次',r.detail,r.answer?'模型回复：\n'+r.answer:''].filter(Boolean);
 info.textContent=parts.join('\n');
 if(activeRun===r.id){
  const footer=document.getElementById('status');
  if(footer)footer.textContent=running?'模型正在操作追光；从「选项 → 模型设置」查看或停止。':'模型'+labels[r.status]+'，可在「选项 → 模型设置」查看结果。';
  if(!running&&shownRun!==r.id){
   shownRun=r.id;activeRun='';
   if(!dismissed&&!chat.open&&!ui.open)showChat();
  }
 }
}
async function paintHistory(){
 const h=await request('chat');
 const turns=h.turns||[];
 const combined=turns.flatMap(t=>[
  {role:'user',text:t.prompt},
  ...((t.answer||t.detail)&&t.status!=='running'?[{role:'ai',text:t.answer||t.detail}]:[])
 ]);
 const key=JSON.stringify(combined);
 if(key===historyKey)return;
 if(typeof component.addMessage==='function'&&typeof component.clearMessages==='function'){
  try{component.clearMessages(false);for(const m of combined)component.addMessage(m);component.hidden=false;fallback.hidden=true;historyKey=key;return;}
  catch(_){/* show a readable fallback while the web component initializes */}
 }
 const f=document.createDocumentFragment();
 for(const m of combined){const p=document.createElement('p');p.className=m.role==='user'?'sender':'model';p.textContent=m.text;f.append(p);}
 if(!combined.length){const p=document.createElement('p');p.textContent='可以直接说想做什么。例：把当前选片送入工作台，先检查裁切。';f.append(p);}
 fallback.replaceChildren(f);fallback.scrollTop=fallback.scrollHeight;component.hidden=true;fallback.hidden=false;
}
async function step(){
 try{display(await request('run'));if(chat.open)await paintHistory();}catch(e){if(ui.open||chat.open)update(e.message,true);}
}
window.zhuiguangOpenModel=async function(){
 if(ui.open||opening)return;
 opening=true;names.checked=false;preview.checked=false;
 try{paint(await request('settings'));await step();update('');ui.showModal();}
 catch(e){update(e.message,true);ui.showModal();}
 finally{opening=false;}
};
window.zhuiguangOpenModelChat=async function(){
 if(ui.open)ui.close();
 dismiss(false);
 if(!chat.open)showChat();
 try{paint(await request('settings'));await step();}
 catch(e){update(e.message,true)}
 prompt.focus();
};
function dismiss(v){dismissed=v;}
function adjustDock(flag){
 document.documentElement.classList.toggle('model-docked',flag);
 requestAnimationFrame(()=>window.dispatchEvent(new Event('resize')));
}
function showChat(){chat.show();adjustDock(true);}
chat.addEventListener('close',()=>adjustDock(false));

b('settings-chat').onclick=e=>{if(e.isTrusted)window.zhuiguangOpenModelChat()};
b('chat-settings').onclick=e=>{if(e.isTrusted){chat.close();window.zhuiguangOpenModel()}};
b('chat-close').onclick=e=>{if(e.isTrusted){dismiss(true);chat.close()}};
b('chat-new').onclick=async e=>{
 if(!e.isTrusted||busy||!confirm('开始新对话？清空这次聊天，不影响照片或作业。'))return;
 try{await request('chat',{clear:true});historyKey='';await step();}
 catch(e){update(e.message,true)}
};
b('preset').onchange=()=>{
 const a=preset[b('preset').value];
 if(a){b('endpoint').value=a[0];b('id').value=a[1];b('key').value='';update('填写正确型号后保存。不同模型需要支持工具调用。');}
};
settings.onsubmit=async e=>{
 e.preventDefault();
 if(!e.isTrusted||busy)return;busy=true;
 try{
  const saved=await request('settings',{endpoint:b('endpoint').value,model:b('id').value,key:b('key').value});
  paint(saved);update('已保存地址和型号。密钥只保留在内存，退出即清除。');
 }catch(e){update(e.message,true)}finally{busy=false;await step();}
};
b('clear').onclick=async e=>{
 if(!e.isTrusted||busy||!lastPref.endpoint)return;
 busy=true;
 try{paint(await request('settings',{endpoint:lastPref.endpoint,model:lastPref.model,clearKey:true}));update('已清除本次会话密钥。');}
 catch(e){update(e.message,true)}finally{busy=false;await step()}
};
b('check').onclick=async e=>{
 if(!e.isTrusted||busy)return;
 if(!lastPref.endpoint){update('请先保存模型地址和型号。',true);return;}
 if(!confirm('向 '+lastPref.endpoint+' 发一条不含照片和文件资料的工具调用测试？外部服务可能按使用量收费。'))return;
 busy=true;update('正在测试连接和工具调用…');await step();
 try{await request('check',{});update('连接成功，已验证这台模型会调用工具。')}
 catch(e){update(e.message,true)}finally{busy=false;await step()}
};
async function send(e){
 if(!e.isTrusted||busy)return;
 if(!lastPref.endpoint||!prompt.value.trim()){update('先保存模型设置并输入任务。',true);return;}
 const previewConsent=preview.checked,nameConsent=names.checked;
 if(consented!==lastPref.endpoint||nameConsent||previewConsent){
  if(!confirm('任务与本次对话上下文将发送给 '+lastPref.endpoint+'。\n文件名：'+(nameConsent?'允许':'不发送')+'；照片预览：'+(previewConsent?'允许':'不发送')+'。外部模型可能计费。是否开始？'))return;
  consented=lastPref.endpoint;
 }
 busy=true;
 try{
  const s=await fetch('api/app-status?target=viewer').then(r=>r.json());
  if(!s.assistant){
   const r=await fetch('api/studio',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({op:'assistant',enabled:true,expected:s.revision,request:crypto.randomUUID()})});
   if(!r.ok)throw Error((await r.text()).trim());
  }
  const run=await request('run',{op:'start',prompt:prompt.value.trim(),shareNames:nameConsent,sharePreview:previewConsent,confirmed:true});
  activeRun=run.id;prompt.value='';names.checked=false;preview.checked=false;display(run);update('');
 }catch(e){update(e.message,true)}finally{busy=false;await step()}
}
b('start').onclick=send;
prompt.addEventListener('keydown',e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing){e.preventDefault();send(e)}});
b('stop').onclick=async e=>{
 if(!e.isTrusted)return;
 try{display(await request('run',{op:'stop'}));update('已停止继续发送模型请求。');}
 catch(e){update(e.message,true)}
};
b('copy').onclick=async e=>{
 if(!e.isTrusted)return;
 const p=await request('ide');
 const t='[mcp_servers.zhuiguang]\ncommand = '+JSON.stringify(p.executable)+'\nargs = ["--studio-mcp"]';
 b('snippet').value=t;
 try{await navigator.clipboard.writeText(t);update('已复制本机 MCP 配置；没有修改 IDE。')}
 catch{b('snippet').select();update('浏览器没能写剪贴板，配置已放在下方文本框。')}
};
b('close').onclick=e=>{if(e.isTrusted)ui.close();};
interval=setInterval(()=>{if(ui.open||chat.open||activeRun)step()},950);
window.addEventListener('pagehide',()=>clearInterval(interval));
})();
