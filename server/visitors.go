package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

type visitorKey struct{}

func visitor(r *http.Request) string {
	if v, ok := r.Context().Value(visitorKey{}).(string); ok {
		return v
	}
	return "local"
}
func (a *app) spend(key string, limit, n int) bool {
	if n > limit || n < 1 {
		return false
	}
	day := time.Now().In(china).Format(time.DateOnly)
	res, e := a.db.Exec(`INSERT INTO quotas(day,action,amount) VALUES(?,?,?) ON CONFLICT(day,action) DO UPDATE SET amount=amount+excluded.amount WHERE amount+excluded.amount<=?`, day, key, n, limit)
	if e != nil {
		return false
	}
	count, _ := res.RowsAffected()
	return count == 1
}

// Only the hash of an opaque browser token is stored. No login, third-party cookies or client-supplied owner IDs.
func (a *app) public(w http.ResponseWriter, r *http.Request, next http.Handler) {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/") || path == "/api/health" {
		next.ServeHTTP(w, r)
		return
	}
	if path == "/api/sync" || strings.HasPrefix(path, "/api/candidates") || strings.HasSuffix(path, "/visual") {
		fail(w, 403, "仅限后台操作")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if origin := r.Header.Get("Origin"); origin != "" && origin != "https://"+r.Host {
			fail(w, 403, "仅接受同站请求")
			return
		}
	}
	c, _ := r.Cookie("framepick_visitor")
	if c == nil || len(c.Value) != 64 {
		token := make([]byte, 32)
		if _, err := rand.Read(token); err != nil {
			fail(w, 500, "无法创建会话")
			return
		}
		c = &http.Cookie{Name: "framepick_visitor", Value: hex.EncodeToString(token), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: true, Path: a.cookiePath, MaxAge: 31536000}
		http.SetCookie(w, c)
	}
	hash := sha256.Sum256([]byte(c.Value))
	who := hex.EncodeToString(hash[:])
	if r.Method == "POST" || r.Method == "PUT" {
		kind, limit := "edit", 60
		switch {
		case strings.HasSuffix(path, "/saved"):
			kind, limit = "save", 500
		case strings.HasSuffix(path, "/analyze") || strings.HasSuffix(path, "/storyboard"):
			kind, limit = "ai", 100
		case path == "/api/preview":
			kind, limit = "preview", 100
		}
		if !a.spend(who+kind, limit, 1) {
			fail(w, 429, "今日操作已达上限")
			return
		}
	}
	next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), visitorKey{}, who)))
}

func (a *app) owns(r *http.Request, id string) bool {
	if a.host == "" {
		return true
	}
	var n int
	return a.db.QueryRow("SELECT 1 FROM owners WHERE item=? AND visitor=?", id, visitor(r)).Scan(&n) == nil
}

func personalize(db *sql.DB, items []Clip, who string) error {
	if who == "local" {
		for i, c := range items {
			items[i].Mine = c.Source == "手动收录"
		}
		return nil
	}
	rows, err := db.Query("SELECT item,stamp FROM marks WHERE visitor=? UNION ALL SELECT item,-1 FROM owners WHERE visitor=?", who, who)
	if err != nil {
		return err
	}
	defer rows.Close()
	saved := map[string]int64{}
	mine := map[string]bool{}
	for rows.Next() {
		var k string
		var v int64
		if e := rows.Scan(&k, &v); e != nil {
			return e
		}
		if v < 0 {
			mine[k] = true
		} else {
			saved[k] = v
		}
	}
	for i, c := range items {
		items[i].Mine = mine[c.ID]
		items[i].Saved = saved[c.ID]
		if !mine[c.ID] {
			items[i].Notes = ""
		}
	}
	return rows.Err()
}

func (a *app) bookmark(w http.ResponseWriter, r *http.Request, resource bool, stamp int64) {
	table := "clips"
	if resource {
		table = "resources"
	}
	id := r.PathValue("id")
	var n int
	if a.db.QueryRow("SELECT 1 FROM "+table+" WHERE id=?", id).Scan(&n) != nil {
		fail(w, 404, "内容不存在")
		return
	}
	var e error
	if stamp == 0 {
		_, e = a.db.Exec("DELETE FROM marks WHERE item=? AND visitor=?", id, visitor(r))
	} else {
		_, e = a.db.Exec("INSERT OR REPLACE INTO marks(item,visitor,stamp) VALUES(?,?,?)", id, visitor(r), stamp)
	}
	if e != nil {
		fail(w, 500, "收藏更新失败")
		return
	}
	respond(w, 200, map[string]int64{"saved": stamp})
}
