// SPDX-License-Identifier: AGPL-3.0
export function candidateMode(local, remote) {
  if (!local || !remote) return 'ICE…';
  if ([local, remote].some(c => c.candidateType === 'relay')) return 'TURN relay';
  const privateAddress = address => /^(127\.|10\.|192\.168\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.)/.test(address || '') || /^(::1$|f[cd][0-9a-f]{2}:|fe[89ab][0-9a-f]:)/i.test(address || '');
  return [local, remote].every(c => privateAddress(c.address || c.ip)) ? 'LAN' : 'P2P direct';
}
export async function mediaMode(pc) {
  if (!pc || pc.connectionState !== 'connected') return 'ICE…';
  const stats = await pc.getStats();
  for (const transport of stats.values()) {
    if (transport.type !== 'transport' || !transport.selectedCandidatePairId) continue;
    const pair = stats.get(transport.selectedCandidatePairId);
    if (pair) return candidateMode(stats.get(pair.localCandidateId), stats.get(pair.remoteCandidateId));
  }
  return 'ICE…';
}
