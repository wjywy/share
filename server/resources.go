package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed apps.json
var builtins []byte

type Resource struct {
	ID           string   `json:"id,omitempty"`
	Kind         string   `json:"kind"`
	URL          string   `json:"url"`
	Title        string   `json:"title"`
	Category     string   `json:"category"`
	Description  string   `json:"description"`
	Body         string   `json:"body,omitempty"`
	Tags         []string `json:"tags"`
	Source       string   `json:"source,omitempty"`
	Added        int64    `json:"added,omitempty"`
	Saved        int64    `json:"saved,omitempty"`
	Mine         bool     `json:"mine,omitempty"`
	Confirmed    bool     `json:"confirmed,omitempty"`
	CoverKind    string   `json:"coverKind,omitempty"`
	CoverVersion string   `json:"coverVersion,omitempty"`
}

var appCats = []string{"图像设计", "视频创作", "编程开发", "写作办公", "音乐音频", "搜索研究", "效率工具", "其他"}
var contentCats = []string{"提示词", "工作流", "图像", "音频", "文章", "开源项目", "其他"}
var hostName = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*\.[a-z]{2,63}$`)
var redirectName = regexp.MustCompile(`(?i)^(?:redirect(?:_uri|_url)?|return(?:url)?|callback|next|url|target|dest|destination|token|access_token|password|api[_-]?key|secret|signature|auth)$`)

// Resource links are outbound only. Never fetch a visitor-supplied URL on the server.
func resourceLink(raw string) (string, string, error) {
	invalid := errors.New("请使用公开的网站链接，去掉账号、密钥、跳转或本机地址")
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || len(raw) > 2048 || u.User != nil || u.Opaque != "" || (u.Scheme != "https" && u.Scheme != "http") || u.Port() != "" || strings.Contains(raw, "\\") {
		return "", "", invalid
	}
	host := strings.ToLower(u.Hostname())
	if !hostName.MatchString(host) || net.ParseIP(host) != nil || len(host) > 253 {
		return "", "", invalid
	}
	for _, suffix := range []string{".local", ".localhost", ".internal", ".lan", ".home", ".test", ".invalid", ".onion"} {
		if strings.HasSuffix(host, suffix) {
			return "", "", invalid
		}
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return "", "", invalid
	}
	for k := range q {
		if redirectName.MatchString(k) {
			return "", "", invalid
		}
		if strings.HasPrefix(strings.ToLower(k), "utm_") || slices.Contains([]string{"fbclid", "gclid", "ref", "ref_src", "spm"}, k) {
			q.Del(k)
		}
	}
	u.Host = host
	u.RawQuery = q.Encode()
	u.ForceQuery = false
	if u.Path == "/" {
		u.Path = ""
	}
	if strings.Contains(u.Fragment, "=") {
		u.Fragment = ""
	}
	return u.String(), strings.TrimPrefix(host, "www."), nil
}

func resourceData(in Resource, source string) (Resource, string, error) {
	x := Resource{Kind: in.Kind, Title: strings.TrimSpace(in.Title), Category: in.Category, Description: strings.Join(strings.Fields(in.Description), " "), Body: strings.TrimSpace(in.Body), Source: source, Added: time.Now().UnixMilli()}
	var key string
	if x.Title == "" || utf8.RuneCountInString(x.Title) > 80 || utf8.RuneCountInString(x.Description) < 6 || utf8.RuneCountInString(x.Description) > 240 || utf8.RuneCountInString(x.Body) > 16000 || strings.IndexFunc(x.Title, unicode.IsControl) >= 0 {
		return x, key, errors.New("请填写名称和 6 至 240 字的用途说明，正文最多 16000 字")
	}
	if !in.Confirmed && source == "手动收录" {
		return x, key, errors.New("请确认这是 AI 应用或 AI 创作的内容")
	}
	var host string
	if in.URL != "" {
		var e error
		if x.URL, host, e = resourceLink(in.URL); e != nil {
			return x, key, e
		}
		if _, _, _, e = identify(x.URL); e == nil {
			return x, key, errors.New("请在视频收录中填写这条作品的创作依据")
		}
	}
	switch x.Kind {
	case "app":
		if host == "" || !slices.Contains(appCats, x.Category) {
			return x, key, errors.New("请填写应用官网并选择用途分类")
		}
		key = "app:" + host
	case "custom":
		if (x.URL == "" && x.Body == "") || !slices.Contains(contentCats, x.Category) {
			return x, key, errors.New("自定义内容需要正文或链接，并选择内容类型")
		}
		key = "custom:" + x.URL
		if x.URL == "" {
			key += x.Title + "\n" + x.Body
		}
	default:
		return x, key, errors.New("未知内容类型")
	}
	for _, tag := range in.Tags {
		tag = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(tag), "#"))
		if tag != "" && tag != x.Category && utf8.RuneCountInString(tag) <= 18 && !strings.ContainsAny(tag, "<>\n\t") && !slices.Contains(x.Tags, tag) {
			x.Tags = append(x.Tags, tag)
		}
		if len(x.Tags) == 6 {
			break
		}
	}
	if len(x.Tags) == 0 {
		for _, t := range []string{"配音", "视频", "绘画", "字幕", "写作", "设计", "音乐", "翻译", "开发", "搜索", "剪辑", "自动化", "生成", "提示词", "智能体", "绘图", "数据", "配乐", "办公", "代码"} {
			if strings.Contains(x.Title+x.Description, t) {
				x.Tags = append(x.Tags, t)
			}
			if len(x.Tags) == 3 {
				break
			}
		}
		if len(x.Tags) == 0 {
			x.Tags = []string{x.Category}
		}
	}
	key = fmt.Sprintf("r%x", sha256.Sum256([]byte(key)))[:25]
	x.ID = key
	if source == "精选" {
		x.Added = 0
	}
	return x, key, nil
}

func initCollections(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS resources(id TEXT PRIMARY KEY, identity TEXT UNIQUE NOT NULL, data BLOB NOT NULL,owner TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS icons(host TEXT PRIMARY KEY, icon BLOB, mime TEXT, expires INTEGER);
 CREATE TABLE IF NOT EXISTS marks(item TEXT NOT NULL, visitor TEXT NOT NULL, stamp INTEGER, PRIMARY KEY(item,visitor));
 CREATE TABLE IF NOT EXISTS owners(item TEXT PRIMARY KEY REFERENCES clips(id) ON DELETE CASCADE,visitor TEXT NOT NULL);
 CREATE TRIGGER IF NOT EXISTS clear_clip_marks AFTER DELETE ON clips BEGIN DELETE FROM marks WHERE item=OLD.id; END;
 CREATE TRIGGER IF NOT EXISTS clear_resource_marks AFTER DELETE ON resources BEGIN DELETE FROM marks WHERE item=OLD.id; END;
 CREATE TABLE IF NOT EXISTS runs(day TEXT PRIMARY KEY,started TEXT NOT NULL,finished TEXT,report BLOB);
 CREATE TABLE IF NOT EXISTS quotas(day TEXT,action TEXT,amount INTEGER,PRIMARY KEY(day,action));`)
	if err != nil {
		return err
	}
	var list []Resource
	if err = json.Unmarshal(builtins, &list); err != nil {
		return err
	}
	for _, item := range list {
		if _, _, err = storeResource(db, item, "精选", ""); err != nil {
			return err
		}
	}
	return initCovers(db)
}

func storeResource(db *sql.DB, in Resource, source, owner string) (Resource, bool, error) {
	x, key, err := resourceData(in, source)
	if err != nil {
		return x, false, err
	}
	// User entries retain a stable ID even if the deduplication key changes.
	if owner != "" {
		var buf [12]byte
		rand.Read(buf[:])
		x.ID = fmt.Sprintf("r%x", buf)
	}
	data, _ := json.Marshal(x)
	res, err := db.Exec("INSERT OR IGNORE INTO resources(id,identity,data,owner) VALUES(?,?,?,?)", x.ID, key, data, owner)
	if err != nil {
		return x, false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		err = db.QueryRow("SELECT id FROM resources WHERE identity=?", key).Scan(&x.ID)
	}
	return x, n == 1, err
}

func resources(db *sql.DB, who string) ([]Resource, error) {
	rows, err := db.Query(`SELECT r.data,r.owner,coalesce(m.stamp,0),coalesce(c.kind,''),coalesce(c.version,'') FROM resources r LEFT JOIN covers c ON c.item=r.id LEFT JOIN marks m ON m.item=r.id AND m.visitor=? ORDER BY json_extract(CAST(r.data AS TEXT),'$.added') DESC, r.rowid DESC`, who)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Resource{}
	for rows.Next() {
		var b []byte
		var owner, kind, version string
		var stamp int64
		var x Resource
		if e := rows.Scan(&b, &owner, &stamp, &kind, &version); e != nil {
			return nil, e
		}
		if e := json.Unmarshal(b, &x); e != nil {
			return nil, e
		}
		x.Mine = owner == who && owner != ""
		x.Saved = stamp
		x.CoverKind, x.CoverVersion = kind, version
		list = append(list, x)
	}
	return list, rows.Err()
}
func (a *app) resourceWrite(w http.ResponseWriter, r *http.Request) {
	who := visitor(r)
	id := r.PathValue("id")
	if r.Method == "DELETE" {
		result, e := a.db.Exec("DELETE FROM resources WHERE id=? AND owner=?", id, who)
		if e != nil {
			fail(w, 500, "删除失败")
			return
		}
		if n, _ := result.RowsAffected(); n == 0 {
			fail(w, 404, "没有可删除的内容")
			return
		}
		respond(w, 200, map[string]bool{"removed": true})
		return
	}
	var in Resource
	if !readJSON(w, r, &in, 100<<10) {
		return
	}
	if id == "" {
		if a.host != "" && !a.spend("resource submissions", 200, 1) {
			fail(w, 429, "今日收录已达上限")
			return
		}
		x, created, e := storeResource(a.db, in, "手动收录", who)
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		respond(w, 200, map[string]any{"id": x.ID, "created": created})
		return
	}
	x, key, e := resourceData(in, "手动收录")
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	var old Resource
	var b []byte
	if a.db.QueryRow("SELECT data FROM resources WHERE id=? AND owner=?", id, who).Scan(&b) != nil || json.Unmarshal(b, &old) != nil || old.Kind != x.Kind {
		fail(w, 404, "没有可编辑的内容")
		return
	}
	x.ID = id
	x.Added = old.Added
	b, _ = json.Marshal(x)
	result, e := a.db.Exec("UPDATE resources SET identity=?,data=? WHERE id=? AND owner=?", key, b, id, who)
	if e != nil {
		fail(w, 409, "该链接或内容已存在")
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		fail(w, 404, "没有可编辑的内容")
		return
	}
	respond(w, 200, map[string]string{"id": id})
}
