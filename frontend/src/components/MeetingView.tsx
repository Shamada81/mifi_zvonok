import { useEffect } from "react"
import { observer } from "mobx-react-lite"
import { meetingStore } from "../stores/meetingStore"
import { TopBar } from "./TopBar"
import { VideoGrid } from "./VideoGrid"
import { ControlBar } from "./ControlBar"
import { ChatPanel } from "./ChatPanel"

export const MeetingView = observer(MeetingViewComponent);

function MeetingViewComponent() {
  const { errorText, statusText, chatOpen } = meetingStore

  useEffect(() => {
    const handlePageHide = () => {
      const { ws, roomId, displayName } = meetingStore
      if (ws?.readyState === WebSocket.OPEN && roomId.trim() && displayName.trim()) {
        try {
          ws.send(
            JSON.stringify({
              type: "leave_room",
              room_id: roomId.trim(),
              from: displayName.trim(),
            }),
          )
        } catch {
          /* не логирую */
        }
      }
    }
    window.addEventListener("pagehide", handlePageHide)
    return () => window.removeEventListener("pagehide", handlePageHide)
  }, [])

  return (
    <div className="meeting">
      <TopBar />
      <main className="meeting__stage">
        {(errorText || statusText) && (
          <div className="meeting__banner">
            {errorText && <span className="meeting__err">{errorText}</span>}
            {!errorText && statusText && <span className="meeting__status">{statusText}</span>}
          </div>
        )}
        <div className={`meeting__content ${chatOpen ? "meeting__content--chat-open" : ""}`}>
          <VideoGrid />
          {chatOpen && <ChatPanel />}
        </div>
      </main>
      <ControlBar />
    </div>
  )
}
