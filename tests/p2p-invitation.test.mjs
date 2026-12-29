import { test } from 'node:test';
import assert from 'node:assert/strict';
import { invitationIdentity, readShareInvitation } from '../web/p2p/invitation.js';
import { decode, encode, keyID, nonce, sign, verify } from '../web/p2p/auth.js';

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

test('compact invitations preserve their identity and accept legacy links', async () => {
  const pair = await crypto.subtle.generateKey('Ed25519', true, ['sign', 'verify']);
  const jwk = await crypto.subtle.exportKey('jwk', pair.privateKey);
  const host = new Uint8Array(32).fill(9);
  const compact = new URLSearchParams({ r: 'test-room', k: encode(new Uint8Array([...host, ...decode(jwk.d), ...decode(jwk.x)])) });
  const result = await readShareInvitation(compact);
  assert.deepEqual(result.hostPublic, host);
  assert.equal(result.room, 'test-room');
  assert.equal(result.stun, 'stun:stun.l.google.com:19302');
  const message = new TextEncoder().encode('handshake');
  const signature = await crypto.subtle.sign('Ed25519', result.keys.privateKey, message);
  assert.equal(await crypto.subtle.verify('Ed25519', result.keys.publicKey, signature, message), true);
  const legacy = new URLSearchParams({ room: 'legacy', host: encode(host), signal: 'https://example.test', invite: encode(message) });
  await assert.rejects(readShareInvitation(legacy));
  legacy.set('invite', encode(new TextEncoder().encode(JSON.stringify(jwk))));
  assert.equal((await readShareInvitation(legacy)).room, 'legacy');
});
