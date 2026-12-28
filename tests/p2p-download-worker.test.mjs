import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { MessageChannel } from 'node:worker_threads';
const source = await readFile(new URL('../web/p2p-sw.js', import.meta.url), 'utf8');
function worker(client) {
 const handlers = {};
 const self = {registration:{scope:'https://viewer.example/project/'},clients:{matchAll:async()=>[client]},addEventListener:(name,fn)=>handlers[name]=fn};
 vm.runInNewContext(source,{self,URL,Response,Headers,ReadableStream,MessageChannel,Uint8Array,setTimeout,clearTimeout,Error,Promise});
 return handlers.fetch;
}
test('download worker streams exact byte ranges under a hosting subpath with bounded credit', async t=>{
 let sent=0,credit=0,request,appPort;
 t.after(()=>appPort?.close());
 const chunks=Array.from({length:5},(_,i)=>new Uint8Array(16385).fill(i+1));
 const completed=Promise.withResolvers();
 const fetch=worker({postMessage(value,[port]){
  request=value;appPort=port;
  const send=()=>{
   if(sent<chunks.length){const bytes=chunks[sent++];port.postMessage({bytes:bytes.buffer,offset:1,length:bytes.length-1},[bytes.buffer]);}
   else port.postMessage({done:true});
  };
  port.onmessage=({data})=>{
   if(data.kind==='credit'){credit++;send();}
   if(data.kind==='finished'){port.close();completed.resolve();}
  };
  port.postMessage({status:200,headers:[['Content-Disposition','attachment; filename="test.bin"'],['X-Frame-Options','DENY']]});
  send();
 }});
 let result;
 fetch({request:new Request('https://viewer.example/project/api/files/download?token=test&p2pclient=viewer&p2pdownload=request'),respondWith:value=>result=value});
 const response=await result;
 await new Promise(resolve=>setTimeout(resolve,30));
 assert.ok(sent<=2,`worker must stop receiving when its small stream queue fills: sent=${sent}, credit=${credit}`);
 assert.equal(request.path,'/api/files/download?token=test');
 assert.equal(request.client,'viewer');assert.equal(request.id,'request');
 assert.equal(response.headers.get('X-Frame-Options'),null);
 const received=new Uint8Array(await response.arrayBuffer());
 assert.equal(received.length,5*16384);
 for(let i=0;i<5;i++)assert.ok(received.subarray(i*16384,(i+1)*16384).every(x=>x===i+1));
 await completed.promise;
 assert.equal(credit,5);
});
test('download worker refuses an invitation without the matching live viewer',async()=>{
 const fetch=worker({postMessage(value,[port]){port.postMessage({ignore:true});port.close();}});
 let result;
 fetch({request:new Request('https://viewer.example/project/api/files/download?p2pclient=absent'),respondWith:value=>result=value});
 assert.equal((await result).status,503);
 let intercepted=false;
 fetch({request:new Request('https://viewer.example/project/index.html'),respondWith:()=>intercepted=true});
 assert.equal(intercepted,false);
});
