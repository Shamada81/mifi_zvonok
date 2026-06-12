import { observer } from "mobx-react-lite"
import type { FormEvent } from "react"
import { meetingStore } from "../stores/meetingStore"

function getCurrentTime(ts: number): string {
    const currentDate = new Date(ts)
    const h = String(currentDate.getHours()).padStart(2, "0")
    const m = String(currentDate.getMinutes()).padStart(2, "0")
    return `${h}:${m}`
}

export const ChatPanel = observer(ChatPanelComponent)

function ChatPanelComponent() {
    const { chatMessages, chatDraft } = meetingStore

    const onSubmit = (e: FormEvent) => {
        e.preventDefault()
        meetingStore.sendChat()
    }

    return (
        <aside className="chat-panel">
            <div className="chat-panel__head">Чат</div>
            <div className="chat-panel__list">
                {chatMessages.length === 0 && (
                    <div className="chat-panel__empty">Пока нет сообщений</div>
                )}
                {chatMessages.map(massage => (
                    <div key={massage.id} className={`chat-msg ${massage.mine ? "chat-msg--mine" : ""}`}>
                        <div className="chat-msg__meta">
                            <span className="chat-msg__from">{massage.mine ? "Вы" : massage.from}</span>
                            <span className="chat-msg__time">{getCurrentTime(massage.ts)}</span>
                        </div>
                        <div className="chat-msg__text">{massage.text}</div>
                    </div>
                ))}
            </div>
            <form className="chat-panel__composer" onSubmit={onSubmit}>
                <input
                    type="text"
                    value={chatDraft}
                    onChange={(e) => meetingStore.setChatDraft(e.target.value)}
                    placeholder="Новое сообщение"
                />
                <button type="submit">Отправить</button>
            </form>
        </aside>
    )
}
