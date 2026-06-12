import { observer } from "mobx-react-lite"
import { meetingStore } from "../stores/meetingStore"
import { VideoTile } from "./VideoTile"

export const VideoGrid = observer(VideoGridComponent);

function VideoGridComponent() {
  const { localStream, remotes, displayName } = meetingStore

  const localLabel = displayName.trim() ? `Вы (${displayName})` : "Вы"

  return (
    <div className="video-grid">
      {localStream && <VideoTile stream={localStream} label={localLabel} local />}
      {remotes.map(participant => (
        <VideoTile key={participant.tileKey} stream={participant.stream} label={participant.peerLabel} />
      ))}
      {!localStream && remotes.length === 0 && (
        <div className="video-grid__placeholder">Подключение медиа…</div>
      )}
    </div>
  )
}
