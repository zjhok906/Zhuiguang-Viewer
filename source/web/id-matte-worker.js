'use strict';
let session=null;
onmessage=async e=>{
 const {pixels,w,h}=e.data;
 try{
  if(!session){
   importScripts('api/id-photo/engine/ort.wasm.min.js');
   const files=new URL('api/id-photo/engine/',self.location.href);
   ort.env.wasm.numThreads=1; ort.env.wasm.wasmPaths=files.href;
   session=await ort.InferenceSession.create(new URL('modnet-portrait.onnx',files).href,{executionProviders:['wasm'],graphOptimizationLevel:'all'});
  }
  const n=w*h, p=new Uint8ClampedArray(pixels), d=new Float32Array(3*n);
  for(let i=0;i<n;i++)for(let c=0;c<3;c++)d[c*n+i]=p[4*i+c]/127.5-1;
  const result=await session.run({[session.inputNames[0]]:new ort.Tensor('float32',d,[1,3,h,w])});
  const output=result[session.outputNames[0]];
  if(output.data.length!==n||output.dims[2]!==h||output.dims[3]!==w)throw Error('抠图尺寸无效');
  const alpha=new Uint8Array(n);let low=0,high=0;
  for(let i=0;i<n;i++){const a=output.data[i];if(!Number.isFinite(a))throw Error('抠图结果无效');alpha[i]=Math.min(255,Math.max(0,Math.round(a*255)));if(alpha[i]<=16)low++;if(alpha[i]>=192)high++;}
  if(low<n/70||high<n/70)throw Error('无法可靠区分人物和背景，已保留原图。');
  postMessage({w,h,alpha:alpha.buffer},[alpha.buffer]);
 }catch(ex){postMessage({error:ex.message||String(ex)});}
};
