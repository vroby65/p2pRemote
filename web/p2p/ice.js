// SPDX-License-Identifier: AGPL-3.0
export async function gatherIce(pc) {
  if (pc.iceGatheringState === 'complete') return;
  await new Promise((resolve, reject) => {
    // A STUN request on one interface can stall after others have gathered.
    const partial = setTimeout(() => {
      if (hasCandidates()) finish();
    }, 4000);
    const deadline = setTimeout(() => finish(!hasCandidates()), 20000);
    function hasCandidates() {
      return /^a=candidate:/m.test(pc.localDescription?.sdp || '');
    }
    function check() {
      if (pc.iceGatheringState === 'complete') finish();
    }
    function finish(timedOut = false) {
      clearTimeout(partial);
      clearTimeout(deadline);
      pc.removeEventListener('icegatheringstatechange', check);
      if (timedOut) reject(new Error('ICE timeout'));
      else resolve();
    }
    pc.addEventListener('icegatheringstatechange', check);
  });
}
