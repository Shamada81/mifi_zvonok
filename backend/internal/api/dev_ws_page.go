package api

import (
	"fmt"
	"net/http"
)

// Тестилка сигналинга через браузер (чтобы не воевать с CSP на левых страницах)
func registerDevWebSocketTest(mux *http.ServeMux) {
	mux.HandleFunc("/dev/ws-test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, wsDebugHTML)
	})
}

const wsDebugHTML = `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>WS Debug</title>
    <style>
        body { font-family: monospace; padding: 20px; background: #f0f2f5; }
        #log { 
            background: #000; color: #00ff00; 
            padding: 15px; border-radius: 5px; 
            height: 400px; overflow-y: scroll;
            box-shadow: inset 0 0 10px #333;
        }
        .controls { margin-bottom: 15px; border: 1px solid #ccc; padding: 10px; background: #fff; }
        input { border: 1px solid #999; margin-right: 10px; padding: 3px; }
        button { cursor: pointer; padding: 4px 10px; }
    </style>
</head>
<body>
    <h3>WS Signaling Debugger</h3>
    <div class="controls">
        Room: <input id="r" value="test-room">
        From: <input id="f" value="user-a">
        <br><br>
        <button id="cn">Connect</button>
        <button id="jn">Join</button>
        <button id="ms">Send "Hello"</button>
        <button id="cl" style="color:red">Close</button>
    </div>
    <div id="log"></div>

<script>
    let sock;
    const logBox = document.getElementById('log');

    const print = (prefix, data) => {
        const line = document.createElement('div');
        line.textContent = prefix + " " + (typeof data === 'object' ? JSON.stringify(data) : data);
        logBox.appendChild(line);
        logBox.scrollTop = logBox.scrollHeight;
    };

    const getVal = (id) => document.getElementById(id).value;

    document.getElementById('cn').onclick = () => {
        if (sock) sock.close();
        let uri = (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws';
        sock = new WebSocket(uri);
        
        sock.onopen = () => print("OPEN", uri);
        sock.onerror = (e) => print("ERR", e);
        sock.onclose = () => print("CLOSED", "");
        sock.onmessage = (e) => print("<<", JSON.parse(e.data));
    };

    document.getElementById('jn').onclick = () => {
        if (!sock || sock.readyState !== 1) return alert("Check connection");
        const out = { type: 'join_room', room_id: getVal('r'), from: getVal('f') };
        sock.send(JSON.stringify(out));
        print(">>", out);
    };

    document.getElementById('ms').onclick = () => {
        if (!sock || sock.readyState !== 1) return;
        const out = { 
            type: 'chat_message', 
            room_id: getVal('r'), 
            from: getVal('f'), 
            payload: { text: 'hello from console' } 
        };
        sock.send(JSON.stringify(out));
        print(">>", out);
    };

    document.getElementById('cl').onclick = () => { if(sock) sock.close(); };
</script>
</body>
</html>`
