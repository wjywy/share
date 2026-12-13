package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type app struct {
	db                       *sql.DB
	host, secret, cookiePath string
	allowance                int
	client                   *http.Client
	ollama, text, vision     string
	slots, icons             chan struct{}
	feeds                    feeds
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
func local(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
func newApp(db *sql.DB) *app {
	a := &app{
		db:     db,
		ollama: strings.TrimRight(env("OLLAMA_URL", "http://127.0.0.1:11434"), "/"),
		text:   env("TEXT_MODEL", "qwen3:4b"),
		vision: env("VISION_MODEL", "qwen3-vl:4b-instruct"),
		slots:  make(chan struct{}, 1),
		icons:  make(chan struct{}, 4),
		client: &http.Client{Timeout: 115 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}}
	a.host = strings.ToLower(strings.TrimSpace(os.Getenv("PUBLIC_HOST")))
	a.cookiePath = env("COOKIE_PATH", "/")
	a.secret = strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	if a.secret != "" {
		a.text = env("DEEPSEEK_MODEL", "deepseek-flash")
	}
	a.allowance, _ = strconv.Atoi(env("AI_DAILY_LIMIT", "300"))
	a.initSources()
	return a
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	respond(w, status, map[string]string{"error": msg})
}
func readJSON(w http.ResponseWriter, r *http.Request, dest any, max int64) bool {
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if typ != "application/json" {
		fail(w, 415, "需要 JSON 格式")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dest) != nil || decoder.Decode(new(any)) != io.EOF {
		fail(w, 400, "数据格式有误或文件过大")
		return false
	}
	return true
}

func (a *app) library(w http.ResponseWriter, r *http.Request) {
	items, e := all(a.db)
	if e != nil {
		fail(w, 500, "暂时无法读取作品库")
		return
	}
	entries, err := resources(a.db, visitor(r))
	if err != nil || personalize(a.db, items, visitor(r)) != nil {
		fail(w, 500, "无法读取内容")
		return
	}
	if !a.autoPosters() {
		for i, c := range items {
			if c.CoverKind == "" {
				items[i].CoverKind = "offline"
			}
		}
	}
	if !a.autoCovers() {
		for i, x := range entries {
			if x.Kind == "app" && x.CoverKind == "" {
				entries[i].CoverKind = "offline"
			}
		}
	}
	respond(w, 200, map[string]any{"clips": items, "categories": categories, "resources": entries, "appCategories": appCats, "contentCategories": contentCats, "remote": a.host != "", "cloud": a.secret != "", "autoCovers": a.autoCovers(), "videoCovers": a.autoPosters()})
}
func (a *app) create(w http.ResponseWriter, r *http.Request) {
	var items []Clip
	if !readJSON(w, r, &items, 2<<20) {
		return
	}
	if len(items) < 1 || len(items) > 500 {
		fail(w, 400, "每次可收录 1 到 500 条作品")
		return
	}
	if a.host != "" && (len(items) > 20 || !a.spend("video submissions", 200, len(items))) {
		fail(w, 429, "公开站点每批最多 20 条，每日最多 200 条")
		return
	}
	result, err := importOwned(a.db, items, "手动收录", visitor(r))
	count := result.active
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	_, _, id, _ := identify(items[0].URL)
	respond(w, 200, map[string]any{"count": count, "id": id})
}
func (a *app) save(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Saved *bool `json:"saved"`
	}
	if !readJSON(w, r, &in, 2048) {
		return
	}
	if in.Saved == nil {
		fail(w, 400, "缺少收藏状态")
		return
	}
	var stamp int64
	if *in.Saved {
		stamp = time.Now().UnixMilli()
	}
	resource := strings.HasPrefix(r.URL.Path, "/api/resources/")
	if resource || a.host != "" {
		a.bookmark(w, r, resource, stamp)
		return
	}
	result, e := a.db.Exec("UPDATE clips SET saved=? WHERE id=?", stamp, r.PathValue("id"))
	if e != nil {
		fail(w, 500, "收藏更新失败")
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		fail(w, 404, "找不到作品")
		return
	}
	respond(w, 200, map[string]int64{"saved": stamp})
}
func (a *app) remove(w http.ResponseWriter, r *http.Request) {
	res, e := a.db.Exec("DELETE FROM clips WHERE id=? AND source='手动收录' AND (?='local' OR EXISTS(SELECT 1 FROM owners WHERE item=clips.id AND visitor=?))", r.PathValue("id"), visitor(r), visitor(r))
	if e != nil {
		fail(w, 500, "删除失败")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(w, 404, "仅可删除手动收录的作品")
		return
	}
	respond(w, 200, map[string]bool{"removed": true})
}
func (a *app) update(w http.ResponseWriter, r *http.Request) {
	var in Clip
	if !readJSON(w, r, &in, 32000) {
		return
	}
	old, e := byID(a.db, r.PathValue("id"))
	if e != nil || old.Source != "手动收录" || !a.owns(r, old.ID) {
		fail(w, 404, "仅可编辑手动收录的作品")
		return
	}
	in.URL = old.URL
	c, e := prepare(in, old.Source)
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	c.Added = old.Added
	data, _ := json.Marshal(c)
	res, e := a.db.Exec("UPDATE clips SET data=? WHERE id=? AND (?='local' OR EXISTS(SELECT 1 FROM owners WHERE item=clips.id AND visitor=?))", data, old.ID, visitor(r), visitor(r))
	if e == nil {
		if n, _ := res.RowsAffected(); n != 1 {
			fail(w, 404, "作品已移除")
			return
		}
	}
	if e != nil {
		fail(w, 500, "更新失败")
		return
	}
	respond(w, 200, map[string]bool{"updated": true})
}

var htmlTag = regexp.MustCompile(`(?s)<[^>]*>`)
var xText = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)

func (a *app) preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL string `json:"url"`
	}
	if !readJSON(w, r, &in, 8192) {
		return
	}
	platform, link, id, err := identify(in.URL)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	out := map[string]string{"platform": platform, "url": link, "id": id}
	if c, e := byID(a.db, id); e == nil {
		out["existing"] = c.Title
		respond(w, 200, out)
		return
	}
	if platform == "X" || platform == "TikTok" {
		base := "https://www.tiktok.com/oembed?url="
		if platform == "X" {
			base = "https://publish.x.com/oembed?omit_script=true&url="
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		var meta struct{ Title, HTML string }
		if a.fetch(ctx, "GET", base+url.QueryEscape(link), "", "", "", &meta) == nil {
			if m := xText.FindStringSubmatch(meta.HTML); platform == "X" && len(m) > 1 {
				meta.Title = html.UnescapeString(htmlTag.ReplaceAllString(strings.Split(m[1], "<br")[0], " "))
			}
			out["title"] = shorten(links.ReplaceAllString(meta.Title, ""), 100)
		}
	}
	respond(w, 200, out)
}
func (a *app) status(w http.ResponseWriter, r *http.Request) {
	state := a.feeds.state()
	state["cloud"] = a.secret != ""
	state["remote"] = a.host != ""
	state["textReady"] = a.secret != ""
	state["visionReady"] = false
	var pending int
	if a.db.QueryRowContext(r.Context(), "SELECT count(*) FROM candidates WHERE dismissed=0").Scan(&pending) == nil {
		if a.host == "" {
			state["pending"] = pending
		}
	}
	state["textModel"] = a.text
	state["visionModel"] = a.vision
	timed, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if a.host != "" {
		respond(w, 200, state)
		return
	}
	var models struct{ Models []struct{ Name string } }
	if a.fetch(timed, "GET", a.ollama+"/api/tags", "", "", "", &models) == nil {
		for _, m := range models.Models {
			if m.Name == a.text {
				state["textReady"] = true
			}
			if m.Name == a.vision {
				state["visionReady"] = true
			}
		}
	}
	respond(w, 200, state)
}

func (a *app) handler(static string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/library", a.library)
	mux.HandleFunc("GET /api/status", a.status)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if a.db.PingContext(r.Context()) != nil {
			fail(w, 503, "不可用")
			return
		}
		respond(w, 200, map[string]string{"service": "framepick", "status": "ok"})
	})
	mux.HandleFunc("GET /api/resources/{id}/icon", a.icon)
	mux.HandleFunc("GET /api/resources/{id}/cover/{version}", a.cover)
	mux.HandleFunc("POST /api/resources", a.resourceWrite)
	mux.HandleFunc("PUT /api/resources/{id}", a.resourceWrite)
	mux.HandleFunc("DELETE /api/resources/{id}", a.resourceWrite)
	mux.HandleFunc("PUT /api/resources/{id}/saved", a.save)
	mux.HandleFunc("GET /api/candidates", a.candidates)
	mux.HandleFunc("DELETE /api/candidates/{id}", a.dismiss)
	mux.HandleFunc("POST /api/preview", a.preview)
	mux.HandleFunc("GET /api/clips/{id}/cover/{version}", a.poster)
	mux.HandleFunc("POST /api/clips", a.create)
	mux.HandleFunc("PUT /api/clips/{id}", a.update)
	mux.HandleFunc("PUT /api/clips/{id}/saved", a.save)
	mux.HandleFunc("DELETE /api/clips/{id}", a.remove)
	mux.HandleFunc("POST /api/clips/{id}/analyze", a.analyze)
	mux.HandleFunc("POST /api/clips/{id}/storyboard", a.storyboard)
	mux.HandleFunc("DELETE /api/clips/{id}/visual", func(w http.ResponseWriter, r *http.Request) {
		if _, err := a.db.Exec("DELETE FROM visual_analysis WHERE id=?", r.PathValue("id")); err != nil {
			fail(w, 500, "清除拆解失败")
			return
		}
		respond(w, 200, map[string]bool{"removed": true})
	})
	mux.HandleFunc("POST /api/sync", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if !readJSON(w, r, &in, 512) {
			return
		}
		if a.secret != "" {
			if !a.feeds.claim() {
				fail(w, 409, "正在更新，请稍后再试")
				return
			}
			go a.runClaimed(context.Background(), "")
			respond(w, 202, a.feeds.state())
			return
		}
		if !a.syncNow(r.Context()) {
			fail(w, 409, "正在更新，请稍后再试")
			return
		}
		respond(w, 200, a.feeds.state())
	})
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "接口不存在") })
	files := http.FileServer(http.Dir(static))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !local(host) && (a.host == "" || !strings.EqualFold(host, a.host) && !strings.EqualFold(host, "www."+a.host)) {
			fail(w, 403, "仅允许本机访问")
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if a.host != "" {
			a.public(w, r, protected)
			return
		}
		protected.ServeHTTP(w, r)
	})
}
func main() {
	name := env("DB_FILE", "../.data/framepick.db")
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		log.Fatal(err)
	}
	db, err := database(name)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	secret, err := deepSeekKey()
	if err != nil {
		log.Fatal(err)
	}
	if secret != "" {
		if err = os.Setenv("DEEPSEEK_API_KEY", secret); err != nil {
			log.Fatal(err)
		}
	}
	a := newApp(db)
	os.Unsetenv("DEEPSEEK_API_KEY")
	if a.host != "" && (a.secret == "" || !hostName.MatchString(a.host)) {
		log.Fatal("请检查 PUBLIC_HOST 与 DeepSeek 服务端密钥")
	}
	if a.feeds.at != "off" {
		if _, err = time.Parse("15:04", a.feeds.at); err != nil || len(a.feeds.at) != 5 {
			log.Fatal("DAILY_AT 需为 08:00 或 off")
		}
	}
	u, e := url.Parse(a.ollama)
	if e != nil || !local(u.Hostname()) || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		log.Fatal("OLLAMA_URL 仅接受本机地址")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Addr: "127.0.0.1:" + env("PORT", "8787"), Handler: a.handler(env("STATIC_DIR", "../web/dist")), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 125 * time.Second, IdleTimeout: 60 * time.Second}
	if len(os.Args) > 1 && os.Args[1] == "sync" {
		a.syncNow(ctx)
		out, _ := json.Marshal(a.feeds.state())
		fmt.Println(string(out))
		return
	}
	go a.schedule(ctx)
	go a.runCovers(ctx)
	go a.runPosters(ctx)
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		srv.Shutdown(end)
	}()
	log.Print("Framepick  http://" + srv.Addr)
	if err = srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
