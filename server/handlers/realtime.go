package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"folio/server/models"
)

// wsSendQueue 是每个连接的发送队列长度。队列满说明客户端已经读不动，
// 直接断开比让它拖慢整轮广播更划算。
const wsSendQueue = 32

type wsClient struct {
	conn    *websocket.Conn
	mu      sync.Mutex
	tokenID string

	send      chan []byte
	closed    chan struct{}
	closeOnce sync.Once
	// presenceDoc + presenceAt 记录该连接当前「正在读」的文档与心跳时刻（共读状态用）。
	presenceMu  sync.Mutex
	presenceDoc uint
	presenceAt  time.Time
}

// setPresence 更新本连接关注的文档；docID=0 表示离开。
func (c *wsClient) setPresence(docID uint) {
	c.presenceMu.Lock()
	c.presenceDoc = docID
	c.presenceAt = time.Now()
	c.presenceMu.Unlock()
}

// presence 返回当前文档与是否仍在 TTL 内（45 秒）。
func (c *wsClient) presence(now time.Time, ttl time.Duration) uint {
	c.presenceMu.Lock()
	defer c.presenceMu.Unlock()
	if c.presenceDoc == 0 || now.Sub(c.presenceAt) > ttl {
		return 0
	}
	return c.presenceDoc
}

func newWSClient(conn *websocket.Conn, tokenID string) *wsClient {
	return &wsClient{
		conn:    conn,
		tokenID: tokenID,
		send:    make(chan []byte, wsSendQueue),
		closed:  make(chan struct{}),
	}
}

func (c *wsClient) writeJSON(value any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteJSON(value)
}

// close 关闭连接并停止写循环，可重复调用。
func (c *wsClient) close() {
	c.closeOnce.Do(func() {
		close(c.closed)
		_ = c.conn.Close()
	})
}

// enqueue 把已编码的消息放进该连接的发送队列，不阻塞调用方（广播主循环）。
func (c *wsClient) enqueue(data []byte) {
	select {
	case <-c.closed:
		return
	default:
	}
	select {
	case c.send <- data:
	default:
		// 队列已满：客户端处理不过来，立即断开。
		c.close()
	}
}

// writeLoop 是该连接唯一的常规写者，保证同一连接不会并发写。
func (c *wsClient) writeLoop() {
	for {
		select {
		case data := <-c.send:
			c.mu.Lock()
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err := c.conn.WriteMessage(websocket.TextMessage, data)
			c.mu.Unlock()
			if err != nil {
				c.close()
				return
			}
		case <-c.closed:
			return
		}
	}
}

type wsHub struct {
	mu      sync.RWMutex
	clients map[uint]map[*wsClient]struct{}
}

func newWSHub() *wsHub {
	return &wsHub{clients: map[uint]map[*wsClient]struct{}{}}
}

func (h *wsHub) add(userID uint, client *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[userID] == nil {
		h.clients[userID] = map[*wsClient]struct{}{}
	}
	h.clients[userID][client] = struct{}{}
}

func (h *wsHub) remove(userID uint, client *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.clients[userID]
	delete(set, client)
	if len(set) == 0 {
		delete(h.clients, userID)
	}
}

func (h *wsHub) closeMatching(userID uint, keepTokenID string, keep bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients[userID] {
		if (keep && client.tokenID != keepTokenID) || (!keep && client.tokenID == keepTokenID) {
			client.close()
			delete(h.clients[userID], client)
		}
	}
	if len(h.clients[userID]) == 0 {
		delete(h.clients, userID)
	}
}

func (h *wsHub) disconnectToken(userID uint, tokenID string) {
	h.closeMatching(userID, tokenID, false)
}

func (h *wsHub) disconnectExcept(userID uint, keepTokenID string) {
	h.closeMatching(userID, keepTokenID, true)
}

func (h *wsHub) disconnectAll(userID uint) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients[userID] {
		client.close()
	}
	delete(h.clients, userID)
}

// send 把同一条事件推送给多个用户的所有在线连接。写失败只关闭连接，不重试。
// 投递只写入每个连接自己的发送队列，不再串行阻塞在主循环里。
func (h *wsHub) send(userIDs []uint, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	seen := map[uint]bool{}
	targets := make([]*wsClient, 0, len(userIDs))
	h.mu.RLock()
	for _, id := range userIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		for client := range h.clients[id] {
			targets = append(targets, client)
		}
	}
	h.mu.RUnlock()

	for _, client := range targets {
		client.enqueue(data)
	}
}

// presenceTTL 是共读状态的存活窗口：超过 45 秒没有心跳的连接不再计入。
const presenceTTL = 45 * time.Second

// presenceCounts 返回每个文档当前在读的「不同连接」数。纯读、持读锁。
func (h *wsHub) presenceCounts(now time.Time) map[uint]int {
	counts := map[uint]int{}
	h.mu.RLock()
	for _, set := range h.clients {
		for client := range set {
			if docID := client.presence(now, presenceTTL); docID != 0 {
				counts[docID]++
			}
		}
	}
	h.mu.RUnlock()
	return counts
}

// broadcastPresence 每 10 秒把各文档的在读人数推给「正在读该文档」的连接。
// 只发聚合数字，不发任何身份信息；人数为 1 时不推送（前端回退到「最近读过」文案）。
func (h *wsHub) broadcastPresence(now time.Time) {
	counts := h.presenceCounts(now)
	if len(counts) == 0 {
		return
	}
	h.mu.RLock()
	targets := make(map[uint][]*wsClient)
	for _, set := range h.clients {
		for client := range set {
			docID := client.presence(now, presenceTTL)
			if docID != 0 {
				targets[docID] = append(targets[docID], client)
			}
		}
	}
	h.mu.RUnlock()
	for docID, clients := range targets {
		data, err := json.Marshal(gin.H{"type": "presence.count", "docID": docID, "count": counts[docID]})
		if err != nil {
			continue
		}
		for _, client := range clients {
			client.enqueue(data)
		}
	}
}

// wsUpgrader 把 token 放进 WebSocket 子协议，避免 JWT 出现在 URL 和访问日志里。
// 同时只允许同源、站点域名和本地开发地址发起连接。
func (a *API) wsUpgrader(token string) websocket.Upgrader {
	upgrader := websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024}
	if token != "" {
		upgrader.Subprotocols = []string{token}
	}
	upgrader.CheckOrigin = func(r *http.Request) bool {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			return true
		}
		if parsed, err := url.Parse(origin); err == nil && strings.EqualFold(parsed.Host, r.Host) {
			return true
		}
		return originAllowed(a.Cfg, origin)
	}
	return upgrader
}

func wsProtocolToken(r *http.Request) string {
	protocols := websocket.Subprotocols(r)
	for _, protocol := range protocols {
		if strings.HasPrefix(protocol, "ey") && strings.Count(protocol, ".") == 2 {
			return protocol
		}
	}
	// 不再把“任意单个子协议”当成 token：业务子协议（如 "chat"）会被误当凭据，
	// 真正需要的兼容路径已有 Authorization 头与 folio_token Cookie 兜底。
	return ""
}

// WebSocket 建立实时连接。浏览器无法设置 Authorization 头，凭据走 httpOnly 的
// folio_token Cookie；子协议与 Authorization 头保留给脚本与旧客户端兼容。
// 不支持 ?token= 查询串：令牌会出现在 URL、访问日志和代理日志里。
func (a *API) WebSocket(c *gin.Context) {
	token := wsProtocolToken(c.Request)
	if token == "" {
		header := c.GetHeader("Authorization")
		token = header
		if len(header) > 7 && header[:7] == "Bearer " {
			token = header[7:]
		}
	}
	if token == "" {
		if cookie, err := c.Request.Cookie(authTokenCookie); err == nil {
			token = cookie.Value
		}
	}
	user, claims := a.userFromToken(token, c.Request.Context())
	if user == nil || claims == nil {
		fail(c, http.StatusUnauthorized, "请先登录")
		return
	}
	switch a.checkSession(user, claims) {
	case sessionTransient:
		// 握手期间 DB 抖动：给个可重试的 503，别让前端误判成凭据失效。
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
			"error":     "登录状态暂时无法校验，请稍后重试",
			"transient": true,
		})
		return
	case sessionInvalid:
		fail(c, http.StatusUnauthorized, "请先登录")
		return
	}

	upgrader := a.wsUpgrader(token)
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	a.serveWS(c, user, claims, conn)
}

// serveWS 接管一条已升级的连接：注册进 Hub、启动写循环与心跳，并跑读循环。
// 所有 goroutine 与连接的清理都挂在 defer 上，任何出口（就绪帧写失败、
// 读循环报错、心跳判定会话失效）都必须走到同一套清理，否则异常出口会把
// 连接对象和 25 秒心跳一起留在 Hub 里，被反复"建连即断"拖到耗尽进程。
func (a *API) serveWS(c *gin.Context, user *models.User, claims *tokenClaims, conn *websocket.Conn) {
	client := newWSClient(conn, claims.ID)
	done := make(chan struct{})
	a.Hub.add(user.ID, client)
	go client.writeLoop()
	defer func() {
		a.Hub.remove(user.ID, client)
		client.close()
	}()
	defer close(done)

	if err := client.writeJSON(gin.H{"type": "ready", "userID": user.ID}); err != nil {
		return
	}
	conn.SetReadLimit(4096)
	_ = conn.SetReadDeadline(time.Now().Add(75 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(75 * time.Second))
	})

	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		ticks := 0
		for {
			select {
			case <-ticker.C:
				// 长连接不能只在握手时校验一次：会话被撤销/登出后要能在两分钟内断开。
				ticks++
				if ticks%5 == 0 && !a.sessionValidByTokenID(c.Request.Context(), user.ID, claims.ID) {
					client.close()
					return
				}
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					client.close()
					return
				}
			case <-done:
				return
			}
		}
	}()

	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		if messageType != websocket.TextMessage {
			continue
		}
		// 客户端通过 presence.view 上报「我正在读哪篇」；离开时 docID=0。
		var msg struct {
			Type  string `json:"type"`
			DocID uint   `json:"docID"`
		}
		if json.Unmarshal(payload, &msg) == nil && msg.Type == "presence.view" {
			client.setPresence(msg.DocID)
			// 立回一次当前人数，避免等满 10 秒才显示。
			if msg.DocID != 0 {
				counts := a.Hub.presenceCounts(time.Now())
				if count := counts[msg.DocID]; count > 0 {
					_ = client.writeJSON(gin.H{"type": "presence.count", "docID": msg.DocID, "count": count})
				}
			}
		}
	}
}

// StartPresenceBroadcast 起一个 10 秒周期的共读人数广播。由 main 在启动时调用一次。
func (a *API) StartPresenceBroadcast(stop <-chan struct{}) {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				a.Hub.broadcastPresence(time.Now())
			}
		}
	}()
}
