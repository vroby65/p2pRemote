import { test } from 'node:test';
import assert from 'node:assert/strict';
import { invitationIdentity } from '../web/p2p/invitation.js';
import { encode, keyID, nonce, sign, verify } from '../web/p2p/auth.js';

test('a shared invitation signs SDP without a browser pairing command', async()=>{
 const original=await crypto.subtle.generateKey('Ed25519',true,['sign','verify']);
 const jwk=await crypto.subtle.exportKey('jwk',original.privateKey);
 const keys=await invitationIdentity(encode(new TextEncoder().encode(JSON.stringify(jwk))));
 assert.equal(keys.privateKey.extractable,false);
 const publicBytes=new Uint8Array(await crypto.subtle.exportKey('raw',keys.publicKey));
 const id=await keyID(publicBytes);
 const token=await sign(keys.privateKey,publicBytes,{v:1,kind:'offer',room:'test',from:id,to:'host',nonce:nonce(),iat:Math.floor(Date.now()/1000),sdp:'fingerprint-bound SDP'});
 assert.equal((await verify(token,publicBytes,{room:'test',to:'host',kind:'offer'})).sdp,'fingerprint-bound SDP');
 await assert.rejects(verify(token,new Uint8Array(32),{room:'test',to:'host',kind:'offer'}));
});
test('invalid or public-only invitation keys are rejected',async()=>{
 for(const key of [{},{kty:'OKP',crv:'Ed25519',x:encode(new Uint8Array(32))},{kty:'OKP',crv:'X25519',x:encode(new Uint8Array(32)),d:encode(new Uint8Array(32))}])
  await assert.rejects(invitationIdentity(encode(new TextEncoder().encode(JSON.stringify(key)))));
 await assert.rejects(invitationIdentity('not+a+credential'));
});
