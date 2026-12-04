package handlers

import (
	"testing"
	"time"
)

// 共读计数只统计 TTL 内的连接，过期与离开都归零。
func TestPresenceTTLAndLeave(t *testing.T) {
	hub := newWSHub()
	a := newWSClient(nil, "tok-a")
	b := newWSClient(nil, "tok-b")
	hub.add(1, a)
	hub.add(2, b)

	a.setPresence(42)
	b.setPresence(42)
	counts := hub.presenceCounts(time.Now())
	if counts[42] != 2 {
		t.Fatalf("同一文档应有 2 人在读: %v", counts)
	}

	// 离开（docID=0）后清掉。
	b.setPresence(0)
	counts = hub.presenceCounts(time.Now())
	if counts[42] != 1 {
		t.Fatalf("离开后应剩 1 人: %v", counts)
	}

	// 模拟 TTL 过期：把心跳时间推到 46 秒前。
	a.presenceMu.Lock()
	a.presenceAt = time.Now().Add(-46 * time.Second)
	a.presenceMu.Unlock()
	counts = hub.presenceCounts(time.Now())
	if counts[42] != 0 {
		t.Fatalf("过期后应为 0: %v", counts)
	}
}

func TestPresenceRemoveClearsClient(t *testing.T) {
	hub := newWSHub()
	a := newWSClient(nil, "tok")
	hub.add(1, a)
	a.setPresence(7)
	if hub.presenceCounts(time.Now())[7] != 1 {
		t.Fatal("加入后应有 1 人")
	}
	hub.remove(1, a)
	if hub.presenceCounts(time.Now())[7] != 0 {
		t.Fatal("移除连接后应为 0")
	}
}
