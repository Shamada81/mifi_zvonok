import { observer } from "mobx-react-lite"
import { meetingStore } from "../stores/meetingStore"

export const ControlBar = observer(ControlBarComponent);

function ControlBarComponent() {
  const { micEnabled, camEnabled, chatOpen, unreadChatCount } = meetingStore
  const isBlinkChat = !chatOpen && unreadChatCount > 0

  return (
      <footer className="control-bar">
        <div className="control-bar__inner">
          <button
              type="button"
              className={`control-btn ${micEnabled ? "" : "control-btn--off"}`}
              onClick={() => meetingStore.toggleMic()}
              title={micEnabled ? "Выключить микрофон" : "Включить микрофон"}
              aria-label="Микрофон"
          >
            <span className="control-btn__icon" aria-hidden>
              {micEnabled ? "🎤" : "🔇"}
            </span>
          </button>
          <button
              type="button"
              className={`control-btn ${camEnabled ? "" : "control-btn--off"}`}
              onClick={() => meetingStore.toggleCam()}
              title={camEnabled ? "Выключить камеру" : "Включить камеру"}
              aria-label="Камера"
          >
            <span className="control-btn__icon" aria-hidden>
              {camEnabled ? "📹" : "🚫"}
            </span>
          </button>
          <button
              type="button"
              className={`control-btn ${chatOpen ? "control-btn--active" : ""} ${isBlinkChat ? "control-btn--notify" : ""}`}
              onClick={() => meetingStore.toggleChat()}
              title={chatOpen ? "Скрыть чат" : "Показать чат"}
              aria-label="Чат"
          >
            <span className="control-btn__icon" aria-hidden>
              💬
            </span>
              {isBlinkChat && (
                  <span className="control-btn__badge" aria-label={`${unreadChatCount} непрочитанных`}>
                    {unreadChatCount > 99 ? "99+" : unreadChatCount}
                  </span>
              )}
          </button>
          <div className="control-bar__spacer" />
          <button type="button" className="control-btn control-btn--danger" onClick={() => meetingStore.leaveMeeting()} title="Покинуть встречу">
            <span className="control-btn__icon">⏻</span>
            <span className="control-btn__text">Выйти</span>
          </button>
        </div>
      </footer>
  )
}
