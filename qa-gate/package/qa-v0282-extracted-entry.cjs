'use strict';
// QA only. Launch the real EXE from the final ZIP extraction; do not change registry associations.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const os=require('node:os');
const {createHash}=require('node:crypto');
const {spawn}=require('node:child_process');
const {once}=require('node:events');
const {chromium}=require('playwright');

function localhostLaunch(proc, ms=12000) {
  return new Promise((ok,no)=>{
    let all='';
    const cleanup=()=>{clearTimeout(timer);proc.stdout.off('data',data);proc.off('exit',exit);proc.off('error',fail);};
    const fail=e=>{cleanup();no(e);};
    const exit=n=>fail(Error('Program exited before local start, exit='+n));
    const data=b=>{
      all+=b.toString('utf8');
      const url=all.match(/http:\/\/127\.0\.0\.1:\d+\/[a-z0-9]+\//i)?.[0];
      if(url){cleanup();ok(url);}
    };
    const timer=setTimeout(()=>fail(Error('Local entry URL did not appear')),ms);
    proc.stdout.on('data',data);
    proc.once('exit',exit);
    proc.once('error',fail);
  });
}
(async()=>{
  const bin=fs.realpathSync(process.env.ZG_BIN);
  const extracted=fs.realpathSync(process.env.ZG_FINAL_EXTRACT);
  assert.equal(path.dirname(bin),extracted);
  assert.equal(path.basename(bin),'追光看图.exe');
  assert.equal(createHash('sha256').update(fs.readFileSync(bin)).digest('hex'),process.env.ZG_BIN_SHA256);
  const temp=fs.mkdtempSync(path.join(os.tmpdir(),'zg-v0282-narrow-'));
  fs.copyFileSync(process.argv[2],path.join(temp,'photo.jpg'));
  let browser, proc;
  try{
    proc=spawn(bin,['--serve','--folder',temp],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(temp,'prefs')}});
    const url=await localhostLaunch(proc);
    browser=await chromium.launch({executablePath:process.env.ZG_CHROME,headless:true});
    const p=await browser.newPage({viewport:{width:1440,height:960}});
    await p.goto(url);
    const credit=p.locator('#project-attribution');
    await credit.waitFor({state:'visible'});
    await credit.scrollIntoViewIfNeeded();
    const plain=await credit.innerText();
    assert.ok(plain.includes('追光看图原创：张加辉（加辉影像）'));
    assert.ok(plain.includes('zhang_906@outlook.com'));
    assert.equal(await credit.getByText('追光看图原创：张加辉（加辉影像）').getAttribute('href'),
      'https://github.com/zjhok906/Zhuiguang-Viewer');
    assert.equal(await credit.getByText('zhang_906@outlook.com').getAttribute('href'),
      'mailto:zhang_906@outlook.com');
    await p.locator('.tile').filter({has:p.getByText('photo.jpg',{exact:true})}).first().waitFor({state:'visible'});
    console.log(JSON.stringify({entry:'final ZIP reopened PE --serve', localPhoto:true, visibleCPALAttribution:true,
      noClaims:'no Windows shell/double-click/default association, no external model'}));
  }finally{
    await browser?.close();
    if(proc?.pid&&proc.exitCode===null){const ended=once(proc,'exit');proc.kill();await ended;}
    fs.rmSync(temp,{recursive:true,force:true});
  }
})().catch(e=>{console.error(e);process.exitCode=1;});
