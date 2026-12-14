/*
The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.

In addition, Exhibit B specifies the attribution information for the Original Developer.

Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.

The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.
*/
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
