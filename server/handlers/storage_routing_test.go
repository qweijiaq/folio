package handlers_test

import (
	"net/http"
	"strings"
	"testing"

	"folio/server/config"
)

// 图片和附件上传都必须经过 storage.Manager 并各归子目录：images/ / attachments/。
// local 模式下表现为上传目录下的同名子目录；切到七牛时 key 结构一致，
// 不会把所有文件混在桶根、也不依赖哪一类上传绕开了存储层直接写盘。
func TestUploadsRouteThroughStorageWithTypePrefix(t *testing.T) {
	s := newTestAPI(t)
	// 第一个注册用户即超管，后面的 promotAdmin 用它提权。
	rootToken, _ := s.register(t, "uproot")
	adminToken := s.promoteAdmin(t, rootToken, "upstaff")

	// 图片：管理员可传，落在 images/ 下。
	status, img := s.upload(t, adminToken, "file", "a.png", minimalPNG)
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

}

// minimalPNG 是最小合法 PNG 头（含 IHDR chunk），足以让 http.DetectContentType 判成 image/png。
var minimalPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89,
}

func TestIndependentAttachmentLimit(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) { cfg.MaxUploadMB = 1; cfg.MaxAttachmentMB = 2 })
	token, _ := s.register(t, "uploadlimit")
	payload := make([]byte, 2<<20)
	status, data := s.uploadTo(t, "/api/attachments", token, "file", "book.pdf", payload)
	if status != http.StatusCreated || obj(data, "attachment")["size"] != float64(len(payload)) {
		t.Fatalf("limit: %d %v", status, data)
	}
	status, data = s.uploadTo(t, "/api/attachments", token, "file", "book.pdf", append(payload, 0))
	if status != http.StatusBadRequest || data["error"] != "附件不能超过 2MB" {
		t.Fatalf("over limit: %d %v", status, data)
	}
}
