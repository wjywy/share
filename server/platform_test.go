package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPublicIsolation(t *testing.T) {
	a := fixture(t)
	a.host = "hub.example.org"
	a.cookiePath = "/tool/share/"
	a.secret = "test-private"
	h := a.handler(t.TempDir())
	var cookies [2]*http.Cookie
	run := func(client int, method, path string, v any, status int) []byte {
		t.Helper()
		data, _ := json.Marshal(v)
		r := httptest.NewRequest(method, "https://"+a.host+"/api/"+path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://"+a.host)
		if cookies[client] != nil {
			r.AddCookie(cookies[client])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || strings.Contains(w.Body.String(), a.secret) {
			t.Fatalf("%s %s returned %d", method, path, w.Code)
		}
		if items := w.Result().Cookies(); len(items) > 0 {
			c := items[0]
			if !c.Secure || !c.HttpOnly || c.Path != a.cookiePath || c.SameSite != http.SameSiteLaxMode {
				t.Fatal("cookie configuration")
			}
			cookies[client] = c
		}
		return w.Body.Bytes()
	}
	var status struct{ Remote, Cloud, TextReady bool }
	json.Unmarshal(run(0, "GET", "status", nil, 200), &status)
	if !status.Remote || !status.Cloud || !status.TextReady {
		t.Fatal("missing cloud status")
	}
	run(0, "POST", "sync", struct{}{}, 403)
	run(0, "GET", "candidates", nil, 403)
	run(0, "DELETE", "clips/demo/visual", nil, 403)
	entry := Resource{Kind: "app", Title: "Studio", Description: "输入文字自动生成图像", Category: appCats[0], URL: "https://www.studio.example.org/?utm_campaign=foo"}
	run(0, "POST", "resources", entry, 400)
	entry.Confirmed = true
	var result struct {
		ID      string
		Created bool
	}
	json.Unmarshal(run(0, "POST", "resources", entry, 200), &result)
	if !result.Created || result.ID == "" {
		t.Fatal("missing entry")
	}
	path := "resources/" + result.ID
	run(0, "PUT", path+"/saved", map[string]bool{"saved": true}, 200)
	entry.URL = "https://studio.example.org/gallery"
	json.Unmarshal(run(1, "POST", "resources", entry, 200), &result)
	if result.Created {
		t.Fatal("duplicate host")
	}
	run(1, "PUT", path, entry, 404)
	run(1, "DELETE", path, nil, 404)
	for who := 0; who < 2; who++ {
		var cat struct{ Resources []Resource }
		json.Unmarshal(run(who, "GET", "library", nil, 200), &cat)
		x := cat.Resources[0]
		if x.ID != result.ID || x.Mine != (who == 0) || (x.Saved > 0) != (who == 0) || x.URL != "https://www.studio.example.org" {
			t.Fatalf("isolation error %+v", x)
		}
	}
	entry.URL = "https://gallery.example.org/"
	run(0, "PUT", path, entry, 200)
	entry.URL = "https://studio.example.org/"
	json.Unmarshal(run(1, "POST", "resources", entry, 200), &result)
	if !result.Created {
		t.Fatal("released domain still reserved")
	}
	run(0, "DELETE", path, nil, 200)
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM marks").Scan(&n); err != nil || n != 0 {
		t.Fatal("orphan bookmark")
	}
	c := Clip{URL: "https://www.douyin.com/video/7098765432123456789", Title: "月光", Category: categories[0], Notes: "private note", AI: AIProof{Basis: "作者声明", Method: "视频生成", Detail: "作者用可灵生成了整组海底镜头"}}
	json.Unmarshal(run(0, "POST", "clips", []Clip{c}, 200), &result)
	if !bytes.Contains(run(0, "GET", "library", nil, 200), []byte(c.Notes)) || bytes.Contains(run(1, "GET", "library", nil, 200), []byte(c.Notes)) {
		t.Fatal("notes isolation")
	}
	run(1, "PUT", "clips/"+result.ID, c, 404)
	run(1, "DELETE", "clips/"+result.ID, nil, 404)
	run(0, "DELETE", "clips/"+result.ID, nil, 200)
}
func TestResourceLimits(t *testing.T) {
	for _, v := range []string{"http://localhost", "https://192.168.1.1", "https://name:pass@example.org", "javascript:alert(0)", "https://example.org/?token=1234", "https://public.example.org/?url=https://abc.org", "https://home.lan"} {
		if _, _, e := resourceLink(v); e == nil {
			t.Error("accepted", v)
		}
	}
	x := Resource{Title: "自定义", Kind: "custom", Category: "提示词", Description: "这是一段自定义正文", Confirmed: true}
	if _, _, e := resourceData(x, "手动收录"); e == nil {
		t.Fatal("empty custom")
	}
	x.Body = "我的模板"
	if item, _, e := resourceData(x, "手动收录"); e != nil || len(item.Tags) == 0 {
		t.Fatal("text submission", e)
	}
}
func TestDailyShanghaiClaim(t *testing.T) {
	a := fixture(t)
	calls := 0
	source := Source{Name: "daily", Ready: true, discover: func(ctx context.Context) (string, error) { calls++; return "ok", nil }}
	a.feeds.list = []Source{source}
	before := time.Date(2026, 12, 1, 23, 59, 59, 0, time.UTC)
	ctx := context.Background()
	if a.due(ctx, before) || !a.due(ctx, before.Add(time.Second)) {
		t.Fatal("wrong local time")
	}
	b := newApp(a.db)
	b.feeds.list = []Source{source}
	if b.due(ctx, before.Add(time.Hour)) || !b.due(ctx, before.Add(25*time.Hour)) || calls != 2 {
		t.Fatal("bad calendar-day claim", calls)
	}
	b.feeds.at = "off"
	if b.due(ctx, before.Add(72*time.Hour)) {
		t.Fatal("disabled schedule")
	}
}
func TestDiscoveryGrounding(t *testing.T) {
	a := fixture(t)
	a.secret = "fake"
	for _, host := range []string{"news.example.org", "research.some.edu.cn", "techdigest.net", "join.graphics.io"} {
		if productSite(candidatePage{Source: host, URL: "https://" + host}, "Graphics", "Graphics") {
			t.Error("third party", host)
		}
	}
	hits := []hit{{URL: "https://contest.example.org", Title: "使用AI生成的短片", Content: "https://www.douyin.com/video/7123456789012345678 https://www.douyin.com/video/7234567890123456789"}}
	if len(a.videoPages(hits, "抖音")) != 0 {
		t.Error("ambiguous video links")
	}
	const source = "Orbit AI creates vector illustrations from words for designers"
	item := hit{URL: "https://orbit.ai", Title: "Orbit AI", Content: source}
	calls := 0
	a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.deepseek.com" || r.Header.Get("Authorization") != "Bearer fake" || r.Method != "POST" {
			t.Fatal("unexpected provider")
		}
		var body any
		switch r.URL.Path {
		case "/v1/tools/search":
			body = map[string]any{"results": []hit{item}}
		case "/v1/tools/fetch":
			body = item
			calls++
		case "/chat/completions":
			good := discoveryResult{Index: 1, Title: "Orbit AI", Detail: "输入一段文字，自动生成可编辑的矢量图形。", Tags: []string{"绘图", "矢量"}, Category: "图像设计", Quote: source}
			bad := good
			bad.Quote = "Orbit AI is the best editor"
			raw, _ := json.Marshal(map[string]any{"items": []discoveryResult{bad, good}})
			body = map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(raw)}}}}
		default:
			t.Fatal("unexpected endpoint")
		}
		data, _ := json.Marshal(body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	for i := 0; i < 2; i++ {
		if _, e := a.findApps(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	rows, e := resources(a.db, "local")
	if e != nil || calls != 1 || rows[0].Title != "Orbit AI" || rows[0].Mine {
		t.Fatal("quote, ownership or deduplication", calls, e)
	}
}

func TestIndexedIcon(t *testing.T) {
	a := fixture(t)
	entry, added, err := storeResource(a.db, Resource{Title: "Novelapp", URL: "https://www.novelapp.dev/path?item=22", Description: "根据描述生成文字草稿", Kind: "app", Category: "写作办公", Confirmed: true}, "手动收录", "local")
	if err != nil || !added {
		t.Fatal(err)
	}
	a.secret = "test-private"
	calls := 0
	a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("private header forwarded")
		}
		var data string
		switch r.URL.String() {
		case "https://cdn.deepseek.com/site-icons/novelapp.dev":
			data = "<html>" + strings.Repeat("x", 150)
		case "https://icons.duckduckgo.com/ip3/novelapp.dev.ico":
			data = "\x00\x00\x01\x00" + strings.Repeat("x", 150)
		default:
			t.Fatal("unexpected domain or query")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	h := a.handler(t.TempDir())
	path := "resources/" + entry.ID + "/icon?host="
	call(t, h, "GET", path+"another.dev", nil, 204)
	for i := 0; i < 2; i++ {
		got := call(t, h, "GET", path+"novelapp.dev", nil, 200)
		if !bytes.HasPrefix(got, []byte{0, 0, 1, 0}) {
			t.Fatal("unexpected icon")
		}
	}
	if calls != 2 {
		t.Fatal("uncached requests", calls)
	}
}
