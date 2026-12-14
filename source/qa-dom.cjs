/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
const {JSDOM,VirtualConsole}=require('/tmp/qinglan-dom/node_modules/jsdom'),{spawn}=require('node:child_process'),fs=require('node:fs'),assert=require('node:assert/strict');
const p=spawn('./out/qinglan',['-serve','-folder','/tmp/qinglan-raw/相片 & 样本'],{stdio:['ignore','pipe','inherit']});
const getBase=new Promise(r=>p.stdout.once('data',b=>r(b.toString().trim())));
async function check(fn){for(let j=0;j<100;j++){if(fn())return;await new Promise(r=>setTimeout(r,40))}throw Error('timed out: '+fn)}
(async()=>{
 const base=await getBase;
 const errors=[], attempted=[];
 const con=new VirtualConsole;con.on('jsdomError',e=>errors.push(String(e)));
 const dom=new JSDOM(fs.readFileSync('web/index.html','utf8'),{url:base,runScripts:'outside-only',pretendToBeVisual:true,virtualConsole:con});
 const {window:w}=dom, doc=w.document, $=n=>doc.getElementById(n);
 w.fetch=(input,opts)=>{const url=new URL(input,w.location);attempted.push(url.href);return fetch(url,opts)};
 w.IntersectionObserver=class{observe(){} unobserve(){} disconnect(){}};
 w.HTMLElement.prototype.scrollIntoView=()=>{};
 Object.defineProperty($('canvas'),'clientWidth',{value:1160});Object.defineProperty($('canvas'),'clientHeight',{value:655});
 w.eval(fs.readFileSync('web/app.js','utf8'));
 let key=k=>doc.activeElement.dispatchEvent(new w.KeyboardEvent('keydown',{key:k,bubbles:true}));
 let tile=n=>doc.querySelector('.tile[aria-label="'+n+'"]');
 await check(()=>$('title').textContent==='相片 & 样本');
 tile('风景2.jpg').click();
 assert.equal($('selected').textContent,'风景2.jpg');
 const binary=await w.fetch($('preview').src);assert.equal(binary.status,200);assert.equal(binary.headers.get('content-type'),'image/jpeg');
 $('preview').dispatchEvent(new w.Event('load'));assert.equal($('preview').hidden,false);
 key('Enter');assert.equal($('name').textContent,'风景2.jpg');
 key('ArrowRight');assert.equal($('name').textContent,'风景5.jpg');
 const big=$('big');Object.defineProperty(big,'naturalWidth',{value:1520});Object.defineProperty(big,'naturalHeight',{value:920});
 big.dispatchEvent(new w.Event('load'));
 assert.equal(big.hidden,false);key('1');assert.equal($('zoom').textContent,'100%');key('r');assert.match(big.style.transform,/rotate\(90deg\)/);
 key('Escape');assert.equal($('viewer').hidden,true);assert.ok(tile('风景5.jpg').classList.contains('sel'));
 $('list').click();assert.ok(doc.querySelector('.columns'));$('search').value='10.jpg';$('search').dispatchEvent(new w.Event('input'));
 assert.equal(doc.querySelectorAll('.tile').length,1);assert.ok(tile('风景10.jpg'));
 $('search').value='';$('search').dispatchEvent(new w.Event('input'));tile('01-旅行').dispatchEvent(new w.MouseEvent('dblclick',{bubbles:true}));
 await check(()=>$('title').textContent==='01-旅行');$('back').click();await check(()=>$('title').textContent==='相片 & 样本');
 $('path').value='/tmp/qinglan-raw/sets';$('go').click();await check(()=>$('title').textContent==='sets');
 tile('样片.CR3').dispatchEvent(new w.MouseEvent('dblclick',{bubbles:true}));assert.match($('type').textContent,/内嵌预览/);
 assert.equal((await w.fetch(big.src)).status,200);
 assert.ok(attempted.every(x=>x.startsWith(base)));assert.deepEqual(errors,[]);
 console.log('PASS: actual frontend JS against running API in a simulated DOM: local path, selection, list, sorter/filter, Enter, next, zoom, rotate, Esc, back, and RAW preview. Not a visual or Windows run.');
 dom.window.close();
})().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>p.kill());
