/**
 * SFU (gateway.go): trackID = clientID + "-" + remote.ID()
 * У pion remote.ID() обычно UUID → можно вырезать имя без knownPeers.
 * Если хвост не UUID — матчим по списку участников (длинный id раньше короткого).
 */

const UUID_TAIL = /^(.+)-([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i
const STREAM_UUID_PREFIX = /^([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})-(.+)$/i

export function extractPublisherFromTrackId(trackId: string): string | null {
  const m = trackId.match(UUID_TAIL);

  if (m?.[1]) {
    return m[1];
  }

  return null
}

export function extractPublisherFromStreamId(streamId: string): string | null {
  const m = streamId.match(STREAM_UUID_PREFIX);

  if (m?.[2]) {
    return m[2];
  }

  return null
}

export function ownerPeerForTrackId(trackId: string, peerIds: readonly string[]): string | null {
  const sortedPeerIds = [...new Set(peerIds.filter(Boolean))].sort((a, b) => b.length - a.length);

  for (const peer of sortedPeerIds) {
    if (peer.length === 0) {
      continue;
    }

    if (trackId.startsWith(`${peer}-`)) {
      return peer;
    }
  }

  return null
}

/** Имя для плитки: сначала разбор id трека, потом список участников */
export function resolvePeerDisplayName(trackId: string, knownPeers: readonly string[]): string {
  const extracted = extractPublisherFromTrackId(trackId);

  if (extracted) {
    return extracted;
  }

  const owner = ownerPeerForTrackId(trackId, knownPeers);

  if (owner) {
    return owner;
  }

  return 'Участник'
}

/** Удалять плитку при peer_left: совпадение по издателю трека */
export function trackBelongsToPeer(trackId: string, peer: string, knownPeers: readonly string[]): boolean {
  const extractPublisher = extractPublisherFromTrackId(trackId)
  if (extractPublisher === peer) {
    return true;
  }

  const merged = [...new Set([...knownPeers, peer])];

  return ownerPeerForTrackId(trackId, merged) === peer
}
