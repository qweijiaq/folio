package handlers_test

import (
	"net/http"
	"strings"
	"testing"
)

// 三类上传都必须经过 storage.Manager 并各归子目录：images/ / attachments/ / media/。
// local 模式下表现为上传目录下的同名子目录；切到七牛时 key 结构一致，
// 不会把所有文件混在桶根、也不依赖哪一类上传绕开了存储层直接写盘。
func TestUploadsRouteThroughStorageWithTypePrefix(t *testing.T) {
	s := newTestAPI(t)
	// 第一个注册用户即超管，后面的 promotAdmin 用它提权。
	rootToken, _ := s.register(t, "uproot")
	readerToken, _ := s.register(t, "upreader")
	adminToken := s.promoteAdmin(t, rootToken, "upstaff")

	// 图片：普通用户可传，落在 images/ 下。
	status, img := s.upload(t, readerToken, "file", "a.png", minimalPNG)
	if status != http.StatusCreated {
		t.Fatalf("图片上传失败: %d %v", status, img)
	}
	if url, _ := img["url"].(string); !strings.Contains(url, "/uploads/images/") {
		t.Fatalf("图片应落在 images/ 子目录，实际 %q", url)
	}

	// 附件：staff 可传，落在 attachments/ 下。
	status, att := s.uploadTo(t, "/api/attachments", adminToken, "file", "b.png", minimalPNG)
	if status != http.StatusCreated {
		t.Fatalf("附件上传失败: %d %v", status, att)
	}
	if url, _ := obj(att, "attachment")["url"].(string); !strings.Contains(url, "/uploads/attachments/") {
		t.Fatalf("附件应落在 attachments/ 子目录，实际 %v", att)
	}

	// 媒体：staff 可传，落在 media/ 下。
	status, med := s.uploadMedia(t, adminToken, "image", "c.png", "image/png", minimalPNG, nil)
	if status != http.StatusCreated {
		t.Fatalf("媒体上传失败: %d %v", status, med)
	}
	if url, _ := obj(med, "asset")["fileURL"].(string); !strings.Contains(url, "/uploads/media/") {
		t.Fatalf("媒体应落在 media/ 子目录，实际 %v", med)
	}
}
