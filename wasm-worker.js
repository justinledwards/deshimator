/* Dedicated worker: solver stays off the browser UI thread.
 * Raw mesh bytes are transferred locally, never sent via fetch. */
importScripts('./wasm_exec.js?v=5d17e3e26b67834b');
const initialized=(async()=>{
  const go=new Go();
  const res=await fetch('./deshimator.wasm?v=5d17e3e26b67834b');
  if(!res.ok)throw Error('Unable to load Go WASM solver');
  const wasm=await WebAssembly.instantiate(await res.arrayBuffer(),go.importObject);
  go.run(wasm.instance).catch(e=>postMessage({fatal:String(e)}));
  if(!globalThis.deshimatorWasmReady)throw Error('Go WASM solver failed to initialize');
})();
let queue=Promise.resolve();
onmessage=({data})=>{
  queue=queue.then(async()=>{
    try {
      await initialized;
      const result=JSON.parse(deshimatorWebRequest(data.url,new Uint8Array(data.buffer)));
      postMessage({id:data.id,result});
    } catch(e) {postMessage({id:data.id,result:{error:String(e)}})}
  });
};
