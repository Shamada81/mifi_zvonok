import { useEffect } from "react"
import { observer } from "mobx-react-lite"
import { useParams, useSearchParams } from "react-router-dom"
import { meetingStore } from "../stores/meetingStore"
import * as React from "react";

export const JoinScreen = observer(JoinScreenComponent);

function JoinScreenComponent() {
  const { roomId: routeRoom } = useParams()
  const [search] = useSearchParams()

  useEffect(() => {
    const roomQuery = search.get("room") || search.get("token")
    if (routeRoom) {
      meetingStore.setRoomId(routeRoom)
    } else if (roomQuery) {
      meetingStore.setRoomId(roomQuery)
    }
  }, [routeRoom, search])

  const onSubmit = (e: React.SyntheticEvent) => {
    e.preventDefault()
    meetingStore.enterMeeting()
  }

  const { roomId, displayName, errorText } = meetingStore

  return (
      <div className="join">
        <div className="join__card">
          <div className="join__brand">
            <span className="join__logo">MiFi</span>
            <p className="join__tagline">Видеовстречи</p>
          </div>
          <form className="join__form" onSubmit={onSubmit}>
            <label className="join__field">
              <span>Имя</span>
              <input
                  type="text"
                  autoComplete="name"
                  placeholder="Как к вам обращаться"
                  value={displayName}
                  onChange={(e) => meetingStore.setDisplayName(e.target.value)}
              />
            </label>
            <label className="join__field">
              <span>ID комнаты</span>
              <input
                  type="text"
                  placeholder="uuid или название"
                  value={roomId}
                  onChange={(e) => meetingStore.setRoomId(e.target.value)}
              />
              <button
                  type="button"
                  className="join__ghost"
                  onClick={() => meetingStore.setRoomId(crypto.randomUUID())}
              >
                Сгенерировать новый ID
              </button>
            </label>
            {errorText && <p className="join__error">{errorText}</p>}
            <button type="submit" className="join__submit">
              Присоединиться
            </button>
          </form>
          <p className="join__hint">Новая комната: введите любой ID или откройте приглашение по ссылке /room/…</p>
        </div>
      </div>
  )
}
