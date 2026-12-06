package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"folio/server/models"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
)

// wsConnPair 起一个真实的升级端点，返回服务端与客户端两侧的连接，
// 便于在不启动整套 API 的前提下直接驱动 serveWS。
func wsConnPair(t *testing.T) (*websocket.Conn, *websocket.Conn) {
	t.Helper()
	serverSide := make(chan *websocket.Conn, 1)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		serverSide <- conn
		// 保持处理函数不返回，避免升级后的连接被 httptest 直接关掉。
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("建立测试 WebSocket 失败: %v", err)
	}
	t.Cleanup(func() { _ = clientConn.Close() })

	select {
	case conn := <-serverSide:
		return conn, clientConn
	case <-time.After(3 * time.Second):
		t.Fatal("等待服务端连接超时")
		return nil, nil
	}
}

// TestWebSocketHandshakeFailureCleansUp 覆盖「建连即断」的泄漏路径：
// 就绪帧写失败时 serveWS 必须把连接从 Hub 摘掉并关闭它，
// 而不是像修复前那样只在读到 EOF 的出口才 close(done)，
// 留下心跳 goroutine 与 fd 永久挂着。
func TestWebSocketHandshakeFailureCleansUp(t *testing.T) {
	api := &API{Hub: newWSHub()}
	serverConn, _ := wsConnPair(t)
	// 先关掉服务端连接：随后 writeJSON({"type":"ready"}) 必然失败。
	_ = serverConn.Close()

	user := &models.User{Base: models.Base{ID: 41}}
	claims := &tokenClaims{UserID: user.ID, RegisteredClaims: jwt.RegisteredClaims{ID: "tok-ready-write-fail"}}
	// 就绪帧写失败的出口不会读 c，传 nil 即可。
	api.serveWS(nil, user, claims, serverConn)

	api.Hub.mu.RLock()
	_, stillRegistered := api.Hub.clients[user.ID]
	api.Hub.mu.RUnlock()
	if stillRegistered {
		t.Fatal("就绪帧写失败后连接仍留在 Hub 里，属于 goroutine 与 fd 泄漏")
	}
}

// TestWebSocketReadLoopExitCleansUp 覆盖正常出口：客户端断开后读循环退出，
// 连接同样要从 Hub 摘掉（defer 清理对所有出口生效）。
func TestWebSocketReadLoopExitCleansUp(t *testing.T) {
	api := &API{Hub: newWSHub()}
	serverConn, clientConn := wsConnPair(t)

	user := &models.User{Base: models.Base{ID: 42}}
	claims := &tokenClaims{UserID: user.ID, RegisteredClaims: jwt.RegisteredClaims{ID: "tok-read-exit"}}
	done := make(chan struct{})
	go func() {
		api.serveWS(nil, user, claims, serverConn)
		close(done)
	}()

	// 等就绪帧到达，确认连接已正常接管。
	_ = clientConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var ready map[string]any
	if err := clientConn.ReadJSON(&ready); err != nil || ready["type"] != "ready" {
		t.Fatalf("没有收到就绪事件: %v %v", ready, err)
	}
	api.Hub.mu.RLock()
	registered := len(api.Hub.clients[user.ID])
	api.Hub.mu.RUnlock()
	if registered != 1 {
		t.Fatalf("握手成功后应有 1 条连接在 Hub 中，实际 %d", registered)
	}

	// 客户端断开 → 读循环退出 → defer 清理。
	_ = clientConn.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("客户端断开后 serveWS 没有返回，读循环未退出")
	}

	api.Hub.mu.RLock()
	remaining := len(api.Hub.clients[user.ID])
	api.Hub.mu.RUnlock()
	if remaining != 0 {
		t.Fatalf("读循环退出后 Hub 应清空，实际仍有 %d 条", remaining)
	}
}
