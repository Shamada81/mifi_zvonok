import { observer } from "mobx-react-lite"
import { meetingStore } from "../stores/meetingStore"

export const TopBar = observer(TopBarComponent);

function TopBarComponent() {
  const { roomId, connectionState } = meetingStore

  const copyLink = () => {
    const url = `${window.location.origin}/room/${encodeURIComponent(roomId)}`;
    // console.log("url", url);
    navigator.clipboard.writeText(url)
  }

  return (
    <header className="top-bar">
      <div className="top-bar__left">
        <span className="top-bar__logo">MiFi</span>
        <span className="top-bar__divider" />
        <span className="top-bar__title">Встреча</span>
        {roomId && (
          <span className="top-bar__room" title={roomId}>
            {roomId.length > 24 ? `${roomId.slice(0, 12)}…` : roomId}
          </span>
        )}
      </div>
      <div className="top-bar__right">
        {connectionState && <span className="top-bar__state">{connectionState}</span>}
        <button type="button" className="top-bar__link-btn" onClick={copyLink}>
          Скопировать ссылку
        </button>
      </div>
    </header>
  )
}
