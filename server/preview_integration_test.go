package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveCover(t *testing.T) {
	if os.Getenv("VERIFY_COVER") != "yes" {
		t.Skip()
	}
	if err := os.MkdirAll("../.checks/cover-live", 0700); err != nil {
		t.Fatal(err)
	}
	key, err := deepSeekKey()
	if err != nil || key == "" {
		t.Fatal("missing key")
	}
	a := fixture(t)
	a.secret = key
	a.text = "deepseek-flash"
	var apps []Resource
	if err = json.Unmarshal(builtins, &apps); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range apps {
		if item.Title != "Napkin AI" {
			continue
		}
		_, identity, _ := resourceData(item, "精选")
		found = true
		if _, err = a.db.Exec("DELETE FROM covers WHERE item=?", identity); err != nil {
			t.Fatal(err)
		}
		if ok, err := a.processCover(context.Background(), time.Now()); !ok || err != nil {
			t.Fatal(ok, err)
		}
		var data []byte
		var kind string
		if err := a.db.QueryRow("SELECT kind,image FROM covers WHERE item=?", identity).Scan(&kind, &data); err != nil {
			t.Fatal(err)
		}
		if kind != screenshot {
			t.Fatal("expected homepage, got", kind)
		}
		if err := os.WriteFile("../.checks/cover-live/napkin.jpg", data, 0644); err != nil {
			t.Fatal(err)
		}
		t.Log(kind, len(data))
	}
	if !found {
		t.Fatal("missing reviewed sample")
	}
	entry, _, err := storeResource(a.db, Resource{Title: "清泉听记", Description: "上传访谈录音，将对话按说话人分段，并自动整理带时间戳的采访摘要。", Tags: []string{"采访", "转写"}, Category: "写作办公", Kind: "app", URL: "https://note.example.org"}, "DeepSeek 检索", "")
	if err != nil {
		t.Fatal(err)
	}
	a.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "image.thum.io" {
			return &http.Response{StatusCode: 503, Body: io.NopCloser(bytes.NewBufferString("test"))}, nil
		}
		if req.URL.Host != "api.deepseek.com" {
			t.Fatal("unexpected host")
		}
		return http.DefaultTransport.RoundTrip(req)
	})
	if ok, err := a.processCover(context.Background(), time.Now()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	var data []byte
	if err = a.db.QueryRow("SELECT image FROM covers WHERE item=?", entry.ID).Scan(&data); err != nil || !strings.HasPrefix(string(data), "<svg") {
		t.Fatal(err, "no illustration")
	}
	if err = os.WriteFile("../.checks/cover-live/note.svg", data, 0644); err != nil {
		t.Fatal(err)
	}
	t.Log("drawing", len(data))
}
