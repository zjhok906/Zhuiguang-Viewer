const A=require('node:assert/strict'),{chromium}=require('playwright'),{spawn}=require('child_process'),{once}=require('events'),fs=require('fs'),os=require('os'),path=require('path'),{createHash}=require('crypto');
(async()=>{
 const [source,shot]=process.argv.slice(2), before=createHash('sha256').update(fs.readFileSync(source)).digest('hex');
 const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'zg-id-matte-'));
 const p=spawn(process.env.ZG_BIN,['--serve','--folder',tmp],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(tmp,'prefs')}});
 let browser;
 try{
  const root=(await once(p.stdout,'data'))[0].toString().trim();
  browser=await chromium.launch({executablePath:process.env.ZG_CHROME,headless:true,args:process.platform==='win32'?[]:['--no-sandbox']});
  const page=await browser.newPage({viewport:{width:1280,height:900}});const external=[],errors=[];
  page.on('request',r=>{if(!r.url().startsWith(root))external.push(r.url())});
  page.on('pageerror',e=>errors.push(e.message));
  await page.goto(root+'idphoto.html');await page.waitForSelector('#idPreset option[value="custom"]',{state:'attached'});
  await page.locator('#idFile').setInputFiles(source);
  await page.waitForFunction(()=>document.getElementById('idStatus').textContent.startsWith('已按单人面部自动取景'));
  await page.locator('#idMatteTools summary').click();
  const starts=Date.now();await page.locator('#idMatte').click({timeout:7000});
  try{await page.waitForFunction(()=>/^已生成预览/.test(document.querySelector('#idMatteStatus').textContent),null,{timeout:38000})}
  catch(e){console.error('Matte error:',await page.locator('#idMatteStatus').innerText(),'page errors:',errors);throw e;}
  const elapsed=Date.now()-starts;
  await page.locator('#idDPI').fill('150');
  await page.locator('#idBackground').selectOption('#438edb');
  const save=async s=>{const d=page.waitForEvent('download');await page.locator(s).click();return d;};
  const blue=await save('#idSingle');A.match(blue.suggestedFilename(),/\.jpg$/);A.equal(fs.readFileSync(await blue.path()).readUInt16BE(),0xffd8);
  if(shot)await page.screenshot({path:shot,fullPage:true});
  await page.locator('#idBackground').selectOption('transparent');A.equal(await page.locator('#idSheet').isDisabled(),true);
  const alpha=await save('#idSingle');A.match(alpha.suggestedFilename(),/\.png$/);
  const img=fs.readFileSync(await alpha.path());A.equal(img.readUInt32BE(16),195);A.equal(img.readUInt32BE(20),283);A.equal(img[25],6);
  await page.locator('#idMatteCompare').click();
  A.equal(await page.locator('#idSheet').isEnabled(),true);
  A.match((await save('#idSingle')).suggestedFilename(),/\.jpg$/);
  await page.locator('#idMatteCompare').click();A.equal(await page.locator('#idSheet').isDisabled(),true);
  await page.locator('#idMatteRestore').click();A.match(await page.locator('#idMatteStatus').innerText(),/已恢复/);
  A.equal(await page.locator('#idSheet').isEnabled(),true);
  A.deepEqual(external,[]);A.deepEqual(errors,[]);
  A.equal(createHash('sha256').update(fs.readFileSync(source)).digest('hex'),before);
  console.log(JSON.stringify({pass:'local MODNet, blue JPEG, transparent PNG exact dimensions, original restore, no network/source change',elapsed}));
 }finally{await browser?.close();p.kill();if(p.exitCode===null&&!p.signalCode)await once(p,'exit');fs.rmSync(tmp,{recursive:true,force:true});}
})().catch(e=>{console.error(e);process.exitCode=1});
