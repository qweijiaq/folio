package handlers_test

import (
	"testing"

	"folio/server/models"
)

func TestSharedReadingFilters(t *testing.T) {
	s := newTestAPI(t)
	author, _ := s.register(t, "filterauthor")
	reader, _ := s.register(t, "filterreader")
	for _, kind := range []string{"article", "doc"} {
		code, data := s.do(t, "POST", "/api/docs", author, map[string]any{"title": "test" + kind, "kind": kind, "abstract": "sharedkey", "content": "正文", "status": "published"})
		if code != 201 {
			t.Fatal(code, data)
		}
		path := "/api/docs/" + itoa(uint(number(obj(data, "doc")["id"])))
		if code, _ := s.do(t, "GET", path, reader, nil); code != 200 {
			t.Fatal(code)
		}
		if code, _ := s.do(t, "POST", path+"/favorite", reader, nil); code != 200 {
			t.Fatal(code)
		}
	}
	if err := s.api.DB.Model(&models.Document{}).Where("title = ?", "testarticle").Update("draft_title", "private-version").Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/me/favorites", "/api/me/history"} {
		code, data := s.do(t, "GET", path+"?q=testarticle", reader, nil)
		if code != 200 || len(list(data, "items")) != 1 {
			t.Fatal(code, data)
		}
		item := list(data, "items")[0].(map[string]any)
		if path == "/api/me/history" {
			item = obj(item, "doc")
		}
		if item["draftTitle"] != nil || item["title"] != "testarticle" {
			t.Fatalf("unexpected reading metadata: %v", item)
		}

		for _, tc := range []struct {
			query string
			total int
		}{{"q=sharedkey", 2}, {"kind=doc&q=sharedkey", 1}, {"kind=article&q=testdoc", 0}, {"q=testarticle", 1}, {"q=%25", 0}} {
			code, data := s.do(t, "GET", path+"?pageSize=1&"+tc.query, reader, nil)
			if code != 200 || int(number(data["total"])) != tc.total || len(list(data, "items")) != min(tc.total, 1) {
				t.Fatalf("%s %s: %d %v", path, tc.query, code, data)
			}
		}
	}
}

func TestAttachmentScopeAndImageReferences(t *testing.T) {
	s := newTestAPI(t)
	owner, uid := s.register(t, "fileowner")
	staff := s.promoteAdmin(t, owner, "filestaff")
	reader, _ := s.register(t, "filereader")
	img := models.Image{UserID: uid, Filename: "note.png", Provider: "local", Path: "images/note.png", URL: "/uploads/images/note.png"}
	legacyRow(t, s, &img)
	for _, token := range []string{owner, staff} {
		code, data := s.do(t, "POST", "/api/docs", token, map[string]any{"title": "manual", "kind": "doc", "private": true, "content": "正文", "status": "draft", "attachments": []map[string]any{{"kind": "file", "title": "note.png", "url": img.URL, "size": 45}}})
		if code != 201 {
			t.Fatal(code, data)
		}
	}
	for _, tc := range []struct {
		token string
		total int
	}{{owner, 2}, {staff, 1}, {reader, 0}} {
		code, data := s.do(t, "GET", "/api/admin/attachments?q=manual&pageSize=1", tc.token, nil)
		if tc.total == 0 {
			if code != 403 {
				t.Fatal(code)
			}
			continue
		}
		if code != 200 || int(number(data["total"])) != tc.total || len(list(data, "items")) != 1 {
			t.Fatal(code, data)
		}
		file := list(list(data, "items")[0].(map[string]any), "files")[0].(map[string]any)
		if file["url"] != nil || number(file["size"]) != 45 || file["title"] != "note.png" {
			t.Fatal(file)
		}
	}
	if code, data := s.do(t, "DELETE", "/api/images/"+itoa(img.ID), owner, nil); code != 409 {
		t.Fatal(code, data)
	}
	if err := s.api.DB.First(&img, img.ID).Error; err != nil {
		t.Fatal(err)
	}
}

func TestAccessCaptchaCompatibility(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "accessuser")
	reader, _ := s.register(t, "accessreader")
	const endpoint = "/api/admin/access"
	if code, _ := s.do(t, "PUT", endpoint, reader, map[string]any{"loginCaptcha": true}); code != 403 {
		t.Fatal(code)
	}
	for _, body := range []map[string]any{{"allowRegister": true, "loginCaptcha": true}, {"allowRegister": false}} {
		if code, data := s.do(t, "PUT", endpoint, owner, body); code != 200 || obj(data, "access")["loginCaptcha"] != true {
			t.Fatal(code, data)
		}
		if code, data := s.do(t, "GET", endpoint, owner, nil); code != 200 || data["loginCaptcha"] != true {
			t.Fatal(code, data)
		}
	}
}
