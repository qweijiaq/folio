package handlers

import (
	"testing"
	"time"

	"folio/server/models"
)

func TestSiteSettingCacheExpiry(t *testing.T) {
	var c siteSettingCache
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }

	if _, ok := c.get(); ok {
		t.Fatal("空缓存不应命中")
	}
	want := models.SiteSetting{SiteName: "甲站"}
	c.put(want)
	got, ok := c.get()
	if !ok || got.SiteName != "甲站" {
		t.Fatalf("刚写入的缓存应命中，实际 ok=%v setting=%q", ok, got.SiteName)
	}

	now = now.Add(siteSettingCacheTTL - time.Millisecond)
	if _, ok := c.get(); !ok {
		t.Fatal("TTL 内应命中")
	}
	now = now.Add(time.Millisecond)
	if _, ok := c.get(); ok {
		t.Fatal("达到 TTL 后应过期")
	}

	c.put(want)
	c.invalidate()
	if _, ok := c.get(); ok {
		t.Fatal("invalidate 后不应命中")
	}
}
