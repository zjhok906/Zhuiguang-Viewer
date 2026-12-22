/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
/* QA-only: Run against the PE extracted from the candidate portable ZIP. */
'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {once} = require('node:events');
const {spawn} = require('node:child_process');
const {createHash} = require('node:crypto');
const {chromium} = require('playwright');
const sum = p => createHash('sha256').update(fs.readFileSync(p)).digest('hex');

function launchURL(app, ms=7000) {
  return new Promise((resolve,reject)=>{
    let stdout='';
    const clean=()=>{
      clearTimeout(timer);
      app.stdout.off('data', onData);
      app.off('exit', onExit);
      app.off('error', onError);
    };
    const fail=err=>{ clean(); reject(err); };
    const onExit=code=>fail(Error('application exited before reporting its local URL: '+code));
    const onError=err=>fail(err);
    const onData=x=>{
      stdout+=x.toString('utf8');
      const url=stdout.match(/http:\/\/127\.0\.0\.1:\d+\/[a-z0-9]+\//i)?.[0];
      if(url){clean();resolve(url);}
    };
    const timer=setTimeout(()=>fail(Error('timed out waiting for the local application URL')),ms);
    app.stdout.on('data',onData);
    app.once('exit',onExit);
    app.once('error',onError);
  });
}
(async () => {
  const exe = path.resolve(process.env.ZG_BIN);
  const edge = path.resolve(process.env.ZG_TEST_EDGE);
  const control = path.resolve(process.argv[2]);
  assert.equal(sum(exe), process.env.ZG_BIN_SHA256, 'unexpected executable');
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'zg-psd-mixed-'));
  const W = 3072, H = 2048, color = [231,41,79];
  const name = 'known-3072x2048.psd';
  const psd = path.join(temp, name), jpg = path.join(temp, 'control.jpg');
  const header = Buffer.alloc(40);
  header.write('8BPS'); header.writeUInt16BE(1, 4); header.writeUInt16BE(3, 12);
  header.writeUInt32BE(H,14); header.writeUInt32BE(W,18);
  header.writeUInt16BE(8,22); header.writeUInt16BE(3,24);
  fs.writeFileSync(psd, Buffer.concat([header,...color.map(c=>Buffer.alloc(W*H,c))]));
  fs.copyFileSync(control,jpg);
  const original = [sum(psd),sum(jpg)];
  let browser, app;
  try {
    app = spawn(exe, ['--serve','--folder',temp], {
      env:{...process.env, ZHUIGUANG_REBUILD_CONFIG:path.join(temp,'prefs')}
    });
    const root = await launchURL(app);
    browser = await chromium.launch({executablePath:edge,headless:true});
    const p = await browser.newPage({viewport:{width:1280,height:840}});
    await p.goto(root);
    const checkImage = async arg => p.evaluate(async a => {
      const r = a.path && await fetch('api/image?'+new URLSearchParams({p:a.path,s:'0'}));
      if (r && !r.ok) throw Error('preview HTTP '+r.status);
      const blob = r ? await r.blob() :
        new Blob([Uint8Array.from(atob(a.base64),c=>c.charCodeAt(0))],{type:'image/png'});
      const b = await createImageBitmap(blob);
      const cx = new OffscreenCanvas(1,1).getContext('2d');
      try {
        cx.drawImage(b,20,20,1,1,0,0,1,1);
        return {w:b.width,h:b.height,px:[...cx.getImageData(0,0,1,1).data],
          kind:r?.headers.get('X-Image-Source')};
      } finally { b.close(); }
    },arg);
    const sizeColor = d => {
      assert.deepEqual([d.w,d.h],[W,H]);
      assert.ok(d.px.slice(0,3).every((x,i)=>Math.abs(x-color[i])<=6), JSON.stringify(d));
    };
    const single = await checkImage({path:psd});
    assert.equal(single.kind,'psd-merged');
    sizeColor(single);
    const tile = n => p.locator('.tile').filter({has:p.getByText(n,{exact:true})}).first();
    await tile(name).click();
    await tile('control.jpg').click({modifiers:['Control']});
    await p.keyboard.press('Control+f');
    await p.locator('#batch-format').selectOption('png');
    await p.locator('#batch-output').fill('PSD-export');
    await p.locator('#batch-preview').click();
    await p.waitForFunction(()=>!document.querySelector('#batch-run').disabled);
    await p.locator('#batch-run').click();
    await p.waitForFunction(()=>/^成功 2 项/.test(document.querySelector('#batch-status').innerText),
      null,{timeout:120000});
    const dest = path.join(temp,'PSD-export');
    assert.deepEqual(fs.readdirSync(dest).sort(),['control.png','known-3072x2048.png']);
    for (const [name,w,h] of [['known-3072x2048.png',W,H],['control.png',1600,2300]]) {
      const b = fs.readFileSync(path.join(dest,name));
      assert.equal(b.subarray(0,8).toString('hex'),'89504e470d0a1a0a');
      assert.deepEqual([b.readUInt32BE(16),b.readUInt32BE(20)],[w,h]);
      const back = await checkImage({base64:b.toString('base64')});
      assert.deepEqual([back.w,back.h],[w,h]);
      if(w===W) sizeColor(back);
    }
    assert.deepEqual([sum(psd),sum(jpg)],original);
    assert.equal(sum(exe),process.env.ZG_BIN_SHA256);
    console.log(JSON.stringify({qa:'native PSD+JPEG batch',preview:single,images:2,sourceUnchanged:true}));
  } finally {
    await browser?.close();
    if(app && app.exitCode===null && app.pid) { const exited=once(app,'exit'); app.kill(); await exited; }
    fs.rmSync(temp,{recursive:true,force:true});
  }
})().catch(e=>{console.error(e);process.exitCode=1});
