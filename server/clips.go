package main

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed catalog.json
var catalog []byte

type Clip struct {
	Mine         bool     `json:"mine,omitempty"`
	AI           AIProof  `json:"ai"`
	EvidenceURL  string   `json:"evidenceUrl,omitempty"`
	ID           string   `json:"id"`
	Rank         int      `json:"rank,omitempty"`
	URL          string   `json:"url"`
	Title        string   `json:"title"`
	Platform     string   `json:"platform"`
	Category     string   `json:"category"`
	Tags         []string `json:"tags"`
	Published    string   `json:"published,omitempty"`
	Likes        *int64   `json:"likes,omitempty"`
	Views        *int64   `json:"views,omitempty"`
	MetricSource string   `json:"metricSource,omitempty"`
	Art          string   `json:"art"`
	Idea         string   `json:"idea"`
	Method       string   `json:"method"`
	Notes        string   `json:"notes,omitempty"`
	Source       string   `json:"source"`
	Saved        int64    `json:"saved"`
	Added        int64    `json:"added"`
}

var categories = []string{"知识科普", "创意广告", "剧情短片", "设计动效", "旅行风光", "生活美食", "音乐舞蹈", "其他"}
var art = []string{"math", "cookie", "myth", "star", "hill", "breakfast", "dance", "chart"}
var rules = []struct{ word, cat, tag string }{
	{"vibe知识|vibe 知识|科普|算法|知识|硬件|科学|tutorial|how to|学习", "知识科普", "知识讲解"},
	{"product|广告|品牌|发布会|产品|launch|demo|展示|汽车", "创意广告", "产品展示"},
	{"短剧|剧情|故事|电影|奇幻|动画片|短片|film|comedy|反转", "剧情短片", "叙事"},
	{"vibe coding|动效|remotion|motion|设计|动画|3d|ai视频|创意|design", "设计动效", "视觉设计"},
	{"旅行|运镜|风光|摄影|风景|旅游|travel|vlog", "旅行风光", "旅行记录"},
	{"生活|美食|做饭|coffee|食谱|早餐|asmr|food|cooking|日常", "生活美食", "日常记录"},
	{"舞蹈|舞步|街舞|音乐|舞曲|mv|dance|music|节拍", "音乐舞蹈", "节奏卡点"},
}
var techniques = []struct{ word, tag string }{
	{"remotion", "Remotion"}, {"技术|代码|编程|算法|网络|计算机|软件", "IT 知识"}, {"心理|常识|生活技巧", "生活常识"}, {"一镜到底|长镜头", "一镜到底"}, {"转场|transition", "创意转场"}, {"asmr", "ASMR"}, {"卡点", "节奏卡点"}, {"定格", "定格动画"}, {"可视化|图表", "数据可视化"}, {"ai生成|ai 生成|ai短片", "AI 生成"},
}

func containsWord(s, words string) bool {
	for _, w := range strings.Split(words, "|") {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
func shorten(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

type route struct {
	platform, hosts string
	path            *regexp.Regexp
}

var routes = []route{
	{"抖音", "www.iesdouyin.com iesdouyin.com", regexp.MustCompile(`^/share/video/([a-zA-Z0-9_+=-]{25,300})/?$`)},
	{"抖音", "www.douyin.com douyin.com m.douyin.com www.iesdouyin.com iesdouyin.com", regexp.MustCompile(`^/(?:share/)?video/([0-9]{8,23})/?$`)},
	{"抖音", "v.douyin.com", regexp.MustCompile(`^/([a-zA-Z0-9_-]{4,60})/?$`)},
	{"小红书", "www.xiaohongshu.com xiaohongshu.com m.xiaohongshu.com", regexp.MustCompile(`^/(?:explore|discovery/item|search_result)/([0-9a-fA-F]{24})/?$`)},
	{"小红书", "xhslink.com www.xhslink.com", regexp.MustCompile(`^/(?:[a-z]/)?([a-zA-Z0-9_-]{4,64})/?$`)},
	{"TikTok", "www.tiktok.com tiktok.com m.tiktok.com", regexp.MustCompile(`^/@[a-zA-Z0-9_.-]{1,40}/video/([0-9]{8,24})/?$`)},
	{"TikTok", "vm.tiktok.com vt.tiktok.com www.tiktok.com tiktok.com", regexp.MustCompile(`^/(?:t/)?(Z[\w-]{5,40})/?$`)},
	{"X", "x.com www.x.com mobile.x.com twitter.com www.twitter.com mobile.twitter.com", regexp.MustCompile(`^/(?:[a-zA-Z0-9_]{1,20}|i/web)/status/([0-9]{6,24})(?:/video/[0-9]+)?/?$`)},
}
var invalidURL = errors.New("请使用抖音、小红书、TikTok 或 X 的单条作品链接")

func identify(raw string) (platform, clean, id string, err error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || len(raw) > 3072 || u.RawPath != "" {
		return "", "", "", invalidURL
	}
	u.Scheme = "https"
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	u.ForceQuery = false
	for _, r := range routes {
		if !slices.Contains(strings.Fields(r.hosts), u.Host) {
			continue
		}
		p := u.Path
		if r.platform == "抖音" && u.Host != "v.douyin.com" && (p == "/" || p == "" || p == "/jingxuan" || strings.HasPrefix(p, "/user/")) && u.Query().Has("modal_id") {
			p = "/video/" + u.Query().Get("modal_id")
		}
		hit := r.path.FindStringSubmatch(p)
		if hit == nil {
			continue
		}
		key := r.platform + ":" + hit[1]
		switch r.platform {
		case "X":
			u.Host = "x.com"
			p = strings.Split(p, "/video/")[0]
		case "小红书":
			if strings.HasSuffix(u.Host, "xiaohongshu.com") {
				q := url.Values{}
				for _, name := range []string{"xsec_token", "xsec_source", "type"} {
					if v := u.Query().Get(name); v != "" {
						q.Set(name, v)
					}
				}
				u.RawQuery = q.Encode()
			} else {
				u.RawQuery = ""
			}
		}
		if r.platform != "小红书" {
			u.RawQuery = ""
		}
		u.Path = p
		return r.platform, u.String(), fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:20], nil
	}
	return "", "", "", invalidURL
}

func prepare(c Clip, source string) (Clip, error) {
	c, err := normalize(c, source)
	if err != nil {
		return c, err
	}
	return c, c.validateAI()
}

func normalize(c Clip, source string) (Clip, error) {
	c.AI.Detail = strings.Join(strings.Fields(c.AI.Detail), " ")
	var err error
	c.Platform, c.URL, c.ID, err = identify(c.URL)
	if err != nil {
		return c, err
	}
	c.Title = shorten(c.Title, 100)
	if c.Title == "" {
		return c, errors.New("请给这条作品起个名字")
	}
	if c.Published != "" {
		if d, err := time.Parse("2006-01-02", c.Published); err != nil || d.After(time.Now().Add(24*time.Hour)) {
			return c, errors.New("发布日期无效")
		}
	}
	if c.Likes != nil && (*c.Likes < 0 || *c.Likes > 1e13) || c.Views != nil && (*c.Views < 0 || *c.Views > 1e13) {
		return c, errors.New("热度数据超出范围")
	}
	c.Notes = shorten(c.Notes, 1500)
	if source == "精选" && c.EvidenceURL != "" {
		record, err := url.Parse(c.EvidenceURL)
		if err != nil || record.Scheme != "https" || record.Host == "" || record.User != nil {
			return c, errors.New("制作记录链接无效")
		}
	}
	if source != "精选" {
		// External records come from the editorial catalog or discovery pipeline.
		if source != "DeepSeek 检索" {
			c.EvidenceURL = ""
		} else if c.EvidenceURL != "" {
			safe, _, e := resourceLink(c.EvidenceURL)
			if e != nil {
				return c, e
			}
			c.EvidenceURL = safe
		}
		c.MetricSource = source + " · " + time.Now().Format("2006-01-02")
		c.Art = ""
		c.Method = ""
		c.Idea = ""
	}
	description := strings.ToLower(c.Title + " " + strings.Join(c.Tags, " "))
	var tags []string
	add := func(t string) {
		t = shorten(strings.TrimLeft(strings.TrimSpace(t), "#"), 18)
		if t == "" || len(tags) >= 8 || strings.ContainsAny(t, "<>\n") || strings.IndexFunc(t, unicode.IsControl) >= 0 {
			return
		}
		for _, prev := range tags {
			if strings.EqualFold(prev, t) {
				return
			}
		}
		tags = append(tags, t)
	}
	for _, t := range c.Tags {
		add(t)
	}
	if source != "精选" {
		if c.AI.Method == "代码动画" && containsWord(description, "vibe|代码视频|代码生成|写代码做视频") {
			add("Vibe Coding")
		}
		for _, rule := range techniques {
			if containsWord(description, rule.word) {
				add(rule.tag)
			}
		}
	}
	if c.Category == "" {
		c.Category = "其他"
		for _, r := range rules {
			if containsWord(description, r.word) {
				c.Category = r.cat
				add(r.tag)
				break
			}
		}
	}
	i := slices.Index(categories, c.Category)
	if i < 0 {
		return c, errors.New("未知的题材分类")
	}
	if len(tags) == 0 {
		add(c.Category)
	}
	if c.Art == "" {
		c.Art = art[i]
		for _, match := range []struct{ term, image string }{
			{"网络|互联网|通信", "network"}, {"海浪|冲浪|海边", "wave"}, {"汽车|赛车", "car"}, {"统计|数据|图表", "chart"}, {"用户界面|ui |网页|网站", "interface"}, {"电脑|编程|代码", "laptop"}, {"数码|阅读器", "ebook"}, {"市场|商业", "market"}, {"学习|读书", "study"}, {"选择|取舍", "choice"}, {"声音|声效", "sound"}, {"音乐|弦|乐理", "music"}, {"树林|森林", "forest"}, {"足球|球赛", "football"}, {"猫|宠物", "cat"}, {"数学|方程", "math"}, {"跑步|运动", "run"}, {"魔术|悬浮", "float"}, {"光|灵感", "bulb"},
		} {
			if containsWord(description, match.term) {
				c.Art = match.image
				break
			}
		}
	}
	c.Tags = tags
	c.Source = source
	c.Added = time.Now().UnixMilli()
	c.Saved = 0
	c.Mine = false
	c.Rank = 0
	return c, nil
}

func database(name string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", name+"?_busy_timeout=5000&_foreign_keys=on&_journal_mode=WAL")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS clips(id TEXT PRIMARY KEY, data BLOB NOT NULL, source TEXT NOT NULL, saved INTEGER DEFAULT 0);
 CREATE TABLE IF NOT EXISTS candidates(id TEXT PRIMARY KEY,data BLOB NOT NULL,saved INTEGER NOT NULL DEFAULT 0,visual BLOB,dismissed INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS visual_analysis(id TEXT PRIMARY KEY REFERENCES clips(id) ON DELETE CASCADE, data BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS analysis(id TEXT PRIMARY KEY REFERENCES clips(id) ON DELETE CASCADE, fingerprint TEXT, data BLOB NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if err = initCollections(db); err != nil {
		db.Close()
		return nil, err
	}
	var seed []Clip
	if err = json.Unmarshal(catalog, &seed); err == nil {
		_, err = insertMany(db, seed, "精选")
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

type changes struct{ active, pending int }

func insertMany(db *sql.DB, items []Clip, source string) (int, error) {
	result, err := importBatch(db, items, source)
	return result.active, err
}

// All write paths use the same admission rules. A synced URL with no evidence
// can update the metrics of a proven item, but cannot introduce a new work.
func importBatch(db *sql.DB, items []Clip, source string) (changes, error) {
	return importOwned(db, items, source, "")
}
func importOwned(db *sql.DB, items []Clip, source, owner string) (changes, error) {
	var result changes
	seed, manual := source == "精选", source == "手动收录"
	if len(items) == 0 {
		if seed {
			return result, errors.New("精选目录不能为空")
		}
		return result, nil
	}
	tx, err := db.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	ids := map[string]bool{}
	for i, in := range items {
		c, e := normalize(in, source)
		if e != nil {
			return changes{}, fmt.Errorf("第 %d 条，%w", i+1, e)
		}
		if seed {
			if ids[c.ID] {
				return changes{}, fmt.Errorf("精选条目重复 %s", c.ID)
			}
			ids[c.ID] = true
			c.Added = 0
			c.Rank = i + 1
		}
		previous, e := scan(tx.QueryRow("SELECT data,saved FROM clips WHERE id=?", c.ID))
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return changes{}, e
		}
		exists := e == nil
		if proofErr := c.validateAI(); proofErr != nil {
			if seed || manual {
				return changes{}, fmt.Errorf("第 %d 条，%w", i+1, proofErr)
			}
			if !exists {
				n, err := queue(tx, c)
				if err != nil {
					return changes{}, err
				}
				result.pending += n
				continue
			}
			// Unreviewed external titles and notes never replace confirmed ones.
			if c.Likes == nil && c.Views == nil || previous.Source == "手动收录" {
				continue
			}
			previous.Likes, previous.Views, previous.MetricSource = c.Likes, c.Views, "同步 · "+c.MetricSource
			c = previous
		} else if exists {
			c.Added = previous.Added
			switch {
			case manual:
				continue
			case seed && previous.Source != "精选":
				if previous.validateAI() == nil {
					continue
				}
				previous.AI = c.AI
				c = previous
			case seed && strings.HasPrefix(previous.MetricSource, "同步 · "):
				c.Likes, c.Views, c.MetricSource = previous.Likes, previous.Views, previous.MetricSource
			case !seed && previous.Source == "精选":
				if c.Likes == nil && c.Views == nil {
					continue
				}
				previous.Likes, previous.Views, previous.MetricSource = c.Likes, c.Views, "同步 · "+c.MetricSource
				c = previous
			case previous.Source != source:
				continue
			}
		}
		if c.validateAI() != nil {
			return changes{}, errors.New("未核验的作品不能加入灵感库")
		}
		c.Saved = 0
		data, e := json.Marshal(c)
		if e != nil {
			return changes{}, e
		}
		row, e := tx.Exec("INSERT INTO clips(id,data,source) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data WHERE clips.data!=excluded.data", c.ID, data, c.Source)
		if e != nil {
			return changes{}, e
		}
		n, _ := row.RowsAffected()
		result.active += int(n)
		if manual && n > 0 && owner != "" && owner != "local" {
			if _, e = tx.Exec("INSERT INTO owners(item,visitor) VALUES(?,?)", c.ID, owner); e != nil {
				return changes{}, e
			}
		}
		if e = promote(tx, c.ID); e != nil {
			return changes{}, e
		}
	}
	if seed {
		if err = reconcile(tx, ids); err != nil {
			return changes{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return changes{}, err
	}
	return result, nil
}
func scan(row interface{ Scan(...any) error }) (Clip, error) {
	var c Clip
	var data []byte
	var saved int64
	if err := row.Scan(&data, &saved); err != nil {
		return c, err
	}
	err := json.Unmarshal(data, &c)
	c.Saved = saved
	return c, err
}
func byID(db *sql.DB, id string) (Clip, error) {
	c, err := scan(db.QueryRow("SELECT data,saved FROM clips WHERE id=?", id))
	if err == nil && c.validateAI() != nil {
		return Clip{}, sql.ErrNoRows
	}
	return c, err
}
func all(db *sql.DB) ([]Clip, error) {
	rows, err := db.Query("SELECT data,saved FROM clips ORDER BY source='精选', CASE WHEN source='精选' THEN rowid ELSE -rowid END")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Clip{}
	for rows.Next() {
		c, e := scan(rows)
		if e != nil {
			return nil, e
		}
		if c.validateAI() == nil {
			items = append(items, c)
		}
	}
	slices.SortStableFunc(items, func(a, b Clip) int { return a.Rank - b.Rank })
	assignArt(items)
	return items, rows.Err()
}

// Reuse only original illustrations. Prefer the subject, and distribute
// repeated themes across the gallery, including previously imported rows.
func assignArt(items []Clip) {
	groups := map[string][]string{
		"知识科普": {"study", "bias", "scan", "ebook", "chart", "network", "math"},
		"创意广告": {"style", "market", "car", "cookie", "float", "case", "rings"},
		"剧情短片": {"cinema", "cloud", "float", "camp", "clay", "forest", "game"},
		"设计动效": {"scan", "style", "float", "motion", "interface", "laptop", "rings"},
		"旅行风光": {"camp", "cloud", "hill", "river", "village", "wave", "forest"},
		"生活美食": {"croissant", "cookie", "breakfast", "cat", "pup", "kiln", "village"},
		"音乐舞蹈": {"sound", "run", "football", "dance", "skate", "music", "synth"},
	}
	matches := []struct{ key, name string }{
		{"太空|科幻|深空|宇宙", "earth"}, {"魔兽|游戏", "game"}, {"卡通|黏土", "clay"}, {"换脸|人物|电影", "cinema"},
		{"界面|卡片|页面", "interface"}, {"代码|编程|程序", "laptop"}, {"品牌|时尚", "style"}, {"摄影|拍摄", "scan"},
	}
	used := map[string]int{}
	for _, c := range items {
		if c.Source == "精选" {
			used[c.Art] = 1
		}
	}
	for i, c := range items {
		if c.Source == "精选" {
			continue
		}
		pool := groups[c.Category]
		if len(pool) == 0 {
			pool = []string{"style", "study", "cloud", "cinema", "float", "market", "camp"}
		}
		best := c.Art
		for _, m := range matches {
			if containsWord(c.Title, m.key) {
				best = m.name
				break
			}
		}
		if used[best] > 0 {
			for _, alt := range pool {
				if used[alt] < used[best] {
					best = alt
				}
			}
		}
		items[i].Art = best
		used[best]++
	}
}
