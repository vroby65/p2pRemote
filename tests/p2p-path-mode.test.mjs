import { test } from 'node:test';
import assert from 'node:assert/strict';
import { candidateMode } from '../web/p2p/path-mode.js';
test('selected ICE mode distinguishes private LAN, global host, srflx and relay', () => {
 const host = address => ({candidateType:'host',address});
 assert.equal(candidateMode(host('192.168.1.3'),host('192.168.1.4')),'LAN');
 assert.equal(candidateMode(host('fd12::1'),host('fd12::2')),'LAN');
 assert.equal(candidateMode(host('2001:db8::1'),host('2001:db8::2')),'P2P direct');
 assert.equal(candidateMode(host('192.168.1.3'),{candidateType:'srflx',address:'203.0.113.1'}),'P2P direct');
 assert.equal(candidateMode(host('192.168.1.3'),{candidateType:'relay'}),'TURN relay');
 assert.equal(candidateMode(null,host('192.168.1.3')),'ICE…');
});
