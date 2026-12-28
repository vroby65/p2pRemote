// SPDX-License-Identifier: AGPL-3.0
import { decode } from './auth.js?v=0.2.1';

export async function invitationIdentity(encoded) {
  if (typeof encoded !== 'string' || encoded.length > 1024) throw new Error('Invalid invitation');
  const jwk = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(decode(encoded)));
  if (jwk.kty !== 'OKP' || jwk.crv !== 'Ed25519' || decode(jwk.d).length !== 32 || decode(jwk.x).length !== 32) throw new Error('Invalid invitation key');
  const privateKey = await crypto.subtle.importKey('jwk', { kty: 'OKP', crv: 'Ed25519', x: jwk.x, d: jwk.d }, 'Ed25519', false, ['sign']);
  const publicKey = await crypto.subtle.importKey('raw', decode(jwk.x), 'Ed25519', true, ['verify']);
  return { privateKey, publicKey };
}
