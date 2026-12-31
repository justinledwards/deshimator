/* Dedicated worker: solver stays off the browser UI thread.
 * Raw mesh bytes are transferred locally, never sent via fetch. */
importScripts('./wasm_exec.js?v=11d8f74cd99fd4b1');
const initialized=(async()=>{
  const go=new Go();
  const res=await fetch('./deshimator.wasm?v=11d8f74cd99fd4b1');
  if(!res.ok)throw Error('Unable to load Go WASM solver');
  const wasm=await WebAssembly.instantiate(await res.arrayBuffer(),go.importObject);
  go.run(wasm.instance).catch(e=>postMessage({fatal:String(e)}));
  if(!globalThis.deshimatorWasmReady)throw Error('Go WASM solver failed to initialize');
})();
let queue=Promise.resolve(),activeRequest=null;
globalThis.deshimatorWasmProgress=json=>{
 if(activeRequest!==null)postMessage({id:activeRequest,progress:JSON.parse(json)});
};
onmessage=({data})=>{
  queue=queue.then(async()=>{
    try {
      await initialized;
      activeRequest=data.id;
      const result=JSON.parse(deshimatorWebRequest(data.url,new Uint8Array(data.buffer)));
      activeRequest=null;
      postMessage({id:data.id,result});
    } catch(e) {activeRequest=null;postMessage({id:data.id,result:{error:String(e)}})}
  });
};
