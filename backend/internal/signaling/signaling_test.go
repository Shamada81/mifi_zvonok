package signaling

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

func TestSignalingFlow(t *testing.T) {
	// Отключаем логи, чтобы не мусорить в консоли при тестах
	l := zap.NewNop()
	h := NewHub(l, nil, nil)

	mux := http.NewServeMux()
	RegisterWS(mux, l, h)

	srv := httptest.NewServer(mux)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	dial := func() *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatal("connect err:", err)
		}
		return c
	}

	tanya := dial()
	defer tanya.Close()

	vanya := dial()
	defer vanya.Close()

	// 1. Таня заходит в комнату
	_ = tanya.WriteMessage(websocket.TextMessage, []byte(`{"type":"join_room","room_id":"dev-room","from":"tanya"}`))
	_, raw, _ := tanya.ReadMessage()
	if !strings.Contains(string(raw), `"joined"`) {
		t.Fatalf("tanya join fail: %s", string(raw))
	}

	// 2. Ваня заходит следом
	_ = vanya.WriteMessage(websocket.TextMessage, []byte(`{"type":"join_room","room_id":"dev-room","from":"vanya"}`))
	_, raw, _ = vanya.ReadMessage()
	if !strings.Contains(string(raw), `"joined"`) {
		t.Fatalf("vanya join fail: %s", string(raw))
	}

	// 3. Проверяем, что Таня получила уведомление о Ване
	_ = tanya.SetReadDeadline(time.Now().Add(time.Second))
	_, raw, err := tanya.ReadMessage()
	if err != nil {
		t.Fatal("tanya missed peer_joined:", err)
	}

	var push map[string]string
	_ = json.Unmarshal(raw, &push)
	if push["type"] != "peer_joined" || push["from"] != "vanya" {
		t.Errorf("wrong notify for tanya: %s", string(raw))
	}

	// 4. Тестим проброс чата (relay)
	chat := `{"type":"chat_message","room_id":"dev-room","from":"tanya","payload":{"text":"привет"}}`
	_ = tanya.WriteMessage(websocket.TextMessage, []byte(chat))

	_ = vanya.SetReadDeadline(time.Now().Add(time.Second))
	_, raw, err = vanya.ReadMessage()
	if err != nil || !strings.Contains(string(raw), "chat_message") {
		t.Fatal("vanya missed relay:", err, string(raw))
	}
}
