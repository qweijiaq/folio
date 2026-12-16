package cache

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache 封装可选的 Redis。地址为空或连接失败时所有方法自动降级，
// 站点仍然可以只用数据库运行。
type Cache struct {
	mu     sync.RWMutex
	client *redis.Client
}

// New 根据地址创建缓存客户端；地址为空时返回未启用实例。
func New(addr, password string, db int) *Cache {
	if addr == "" {
		log.Println("未配置 FOLIO_REDIS_ADDR，Redis 功能关闭")
		return &Cache{}
	}
	// 缓存是可选的加速组件，命令超时必须短于业务请求的容忍度：
	// 否则 Redis 卡住时会把认证等热路径一起拖慢。禁用自动重试，
	// 失败立刻降级到数据库，不再让重试放大延迟。
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		DialTimeout:  time.Second,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
		PoolTimeout:  200 * time.Millisecond,
		PoolSize:     20,
		MinIdleConns: 2,
		MaxRetries:   0,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Printf("Redis 连接失败，降级为无缓存模式: %v", err)
		_ = client.Close()
		return &Cache{}
	}
	log.Printf("Redis 已连接: %s", addr)
	return &Cache{client: client}
}

// conn 返回当前客户端快照，Close 之后一律返回 nil，避免继续向已关闭的客户端发命令。
func (c *Cache) conn() *redis.Client {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.client
}

// Enabled 报告缓存客户端是否已启用。
func (c *Cache) Enabled() bool {
	return c.conn() != nil
}

// Ping 检查缓存服务连通性。
func (c *Cache) Ping(ctx context.Context) error {
	client := c.conn()
	if client == nil {
		return nil
	}
	return client.Ping(ctx).Err()
}

// Close 可重复调用：先摘下客户端再置空，保证幂等且 Close 后 Enabled() 为 false。
func (c *Cache) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	client := c.client
	c.client = nil
	c.mu.Unlock()
	if client != nil {
		_ = client.Close()
	}
}

// Blacklist 把已登出的 JWT 放进黑名单，直到它自然过期。
// Redis 未启用时这里什么也不做，仅依赖数据库里的会话撤销记录作为权威依据。
func (c *Cache) Blacklist(ctx context.Context, jti string, ttl time.Duration) error {
	client := c.conn()
	if client == nil || jti == "" || ttl <= 0 {
		return nil
	}
	err := client.Set(ctx, "folio:jwt:blacklist:"+jti, "1", ttl).Err()
	if err != nil {
		log.Printf("写入 JWT 黑名单失败 jti=%s…: %v", jtiPrefix(jti), err)
	}
	return err
}

// IsBlacklisted 判断会话标识是否已被加入黑名单。
func (c *Cache) IsBlacklisted(ctx context.Context, jti string) bool {
	client := c.conn()
	if client == nil || jti == "" {
		return false
	}
	// 认证路径上的查询单独限时，Redis 抖动时快速降级而不是拖住请求。
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	n, err := client.Exists(ctx, "folio:jwt:blacklist:"+jti).Result()
	if err != nil {
		// 语义保持不变（以数据库会话为准），但不再静默吞掉错误。
		log.Printf("查询 JWT 黑名单失败 jti=%s…: %v", jtiPrefix(jti), err)
		return false
	}
	return n > 0
}

// jtiPrefix 只取 jti 前几位，日志里不出现完整令牌标识。
func jtiPrefix(jti string) string {
	if len(jti) <= 8 {
		return jti
	}
	return jti[:8]
}

// MarkView 在 TTL 内只允许同一个人/同一 IP 计数一次。Redis 关闭时始终计数。
func (c *Cache) MarkView(ctx context.Context, docID uint, viewer string, ttl time.Duration) bool {
	client := c.conn()
	if client == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	ok, err := client.SetNX(ctx, fmt.Sprintf("folio:view:%d:%s", docID, viewer), "1", ttl).Result()
	if err != nil {
		log.Printf("阅读计数去重失败 doc=%d: %v", docID, err)
		return true
	}
	return ok
}
