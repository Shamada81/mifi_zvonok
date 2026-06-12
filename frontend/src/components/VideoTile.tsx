import { useEffect, useRef } from "react"
import { observer } from "mobx-react-lite"

type Props = {
  stream: MediaStream
  label: string
  local?: boolean
}

export const VideoTile = observer(VideoTileComponent);

function VideoTileComponent({ stream, label, local }: Props) {
  const videoComponentRef = useRef<HTMLVideoElement>(null)

  useEffect(() => {
    const videoElement = videoComponentRef.current
    if (!videoElement) return
    videoElement.srcObject = stream
    return () => {
      videoElement.srcObject = null
    }
  }, [stream])

  return (
    <div className="video-tile">
      <video ref={videoComponentRef} autoPlay playsInline muted={!!local} className="video-tile__video" />
      <div className="video-tile__label">{label}</div>
    </div>
  )
}
