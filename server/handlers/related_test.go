package handlers_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"folio/server/models"
)

func TestRelatedDocsFindsOldTaggedDocBeyondLatestWindow(t *testing.T) {
	s := newTestAPI(t)
	_, authorID := s.register(t, "relatedowner")
	s.api.DB.Exec("PRAGMA foreign_keys = OFF")
	defer s.api.DB.Exec("PRAGMA foreign_keys = ON")
	base := time.Now().Add(-30 * 24 * time.Hour)
	old := models.Document{
		Kind: models.KindArticle, Title: "很老的同标签文章", Content: "老但相关。",
		Tags: []string{"分布式"}, Status: models.StatusPublished, AuthorID: authorID,
	}
	old.CreatedAt = base
	if err := s.api.DB.Create(&old).Error; err != nil {
		t.Fatalf("创建老文章失败: %v", err)
	}
	fillers := make([]models.Document, 0, 120)
	for i := 0; i < 120; i++ {
		doc := models.Document{
			Kind:    models.KindArticle,
			Title:   fmt.Sprintf("新内容 %03d", i),
			Content: "无关。", Tags: []string{"无关"},
			Status: models.StatusPublished, AuthorID: authorID,
		}
		doc.CreatedAt = base.Add(time.Duration(i+1) * time.Hour)
		fillers = append(fillers, doc)
	}
	if err := s.api.DB.CreateInBatches(&fillers, 100).Error; err != nil {
		t.Fatalf("批量创建填充内容失败: %v", err)
	}
	current := models.Document{
		Kind: models.KindArticle, Title: "新的同标签文章", Content: "当前页。",
		Tags: []string{"分布式"}, Status: models.StatusPublished, AuthorID: authorID,
	}
	current.CreatedAt = base.Add(200 * time.Hour)
	if err := s.api.DB.Create(&current).Error; err != nil {
		t.Fatalf("创建当前文章失败: %v", err)
	}
	status, related := s.do(t, "GET", "/api/docs/"+itoa(current.ID)+"/related", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取相关推荐失败: %d %v", status, related)
	}
	found := false
	for _, item := range list(related, "items") {
		if uint(number(item.(map[string]any)["id"])) == old.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("最新窗口之外的旧同标签文章应进入相关推荐: %v", related)
	}
}
