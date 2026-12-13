package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func posterReply(b []byte) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
}
func artistReply(v any) (*http.Response, error) {
	raw, _ := json.Marshal(v)
	body, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(raw)}}}})
	return posterReply(body)
}
func mockDrawing(anchor string, offset int) any {
	var parts []map[string]string
	for i := 0; i < 14; i++ {
		parts = append(parts, map[string]string{"d": fmt.Sprintf("M%d 150 l10 40 h-25 Z", offset+i*30), "fill": "#123456"})
	}
	return map[string]any{"anchor": anchor, "background": []string{"#ccffff", "#eeabab"}, "layers": parts}
}
func TestReviewedPosters(t *testing.T) {
	files, e := posters.ReadDir("posters")
	if e != nil || len(files) < 38 {
		t.Fatal("missing approved posters", e)
	}
	seen := map[string]bool{}
	for _, f := range files {
		img, err := posters.ReadFile("posters/" + f.Name())
		if err != nil || seen[coverHash(img)] {
			t.Fatal("duplicate poster", f.Name())
		}
		seen[coverHash(img)] = true
		cfg, kind, e := image.DecodeConfig(bytes.NewReader(img))
		if e != nil || kind != "jpeg" || cfg.Width < 440 || cfg.Height < 300 {
			t.Fatal("invalid poster", f.Name())
		}
	}
}
func TestPosterIdentityAndPrivacy(t *testing.T) {
	for _, s := range []string{"http://pbs.twimg.com/amplify_video_thumb/x", "https://pbs.twimg.com.evil.org/amplify_video_thumb/x", "https://user@pbs.twimg.com/amplify_video_thumb/x", "https://pbs.twimg.com/profile_images/abc", "https://pbs.twimg.com:8443/amplify_video_thumb/x", "https://127.0.0.1/"} {
		if posterHost("X", s) {
			t.Fatal(s)
		}
	}
	if pagePoster([]byte(`<meta property="og:url" content="https://x.com/test/status/1234567"><meta property="og:type" content="video.other"><meta property="og:image" content="https://pbs.twimg.com/amplify_video_thumb/sample.jpg">`), "X", "wrong-id", "") != "" {
		t.Fatal("unrelated post")
	}
	meta := []byte(`<script id="__UNIVERSAL_DATA_FOR_REHYDRATION__">{"__DEFAULT_SCOPE__":{"webapp.video-detail":{"itemInfo":{"itemStruct":{"id":"987654321","video":{"cover":"https://a.tiktokcdn.com/one.jpg"}}}}}}</script>`)
	if pagePoster(meta, "TikTok", "", "987654321") != "https://a.tiktokcdn.com/one.jpg" || pagePoster(meta, "TikTok", "", "987654322") != "" {
		t.Fatal("TikTok ID mismatch")
	}
	if posterJPEG([]byte("not an image")) != nil {
		t.Fatal("invalid image")
	}
	a := fixture(t)
	c := Clip{Title: "雪地里的白鹿", URL: "https://www.xiaohongshu.com/explore/1234567890abcdef12345678?xsec_token=PRIVATE", AI: proof(), Notes: "PRIVATE", CoverVersion: "fake", CoverKind: "original"}
	if _, e := insertMany(a.db, []Clip{c}, "手动收录"); e != nil {
		t.Fatal(e)
	}
	_, _, id, _ := identify(c.URL)
	if got, _ := byID(a.db, id); got.CoverVersion != "" || got.CoverKind != "" {
		t.Fatal("user supplied cover")
	}
	// Stand in for the image CDN using a known good JPEG.
	files, _ := posters.ReadDir("posters")
	jpg, _ := posters.ReadFile("posters/" + files[0].Name())
	if len(posterJPEG(jpg)) == 0 {
		t.Fatal("expected full-color image")
	}
	a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), "PRIVATE") {
			t.Fatal("private data")
		}
		switch r.URL.Host {
		case "www.xiaohongshu.com":
			return posterReply([]byte(`<meta property="og:type" content="video.other"><meta property="og:url" content="https://www.xiaohongshu.com/explore/1234567890abcdef12345678"><meta property="og:image" content="https://img.xhscdn.com/one.jpg">`))
		case "img.xhscdn.com":
			return posterReply(jpg)
		default:
			t.Fatal("unexpected request", r.URL.Host)
		}
		return nil, nil
	})
	if ok, e := a.processPoster(context.Background(), time.Now()); e != nil || !ok {
		t.Fatal(e)
	}
	got, _ := byID(a.db, id)
	if got.CoverKind != "original" || got.CoverVersion == "" {
		t.Fatal("no original")
	}
	h := a.handler(t.TempDir())
	path := "clips/" + id + "/cover/" + got.CoverVersion
	if img := call(t, h, "GET", path, nil, 200); coverHash(img) != got.CoverVersion {
		t.Fatal("wrong response")
	}
	call(t, h, "DELETE", "clips/"+id, nil, 200)
	call(t, h, "GET", path, nil, 404)
}

func TestGeneratedPosters(t *testing.T) {
	a := fixture(t)
	a.secret = "test"
	now := time.Now()
	ctx := context.Background()
	h := a.handler(t.TempDir())
	if more, err := a.processPoster(ctx, now); more || err != nil {
		t.Fatal("seed reprocessed", err)
	}
	var requests int
	for i, subject := range []string{"黄昏里的黑猫", "雪山上的白鹿"} {
		c := Clip{URL: fmt.Sprintf("https://www.douyin.com/video/712345678901234566%d", i), Title: "动物小剧场", Subject: subject, Tags: []string{"动物"}, AI: proof(), Notes: "PRIVATE"}
		source := []string{"DeepSeek 检索", "手动收录"}[i]
		if _, e := insertMany(a.db, []Clip{c}, source); e != nil {
			t.Fatal(e)
		}
		a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Host {
			case "www.douyin.com":
				return posterReply([]byte("<title>登录</title>"))
			case "api.deepseek.com":
				b, _ := io.ReadAll(r.Body)
				text := string(b)
				if !strings.Contains(text, subject) || !strings.Contains(text, c.AI.Detail) || strings.Contains(text, "PRIVATE") || strings.Contains(text, c.URL) {
					t.Fatal("wrong model input")
				}
				requests++
				return artistReply(mockDrawing(subject, 10*i))
			default:
				t.Fatal(r.URL.Host)
			}
			return nil, nil
		})
		if ok, err := a.processPoster(ctx, now); !ok || err != nil {
			t.Fatal(err)
		}
		_, _, id, _ := identify(c.URL)
		got, _ := byID(a.db, id)
		if got.CoverKind != illustration || got.CoverVersion == "" {
			t.Fatal("no art", got.CoverKind)
		}
		path := "clips/" + id + "/cover/" + got.CoverVersion
		if !bytes.HasPrefix(call(t, h, "GET", path, nil, 200), []byte("<svg")) {
			t.Fatal("invalid illustration")
		}
		if i == 1 {
			c.Notes = "another note"
			call(t, h, "PUT", "clips/"+id, c, 200)
			call(t, h, "GET", path, nil, 200)
			c.Subject = "新的场景"
			call(t, h, "PUT", "clips/"+id, c, 200)
			call(t, h, "GET", path, nil, 404)
			a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host == "api.deepseek.com" {
					return artistReply(mockDrawing(c.Subject, 0))
				}
				return posterReply(nil)
			})
			if ok, e := a.processPoster(ctx, now); e != nil || !ok {
				t.Fatal(e)
			}
			updated, _ := byID(a.db, id)
			if updated.CoverVersion != "" || updated.CoverKind != "pending" {
				t.Fatal("reused same art")
			}
			if more, _ := a.processPoster(ctx, now.Add(time.Hour)); more {
				t.Fatal("retried too soon")
			}
			a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host == "api.deepseek.com" {
					return artistReply(map[string]bool{"insufficient": true})
				}
				return posterReply(nil)
			})
			if ok, e := a.processPoster(ctx, now.Add(7*time.Hour)); !ok || e != nil {
				t.Fatal(e)
			}
			updated, _ = byID(a.db, id)
			if updated.CoverKind != "insufficient" || updated.CoverVersion != "" {
				t.Fatal("fabricated unsupported preview")
			}
		}
	}
	if requests != 2 {
		t.Fatal("did not generate per clip")
	}
}

func TestDiscoveryPosterEvidence(t *testing.T) {
	a := fixture(t)
	a.secret = "test"
	record := "作者用可灵生成白鹤飞过湖面的短片"
	clip := hit{URL: "https://www.douyin.com/video/7723456789012345667", Content: record}
	other := hit{URL: "https://www.douyin.com/video/7723456789012345668", Content: "作者用可灵生成了这部动画短片"}
	a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/tools/search" {
			b, _ := json.Marshal(map[string]any{"results": []hit{clip, other}})
			return posterReply(b)
		}
		d := discoveryResult{Index: 1, Title: "白鹤", Quote: record, Subject: "白鹤飞过湖面", SubjectQuote: "白鹤飞过湖面", Category: "剧情短片", Tags: []string{"动画"}, Method: "视频生成", Basis: "作者声明", Detail: record}
		bad := d
		bad.Index = 2
		bad.Title = "动画短片"
		bad.Quote = other.Content
		bad.Detail = other.Content
		return artistReply(map[string]any{"items": []discoveryResult{d, bad}})
	})
	if _, e := a.findVideos(context.Background(), "抖音"); e != nil {
		t.Fatal(e)
	}
	for i, h := range []hit{clip, other} {
		_, _, id, _ := identify(h.URL)
		got, e := byID(a.db, id)
		if e != nil || got.Subject != []string{"白鹤飞过湖面", ""}[i] {
			t.Fatal("cross-item evidence", i, got.Subject, e)
		}
	}
}
