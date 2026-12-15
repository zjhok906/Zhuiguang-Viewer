const assert=require('node:assert/strict'), fs=require('node:fs'),os=require('node:os'),path=require('node:path');
const {once}=require('node:events'),{spawn}=require('node:child_process'),{chromium}=require('playwright');
(async()=>{
 const W=3072,H=2048,temp=fs.mkdtempSync(path.join(os.tmpdir(),'zg-native-full-psd-')),p=path.join(temp,'known-3072x2048.psd');
 const header=Buffer.alloc(40);header.write('8BPS');header.writeUInt16BE(1,4);header.writeUInt16BE(3,12);
 header.writeUInt32BE(H,14);header.writeUInt32BE(W,18);header.writeUInt16BE(8,22);header.writeUInt16BE(3,24);
 const q=Buffer.concat([header,Buffer.alloc(W*H,231),Buffer.alloc(W*H,41),Buffer.alloc(W*H,79)]);
 fs.writeFileSync(p,q);
 const app=spawn(process.env.ZG_BIN,['--serve','--folder',temp],{env:{...process.env,ZHUIGUANG_REBUILD_CONFIG:path.join(temp,'prefs')}});
 let browser;
 try {
   const root=(await once(app.stdout,'data'))[0].toString().trim();assert.match(root,/^http:\/\/127\.0\.0\.1:/);
   browser=await chromium.launch({executablePath:process.env.ZG_TEST_EDGE,headless:true});
   const page=await browser.newPage();await page.goto(root);
   const out=await page.evaluate(async p=>{
     const r=await fetch('api/image?'+new URLSearchParams({p,s:'0'}));
     if(!r.ok)throw Error(r.status+' '+await r.text());
     const bmp=await createImageBitmap(await r.blob());
     const c=new OffscreenCanvas(1,1),ctx=c.getContext('2d');ctx.drawImage(bmp,20,20,1,1,0,0,1,1);
     return {kind:r.headers.get('X-Image-Source'),w:bmp.width,h:bmp.height,color:[...ctx.getImageData(0,0,1,1).data]};
   },p);
   assert.deepEqual([out.kind,out.w,out.h],['psd-merged',W,H]);
   assert.ok(out.color.slice(0,3).every((v,i)=>Math.abs(v-[231,41,79][i])<=6),JSON.stringify(out));
   assert.deepEqual(fs.readFileSync(p),q);console.log('PASS candidate PE native PSD 3072x2048 original');
 } finally {await browser?.close();app.kill();}
})().catch(e=>{console.error(e);process.exitCode=1});

