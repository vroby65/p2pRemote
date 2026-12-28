// SPDX-License-Identifier: AGPL-3.0
// RFC 7515 compact JWS / RFC 8037 Ed25519, using browser Web Crypto only.
export const protocol = 'p2pRemote-sdp+jws';
const utf8 = new TextEncoder();
const text = new TextDecoder('utf-8', { fatal: true });
export function encode(bytes) {
  let raw = '';
  for (let i = 0; i < bytes.length; i += 16384) raw += String.fromCharCode(...bytes.subarray(i, i + 16384));
  return btoa(raw).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '');
}
export function decode(value) {
  if (!/^[A-Za-z0-9_-]*$/.test(value)) throw new Error('Invalid base64url');
  const raw = atob(value.replaceAll('-', '+').replaceAll('_', '/'));
  return Uint8Array.from(raw, c => c.charCodeAt(0));
}
export const nonce = () => encode(crypto.getRandomValues(new Uint8Array(32)));
export async function keyID(publicBytes) { return encode(new Uint8Array(await crypto.subtle.digest('SHA-256', publicBytes))); }
export async function sign(privateKey, publicBytes, value) {
  const header = encode(utf8.encode(JSON.stringify({ alg: 'EdDSA', typ: protocol, kid: await keyID(publicBytes) })));
  const body = encode(utf8.encode(JSON.stringify(value)));
  const input = `${header}.${body}`;
  return `${input}.${encode(new Uint8Array(await crypto.subtle.sign('Ed25519', privateKey, utf8.encode(input))))}`;
}
export async function verify(token, publicBytes, { room, to, kind, reply = '', now = Math.floor(Date.now() / 1000) }) {
  if (typeof token !== 'string' || token.length > 512 * 1024) throw new Error('SDP assertion too large');
  const parts = token.split('.');
  if (parts.length !== 3) throw new Error('Invalid JWS');
  const header = JSON.parse(text.decode(decode(parts[0])));
  const id = await keyID(publicBytes);
  if (header.alg !== 'EdDSA' || header.typ !== protocol || header.kid !== id || header.crit) throw new Error('Unauthorized SDP header');
  const key = await crypto.subtle.importKey('raw', publicBytes, 'Ed25519', false, ['verify']);
  if (!await crypto.subtle.verify('Ed25519', key, decode(parts[2]), utf8.encode(`${parts[0]}.${parts[1]}`))) throw new Error('Unauthorized SDP signature');
  const value = JSON.parse(text.decode(decode(parts[1])));
  if (value.v !== 1 || value.kind !== kind || value.room !== room || value.to !== to || value.from !== id || (value.reply || '') !== reply || decode(value.nonce).length !== 32 || !Number.isSafeInteger(value.iat) || Math.abs(now - value.iat) > 120 || typeof value.sdp !== 'string' || !value.sdp || value.sdp.length > 256 * 1024) throw new Error('SDP identity binding or freshness check failed');
  return value;
}
