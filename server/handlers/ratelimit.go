package handlers

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type rateWindow struct {
	count int
	reset time.Time
}

// maxRateEntries 给限流条目数一个硬上限：key 里含客户端 IP（甚至可被 X-Forwarded-For 伪造），
// 无上限增长会在被刷时直接吃光内存。
const maxRateEntries = 1 << 14

// maxSweepPerPass 限制单次清理最多扫描的条目数，避免在全局锁内做无界遍历。
const maxSweepPerPass = 512

// rateLimiter 是单进程内的固定窗口限流器。个人站点通常只跑一个实例，
// 这样不需要额外依赖；多实例部署时可以再换成 Redis 实现。
type rateLimiter struct {
	mu        sync.Mutex
	entries   map[string]*rateWindow
	lastSweep time.Time
}

// newRateLimiter 创建内存限流器。
func newRateLimiter() *rateLimiter {
	return &rateLimiter{entries: map[string]*rateWindow{}, lastSweep: time.Now()}
}

// Allow 判断指定键在时间窗口内是否未超限。
func (l *rateLimiter) Allow(key string, limit int, window time.Duration) (bool, time.Duration) {
	if key == "" || limit <= 0 || window <= 0 {
		return true, 0
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweepLocked(now)

	entry := l.entries[key]
	if entry == nil || !now.Before(entry.reset) {
		if entry == nil {
			l.ensureRoomLocked(now)
		}
		l.entries[key] = &rateWindow{count: 1, reset: now.Add(window)}
		return true, 0
	}
	if entry.count >= limit {
		retry := time.Until(entry.reset)
		if retry < time.Second {
			retry = time.Second
		}
		return false, retry
	}
	entry.count++
	return true, 0
}

// Reset 清除指定键的限流记录。
func (l *rateLimiter) Reset(key string) {
	if key == "" {
		return
	}
	l.mu.Lock()
	delete(l.entries, key)
	l.mu.Unlock()
}

// sweepLocked 做有界的增量清理：每轮最多扫描 maxSweepPerPass 个条目，
// 避免 map 变大后在临界区内做全表遍历阻塞所有请求。
func (l *rateLimiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = now
	scanned := 0
	for key, entry := range l.entries {
		if !now.Before(entry.reset) {
			delete(l.entries, key)
		}
		scanned++
		if scanned >= maxSweepPerPass {
			return
		}
	}
}

// ensureRoomLocked 保证 entries 有界：先清过期条目，仍然满时按最坏情况丢弃一小批条目，
// 让限流器自身不会成为内存放大面。
func (l *rateLimiter) ensureRoomLocked(now time.Time) {
	if len(l.entries) < maxRateEntries {
		return
	}
	for key, entry := range l.entries {
		if !now.Before(entry.reset) {
			delete(l.entries, key)
		}
	}
	if len(l.entries) < maxRateEntries {
		return
	}
	drop := len(l.entries)/8 + 1
	for key := range l.entries {
		delete(l.entries, key)
		drop--
		if drop <= 0 {
			return
		}
	}
}

// userRateKey 生成按用户区分的限流键。
func userRateKey(prefix string, id uint) string {
	return prefix + ":user:" + strconv.FormatUint(uint64(id), 10)
}

// ipRateKey 生成按 IP 区分的限流键。
func ipRateKey(prefix, ip string) string {
	return prefix + ":ip:" + ip
}

// tooMany 返回 429 响应并设置重试等待时间。
func tooMany(c *gin.Context, retry time.Duration) {
	seconds := int(retry.Round(time.Second) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	c.Header("Retry-After", strconv.Itoa(seconds))
	fail(c, http.StatusTooManyRequests, "操作过于频繁，请稍后再试")
}
