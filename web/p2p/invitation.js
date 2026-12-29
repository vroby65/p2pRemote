// SPDX-License-Identifier: AGPL-3.0
import { decode, encode } from './auth.js?v=0.2.1';

export async function invitationIdentity(encoded) {
  if (typeof encoded !== 'string' || encoded.length > 1024) throw new Error('Invalid invitation');
  const jwk = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(decode(encoded)));
  if (jwk.kty !== 'OKP' || jwk.crv !== 'Ed25519' || decode(jwk.d).length !== 32 || decode(jwk.x).length !== 32) throw new Error('Invalid invitation key');
  return importInvitation(jwk);
}

async function importInvitation(jwk) {
  const privateKey = await crypto.subtle.importKey('jwk', { kty: 'OKP', crv: 'Ed25519', x: jwk.x, d: jwk.d }, 'Ed25519', false, ['sign']);
  const publicKey = await crypto.subtle.importKey('raw', decode(jwk.x), 'Ed25519', true, ['verify']);
  return { privateKey, publicKey };
}

export async function readShareInvitation(params) {
  if (params.has('k')) {
    const raw = decode(params.get('k'));
    const room = params.get('r');
    if (raw.length !== 96 || !room) throw new Error('Invalid invitation');
    const signal = params.get('signal') ?? 'https://mirotalk.vroby.freeddns.org';
    const stun = params.get('stun') ?? 'stun:stun.l.google.com:19302';
    const keys = await importInvitation({ x: encode(raw.subarray(64)), d: encode(raw.subarray(32, 64)) });
    return { keys, hostPublic: raw.subarray(0, 32), room, signal, stun };
  }
  if (!['signal', 'room', 'host', 'invite'].every(key => params.get(key))) throw new Error('Incomplete invitation');
  const hostPublic = decode(params.get('host'));
  if (hostPublic.length !== 32) throw new Error('Invalid host identity');
  const keys = await invitationIdentity(params.get('invite'));
  return { keys, hostPublic, room: params.get('room'), signal: params.get('signal'), stun: params.get('stun') };
}
