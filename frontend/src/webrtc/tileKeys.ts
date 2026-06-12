/** Это для Firefox, который часто даёт пустой stream.id и нельзя полагаться только на него (проверено на своем опыте) */
const streamTileKeyWM = new WeakMap<MediaStream, string>()
let streamKeySeq = 0

export function tileKeyForStream(stream: MediaStream): string {
  let tileKey = streamTileKeyWM.get(stream);

  if (!tileKey) {
    const raw = stream.id && String(stream.id).trim();
    tileKey = raw || `gen-${++streamKeySeq}`;
    streamTileKeyWM.set(stream, tileKey);
  }

  return tileKey;
}

export function streamFromTrackEvent(event: RTCTrackEvent): MediaStream {
  if (event.streams && event.streams[0]) {
    return event.streams[0];
  }

  return new MediaStream([event.track]);
}
