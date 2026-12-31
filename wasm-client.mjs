export const isWasm=document.body.dataset.wasm==='true'||new URLSearchParams(location.search).get('wasm')==='1';
let worker=null,seq=0;const requests=new Map();
function getWorker(){
 if(worker)return worker;
 worker=new Worker(new URL('./wasm-worker.js?v=25a2ea28d86288e9',import.meta.url));
 worker.onmessage=({data})=>{
  if(data.fatal){for(const r of requests.values())r.reject(Error(data.fatal));requests.clear();return}
  const r=requests.get(data.id);if(r){if(data.progress){try{r.onProgress?.(data.progress)}catch(e){console.warn('Candidate preview unavailable',e)}return;}requests.delete(data.id);r.resolve(data.result)}
 };
 worker.onerror=e=>{for(const r of requests.values())r.reject(Error(e.message||'WASM worker failed'));requests.clear()};
 return worker;
}
export async function apiFetch(url,options={}){
 if(!isWasm)return fetch(url,options);
 const body=options.body;
 // All mesh bytes stay between the page and dedicated same-origin worker.
 const buffer=body?await body.arrayBuffer():new ArrayBuffer(0);
 const id=++seq,w=getWorker();
 const r=await new Promise((resolve,reject)=>{requests.set(id,{resolve,reject,onProgress:options.onProgress});w.postMessage({id,url,buffer},[buffer])});
 return r.error ? new Response(r.error,{status:422}) : new Response(JSON.stringify(r.body),{headers:{'Content-Type':'application/json'}});
}
