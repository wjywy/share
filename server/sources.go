package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Source struct {
	Name     string `json:"name"`
	Ready    bool   `json:"ready"`
	Last     string `json:"last,omitempty"`
	Result   string `json:"result,omitempty"`
	load     func(context.Context) ([]Clip, error)
	discover func(context.Context) (string, error)
}
type feeds struct {
	mu      sync.Mutex
	running bool
	list    []Source
	at      string
}

func (f *feeds) state() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return map[string]any{"sources": append([]Source{}, f.list...), "syncing": f.running, "dailyAt": f.at, "minutes": 0}
}

func (a *app) fetch(ctx context.Context, method, endpoint, header, token, body string, dest any) error {
	req, e := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(body))
	if e != nil {
		return errors.New("数据源地址无效")
	}
	if header != "" && token != "" {
		req.Header.Set(header, token)
	}
	req.Header.Set("Accept", "application/json")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := a.client.Do(req)
	if e != nil {
		return errors.New("无法连接数据源")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("来源返回 HTTP %d", resp.StatusCode)
	}
	if e = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(dest); e != nil {
		return errors.New("数据源响应格式不正确")
	}
	return nil
}
func date(sec int64) string {
	if sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).UTC().Format("2006-01-02")
}

var links = regexp.MustCompile(`(?:https?://|pic\.twitter\.com/)\S+`)

func label(text string) string { return shorten(links.ReplaceAllString(text, ""), 48) }

func (a *app) xPosts(ctx context.Context) ([]Clip, error) {
	var resp struct {
		Data []struct {
			ID, Text string
			Created  time.Time `json:"created_at"`
			Metrics  struct {
				Likes *int64 `json:"like_count"`
				Views *int64 `json:"impression_count"`
			} `json:"public_metrics"`
		}
		Meta struct {
			Count *int `json:"result_count"`
		}
	}
	query := "(" + os.Getenv("X_QUERY") + ") has:video_link -is:retweet"
	params := url.Values{"query": {query}, "max_results": {"30"}, "tweet.fields": {"created_at,public_metrics"}}
	if err := a.fetch(ctx, "GET", "https://api.x.com/2/tweets/search/recent?"+params.Encode(), "Authorization", "Bearer "+os.Getenv("X_BEARER_TOKEN"), "", &resp); err != nil {
		return nil, err
	}
	if resp.Data == nil && resp.Meta.Count == nil {
		return nil, errors.New("请检查 X 查询条件与授权")
	}
	var out []Clip
	for _, p := range resp.Data {
		title := label(p.Text)
		if title == "" {
			continue
		}
		// Post impressions are not video views.
		out = append(out, Clip{URL: "https://x.com/i/status/" + p.ID, Title: title, Published: date(p.Created.Unix()), Likes: p.Metrics.Likes})
	}
	return out, nil
}
func (a *app) tiktok(ctx context.Context) ([]Clip, error) {
	var resp struct {
		Data struct {
			Videos []struct {
				Title       string
				URL         string `json:"share_url"`
				Description string `json:"video_description"`
				Created     int64  `json:"create_time"`
				Likes       *int64 `json:"like_count"`
				Views       *int64 `json:"view_count"`
			}
		}
		Error struct{ Code string }
	}
	endpoint := "https://open.tiktokapis.com/v2/video/list/?fields=id,title,share_url,video_description,create_time,like_count,view_count"
	if err := a.fetch(ctx, "POST", endpoint, "Authorization", "Bearer "+os.Getenv("TIKTOK_ACCESS_TOKEN"), `{"max_count":20}`, &resp); err != nil {
		return nil, err
	}
	if resp.Error.Code != "ok" {
		return nil, errors.New("请检查 TikTok 的 video.list 权限与令牌")
	}
	var out []Clip
	for _, v := range resp.Data.Videos {
		title := label(v.Title)
		if title == "" {
			title = label(v.Description)
		}
		if title == "" {
			continue
		}
		out = append(out, Clip{Title: title, URL: v.URL, Published: date(v.Created), Likes: v.Likes, Views: v.Views})
	}
	return out, nil
}

func (a *app) douyin(ctx context.Context) ([]Clip, error) {
	var out []Clip
	for i, word := range strings.Split(os.Getenv("DOUYIN_HOT_WORDS"), ",") {
		word = strings.TrimSpace(word)
		if i >= 5 || word == "" {
			continue
		}
		var resp struct {
			Data struct {
				Error *int `json:"error_code"`
				List  []struct {
					Title      string
					Type       int    `json:"media_type"`
					URL        string `json:"share_url"`
					Created    int64  `json:"create_time"`
					Statistics struct {
						Likes *int64 `json:"digg_count"`
						Views *int64 `json:"play_count"`
					}
				}
			}
		}
		endpoint := "https://open.douyin.com/hotsearch/videos/?hot_sentence=" + url.QueryEscape(word)
		if err := a.fetch(ctx, "GET", endpoint, "access-token", os.Getenv("DOUYIN_CLIENT_TOKEN"), "", &resp); err != nil {
			return nil, err
		}
		if resp.Data.Error == nil || *resp.Data.Error != 0 {
			return nil, errors.New("请检查抖音热点词、令牌与 hotsearch 权限")
		}
		for _, v := range resp.Data.List {
			if v.Type == 4 || label(v.Title) == "" {
				continue
			}
			out = append(out, Clip{Title: label(v.Title), Tags: []string{word}, URL: v.URL, Published: date(v.Created), Likes: v.Statistics.Likes, Views: v.Statistics.Views})
		}
	}
	return out, nil
}

// The endpoint is an operator-controlled, licensed metadata feed. Never supplied by a browser query.
func (a *app) licensed(ctx context.Context) ([]Clip, error) {
	var out []Clip
	endpoint := os.Getenv("FEED_URL")
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && local(u.Hostname()))) {
		return nil, errors.New("请使用 HTTPS 或本机数据源")
	}
	token := os.Getenv("FEED_TOKEN")
	if token != "" {
		token = "Bearer " + token
	}
	if err = a.fetch(ctx, "GET", endpoint, "Authorization", token, "", &out); err != nil {
		return nil, err
	}
	if len(out) > 500 {
		return nil, errors.New("每次同步上限为 500 条")
	}
	return out, nil
}

func (a *app) initSources() {
	has := func(name string) bool { return strings.TrimSpace(os.Getenv(name)) != "" }
	a.feeds.list = []Source{
		{Name: "抖音热点", Ready: has("DOUYIN_CLIENT_TOKEN") && has("DOUYIN_HOT_WORDS"), load: a.douyin},
		{Name: "TikTok 授权账号", Ready: has("TIKTOK_ACCESS_TOKEN"), load: a.tiktok},
		{Name: "X 关键词搜索", Ready: has("X_BEARER_TOKEN") && has("X_QUERY"), load: a.xPosts},
		{Name: "跨平台授权源", Ready: has("FEED_URL"), load: a.licensed},
	}
	a.feeds.at = env("DAILY_AT", "08:00")
	if a.secret != "" {
		for _, platform := range []string{"抖音", "小红书", "TikTok", "X"} {
			a.feeds.list = append(a.feeds.list, Source{Name: "DeepSeek · " + platform, Ready: true, discover: func(ctx context.Context) (string, error) { return a.findVideos(ctx, platform) }})
		}
		a.feeds.list = append(a.feeds.list, Source{Name: "DeepSeek · AI 独立应用", Ready: true, discover: a.findApps})
	}
	var b []byte
	if a.db.QueryRow("SELECT report FROM runs WHERE report IS NOT NULL ORDER BY day DESC LIMIT 1").Scan(&b) == nil {
		var prev []Source
		if json.Unmarshal(b, &prev) == nil {
			for i, s := range a.feeds.list {
				for _, p := range prev {
					if p.Name == s.Name {
						a.feeds.list[i].Last = p.Last
						a.feeds.list[i].Result = p.Result
					}
				}
			}
		}
	}
}
func (a *app) syncNow(ctx context.Context) bool { return a.syncRun(ctx, "") }
func (a *app) syncRun(ctx context.Context, day string) bool {
	if !a.feeds.claim() {
		return false
	}
	return a.runClaimed(ctx, day)
}
func (f *feeds) claim() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running {
		return false
	}
	f.running = true
	return true
}
func (a *app) runClaimed(ctx context.Context, day string) bool {
	f := &a.feeds
	defer func() { f.mu.Lock(); f.running = false; f.mu.Unlock() }()
	if day != "" {
		a.db.Exec("DELETE FROM quotas WHERE day<?", day)
		a.db.Exec("DELETE FROM icons WHERE expires<?", time.Now().Unix())
		// A unique Shanghai calendar date also prevents duplicate charges across process restarts.
		res, err := a.db.Exec("INSERT OR IGNORE INTO runs(day,started) VALUES(?,?)", day, time.Now().Format(time.RFC3339))
		if err != nil {
			log.Print("无法登记任务")
			return false
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return false
		}
	}
	for i, s := range f.list {
		if !s.Ready || ctx.Err() != nil {
			continue
		}
		var message string
		var err error
		if s.discover != nil {
			timed, cancel := context.WithTimeout(ctx, 6*time.Minute)
			message, err = s.discover(timed)
			cancel()
		} else {
			timed, cancel := context.WithTimeout(ctx, 18*time.Second)
			var clips []Clip
			clips, err = s.load(timed)
			cancel()
			if err == nil {
				var count changes
				count, err = importBatch(a.db, clips, s.Name)
				message = fmt.Sprintf("已更新 %d 条", count.active)
				if count.pending > 0 {
					message += fmt.Sprintf("，新增 %d 条待核验", count.pending)
				}
			}
		}
		if err != nil {
			message = strings.TrimSpace(message + " " + err.Error())
		}
		f.mu.Lock()
		f.list[i].Last = time.Now().Format(time.RFC3339)
		f.list[i].Result = message
		b, _ := json.Marshal(f.list)
		f.mu.Unlock()
		if day != "" {
			a.db.Exec("UPDATE runs SET report=? WHERE day=?", b, day)
		}
		log.Printf("%s %s", s.Name, message)
	}
	if day != "" {
		a.db.Exec("UPDATE runs SET finished=? WHERE day=?", time.Now().Format(time.RFC3339), day)
	}
	return true
}

var china = time.FixedZone("Asia/Shanghai", 8*60*60)

func (a *app) due(ctx context.Context, now time.Time) bool {
	at := a.feeds.at
	if at == "off" || now.In(china).Format("15:04") < at {
		return false
	}
	day := now.In(china).Format(time.DateOnly)
	var n int
	if err := a.db.QueryRow("SELECT 1 FROM runs WHERE day=?", day).Scan(&n); err != sql.ErrNoRows {
		return false
	}
	return a.syncRun(ctx, day)
}
func (a *app) schedule(ctx context.Context) {
	if a.feeds.at == "off" {
		return
	}
	ready := false
	for _, s := range a.feeds.list {
		ready = ready || s.Ready
	}
	if !ready {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		a.due(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
