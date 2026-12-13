package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCoverLifecycle(t *testing.T) {
	a := fixture(t)
	a.secret = "fixture"
	a.text = "deepseek-flash"
	ctx := context.Background()
	now := time.Now()
	if ok, e := a.processCover(ctx, now); ok || e != nil {
		t.Fatal("reviewed apps requeued", e)
	}
	entry := Resource{Kind: "app", URL: "https://www.soundgarden.example.org/screens?id=42#local", Title: "试音台", Description: "从文字描述合成环境音效", Category: "音乐音频", Tags: []string{"音效合成"}, Confirmed: true}
	item, added, err := storeResource(a.db, entry, "手动收录", "local")
	if err != nil || !added {
		t.Fatal(err)
	}
	jpegData, e := homepages.ReadFile("homepages/napkin.ai.jpg")
	if e != nil {
		t.Fatal(e)
	}
	// Mock generated geometry, never a domain lookup in the production fallback.
	modelReply, e := homepages.ReadFile("homepages/gamma.app.json")
	if e != nil {
		t.Fatal(e)
	}
	var requests []string
	accept := false
	a.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		var data []byte
		switch req.URL.Host {
		case "image.thum.io":
			requests = append(requests, "capture")
			if !strings.HasSuffix(req.URL.String(), "/https://www.soundgarden.example.org/") || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
				t.Fatal("URL or credentials exposed")
			}
			data = jpegData
		case "api.deepseek.com":
			b, _ := io.ReadAll(req.Body)
			if bytes.Contains(b, []byte("screens?id")) || bytes.Contains(b, []byte("#local")) {
				t.Fatal("sent private link data")
			}
			var content string
			if bytes.Contains(b, []byte("image_url")) {
				requests = append(requests, "review")
				out, _ := json.Marshal(map[string]bool{"usable": accept})
				content = string(out)
			} else {
				requests = append(requests, "draw")
				for _, word := range []string{item.Title, item.Description, item.Tags[0]} {
					if !bytes.Contains(b, []byte(word)) {
						t.Fatal("missing app-specific generation input", word)
					}
				}
				content = string(modelReply)
			}
			data, _ = json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
		default:
			t.Fatal("unexpected upstream host")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	if ok, e := a.processCover(ctx, now); !ok || e != nil {
		t.Fatal("failed to fall back", e)
	}
	if got := strings.Join(requests, ","); got != "capture,review,draw" {
		t.Fatal(got)
	}
	var kind, ver string
	read := func() {
		if e := a.db.QueryRow("SELECT kind,version FROM covers WHERE item=?", item.ID).Scan(&kind, &ver); e != nil {
			t.Fatal(e)
		}
	}
	read()
	if kind != illustration {
		t.Fatal("challenge should trigger drawing")
	}
	h := a.handler(t.TempDir())
	endpoint := "resources/" + item.ID + "/cover/"
	old := ver
	art := call(t, h, "GET", endpoint+ver, nil, 200)
	if !bytes.HasPrefix(art, []byte("<svg")) {
		t.Fatal("drawing unavailable")
	}
	if ok, e := a.processCover(ctx, now.Add(time.Hour)); ok || e != nil {
		t.Fatal("retry too early")
	}
	// Keep other shipped illustrations outside this simulated retry window.
	if _, e := a.db.Exec("UPDATE covers SET retry=0 WHERE item!=?", item.ID); e != nil {
		t.Fatal(e)
	}
	accept = true
	if ok, e := a.processCover(ctx, now.Add(8*24*time.Hour)); !ok || e != nil {
		t.Fatal("missed retry", e)
	}
	read()
	if kind != screenshot || ver == old || strings.Join(requests, ",") != "capture,review,draw,capture,review" {
		t.Fatal("replacement failed", requests, kind)
	}
	if !bytes.HasPrefix(call(t, h, "GET", endpoint+ver, nil, 200), []byte{0xff, 0xd8}) {
		t.Fatal("jpeg unavailable")
	}
	call(t, h, "GET", endpoint+old, nil, 404)
	entry.URL = "https://another.example.org/"
	call(t, h, "PUT", "resources/"+item.ID, entry, 200)
	call(t, h, "GET", endpoint+ver, nil, 404)
}

func TestRejectUnsafeArt(t *testing.T) {
	b, e := homepages.ReadFile("homepages/lovable.dev.json")
	if e != nil {
		t.Fatal(e)
	}
	var art scene
	if json.Unmarshal(b, &art) != nil {
		t.Fatal("invalid scene")
	}
	art.Caption = `<script>alert(0)</script>`
	if svg, err := art.svg(); err != nil || bytes.Contains(svg, []byte("<script")) {
		t.Fatal("untrusted caption")
	}
	art.Layers[0].D = `M 0 0 " /><script>`
	if _, err := art.svg(); err == nil {
		t.Fatal("markup accepted")
	}
	art.Layers[0].D = "M 0 0 L 30 10"
	art.Layers[0].Fill = "url(https://example.org)"
	if _, err := art.svg(); err == nil {
		t.Fatal("link accepted")
	}
}

func TestCoverChangeDuringRendering(t *testing.T) {
	a := fixture(t)
	x := Resource{Kind: "app", URL: "https://studio.example.org", Title: "空间预览", Description: "智能生成室内设计预览", Category: appCats[0]}
	app, _, _ := storeResource(a.db, x, "DeepSeek 检索", "")
	a.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "image.thum.io" {
			if _, err := a.db.Exec("DELETE FROM resources WHERE id=?", app.ID); err != nil {
				t.Fatal(err)
			}
		}
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	if ok, e := a.processCover(context.Background(), time.Now()); !ok || e != nil {
		t.Fatal("concurrent removal", e)
	}
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM covers WHERE item=?", app.ID).Scan(&n); err != nil || n != 0 {
		t.Fatal("resurrected cover")
	}
}
