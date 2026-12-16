package handlers_test

import (
	"net/http"
	"testing"

	"folio/server/models"
)

// 删除用户必须连带清掉留言、提问、勘误、策展与媒体资产：
// 旧实现只清文档/评论/私信，公开页会长出「没有作者的留言」，
// 对象存储里的媒体也永远无人认领。这是第 4 条的后端守卫。
func TestPurgeUserRemovesOwnedContent(t *testing.T) {
	s := newTestAPI(t)
	adminToken, _ := s.register(t, "purgeadmin")
	_, readerID := s.register(t, "purgerreader")

	// 留言、提问、勘误（对作者的一篇文章）、策展。
	legacyRow(t, s, &models.Shout{UserID: readerID, Content: "历史留言"})
	legacyRow(t, s, &models.Question{UserID: readerID, Content: "历史提问"})
	legacyRow(t, s, &models.Collection{OwnerID: readerID, Title: "历史策展"})
	status, created := s.do(t, "POST", "/api/docs", adminToken, map[string]any{
		"kind": "article", "title": "被勘误的文章", "content": "x", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	legacyRow(t, s, &models.Erratum{UserID: readerID, DocumentID: docID, Content: "旧勘误"})

	// 直接落一条媒体资产记录（上传走 multipart，这里只验证清理口径）。
	asset := models.MediaAsset{AssetType: models.AssetImage, Title: "孤图", FileURL: "/uploads/x.png", AuthorID: readerID, Provider: "local", Path: "2026/12/x.png"}
	if err := s.api.DB.Create(&asset).Error; err != nil {
		t.Fatalf("创建媒体资产失败: %v", err)
	}

	status, _ = s.do(t, "DELETE", "/api/admin/users/"+itoa(readerID), adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("删除用户失败: %d", status)
	}

	for _, q := range []struct {
		name  string
		model any
		where string
		arg   any
	}{
		{"留言", &models.Shout{}, "user_id = ?", readerID},
		{"提问", &models.Question{}, "user_id = ?", readerID},
		{"勘误", &models.Erratum{}, "user_id = ?", readerID},
		{"策展", &models.Collection{}, "owner_id = ?", readerID},
		{"媒体资产", &models.MediaAsset{}, "author_id = ?", readerID},
	} {
		var n int64
		if err := s.api.DB.Model(q.model).Where(q.where, q.arg).Count(&n).Error; err != nil {
			t.Fatalf("统计%s失败: %v", q.name, err)
		}
		if n != 0 {
			t.Fatalf("删除用户后仍有 %d 条%s残留", n, q.name)
		}
	}
}

// 删除文章要连带清掉指向它的勘误与策展条目；合集因此变空时整条删除，
// 否则公开策展页会留下点进去 404 的死条目。
func TestDeleteDocPrunesErrataAndCollections(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, ownerID := s.register(t, "pruneowner")
	_, readerID := s.register(t, "prunereader")

	mk := func(title string) uint {
		status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
			"kind": "article", "title": title, "content": "x", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("创建文章 %s 失败: %d", title, status)
		}
		return uint(number(obj(created, "doc")["id"]))
	}
	keepID := mk("保留的文章")
	dropID := mk("要删的文章")

	legacyRow(t, s, &models.Erratum{UserID: readerID, DocumentID: dropID, Content: "旧勘误"})

	fixture := models.Collection{OwnerID: ownerID, Title: "混合策展", Items: []models.CollectionItem{{Kind: "article", ID: keepID}, {Kind: "article", ID: dropID}}}
	dead := models.Collection{OwnerID: ownerID, Title: "旧策展", Items: []models.CollectionItem{{Kind: "article", ID: dropID}}}
	legacyRow(t, s, &fixture)
	legacyRow(t, s, &dead)
	mixedID, deadID := fixture.ID, dead.ID
	status, _ := s.do(t, "DELETE", "/api/docs/"+itoa(dropID), ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("删除文章失败: %d", status)
	}

	var errata int64
	s.api.DB.Model(&models.Erratum{}).Where("document_id = ?", dropID).Count(&errata)
	if errata != 0 {
		t.Fatalf("删文后仍残留 %d 条勘误", errata)
	}

	var mixed models.Collection
	if err := s.api.DB.First(&mixed, mixedID).Error; err != nil {
		t.Fatalf("混合策展应保留: %v", err)
	}
	for _, item := range mixed.Items {
		if item.ID == dropID {
			t.Fatalf("混合策展仍引用被删文章: %+v", mixed.Items)
		}
	}
	if len(mixed.Items) != 1 || mixed.Items[0].ID != keepID {
		t.Fatalf("混合策展应只剩保留的文章: %+v", mixed.Items)
	}

	var deadCount int64
	s.api.DB.Model(&models.Collection{}).Where("id = ?", deadID).Count(&deadCount)
	if deadCount != 0 {
		t.Fatalf("只剩死链的策展应整条删除，实际仍存在")
	}
}
