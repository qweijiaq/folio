package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"folio/server/models"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
)

var (
	wsServerOnce   sync.Once
	wsServerInst   *httptest.Server
	wsServerAccept chan *websocket.Conn
)

// wsConnPair 起一个真实的升级端点，返回服务端与客户端两侧的连接，
// 便于在不启动整套 API 的前提下直接驱动 serveWS。
func wsConnPair(t *testing.T) (*websocket.Conn, *websocket.Conn) {
	t.Helper()
	wsServerOnce.Do(func() {
		wsServerAccept = make(chan *websocket.Conn, 64)
		upgrader := websocket.Upgrader{}
		// 升级后 hijack 的连接不受 ServeHTTP 生命周期管理，处理器发完连接直接返回。
		// 旧写法阻塞在 r.Context().Done()，hijack 后该 context 不会被取消，
		// 每轮凭空多一个脚手架 goroutine，污染泄漏计数。
		wsServerInst = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			wsServerAccept <- conn
		}))
	})
	wsURL := "ws" + strings.TrimPrefix(wsServerInst.URL, "http")
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("建立测试 WebSocket 失败: %v", err)
	}
	t.Cleanup(func() { _ = clientConn.Close() })

	select {
	case conn := <-wsServerAccept:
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

// TestWebSocketHandshakeFailureReleasesHeartbeat 用 goroutine 计数看「建连即断」
// 反复发生后进程是否会持续增长。
//
// 实测结论：修复前的代码里心跳 goroutine 是在 ready 帧写成功之后才启动的，
// ready 写失败的出口根本走不到那里，所以审计描述的「就绪帧写失败 → 心跳泄漏」
// 在旧代码上复现不出来（用旧实现做对照，30 轮 goroutine 计数没有增长）。
// 真正的价值是兜住清理结构：清理全部收敛到 defer 之后，任何出口（包括将来
// 在 ready 之前新增的先启动后校验逻辑）都不能留下心跳/写循环。这条用例是
// 「不增长」守卫，不是旧 bug 的回归证明。
func TestWebSocketHandshakeFailureReleasesHeartbeat(t *testing.T) {
	api := &API{Hub: newWSHub()}
	user := &models.User{Base: models.Base{ID: 43}}

	rounds := 30
	// 先跑一轮热身，把一次性初始化（连接池、ticker 等）排除在增量之外。
	round := func() {
		serverConn, client := wsConnPair(t)
		_ = client.Close()
		_ = serverConn.Close()
		claims := &tokenClaims{UserID: user.ID, RegisteredClaims: jwt.RegisteredClaims{ID: "tok-leak"}}
		api.serveWS(nil, user, claims, serverConn)
	}
	round()
	time.Sleep(100 * time.Millisecond)
	before := runtime.NumGoroutine()

	for i := 0; i < rounds; i++ {
		round()
	}
	// 给已关闭的心跳 goroutine 一点退出时间；泄漏的 goroutine 会卡到 25s ticker。
	time.Sleep(300 * time.Millisecond)
	after := runtime.NumGoroutine()

	// 允许少量抖动（net/http 空闲连接清理等），但不能整批滞留。
	if after-before > rounds/3 {
		t.Fatalf("就绪帧写失败后 goroutine 滞留：修复前 %d，之后 %d（%d 轮）", before, after, rounds)
	}
}

func TestAttachmentProgressIsPrivate(t *testing.T) {
	api := &API{Hub: newWSHub()}
	owner, other := newWSClient(nil, "a"), newWSClient(nil, "b")
	api.Hub.add(1, owner)
	api.Hub.add(2, other)
	progress := api.attachmentProgress(1, "file-one")
	progress(100, 20)
	progress(100, 100)
	for _, sent := range []int{20, 100} {
		select {
		case raw := <-owner.send:
			var frame struct {
				Type, ID    string
				Sent, Total int
			}
			if err := json.Unmarshal(raw, &frame); err != nil || frame.Type != "attachment.progress" || frame.ID != "file-one" || frame.Sent != sent || frame.Total != 100 {
				t.Fatalf("进度错误 %s", raw)
			}
		default:
			t.Fatal("没有收到进度")
		}
	}
	if len(other.send) != 0 {
		t.Fatal("不应向其他用户发送进度")
	}
}
