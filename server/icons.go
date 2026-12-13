package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// Only the normalized domain goes to the icon index. Never issue a request
// to a submitted URL or forward the visitor's headers or model credentials.
func (a *app) indexedIcon(ctx context.Context, host string) ([]byte, string) {
	const maxBytes = 128 << 10
	for _, target := range []string{"https://cdn.deepseek.com/site-icons/" + host, "https://icons.duckduckgo.com/ip3/" + host + ".ico"} {
		timed, cancel := context.WithTimeout(ctx, 4*time.Second)
		req, err := http.NewRequestWithContext(timed, "GET", target, nil)
		if err != nil {
			cancel()
			continue
		}
		res, err := a.client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		data, e := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
		res.Body.Close()
		cancel()
		if e != nil || res.StatusCode != 200 || len(data) < 64 || len(data) > maxBytes {
			continue
		}
		mime := http.DetectContentType(data)
		switch mime {
		case "image/png", "image/jpeg", "image/webp", "image/x-icon", "image/vnd.microsoft.icon":
			return data, mime
		}
	}
	return nil, ""
}

func (a *app) icon(w http.ResponseWriter, r *http.Request) {
	var raw []byte
	var entry Resource
	if a.db.QueryRowContext(r.Context(), "SELECT data FROM resources WHERE id=?", r.PathValue("id")).Scan(&raw) != nil || json.Unmarshal(raw, &entry) != nil || entry.Kind != "app" {
		http.NotFound(w, r)
		return
	}
	_, host, err := resourceLink(entry.URL)
	if err != nil || host != r.URL.Query().Get("host") || host == "example.org" || strings.HasSuffix(host, ".example.org") {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var data []byte
	var mime string
	cached := func() bool {
		return a.db.QueryRowContext(r.Context(), "SELECT icon,mime FROM icons WHERE host=? AND expires>?", host, time.Now().Unix()).Scan(&data, &mime) == nil
	}
	if !cached() {
		select {
		case a.icons <- struct{}{}:
			defer func() { <-a.icons }()
		case <-r.Context().Done():
			return
		}
		// A repeated click can arrive while the card is still loading.
		if !cached() {
			data, mime = a.indexedIcon(r.Context(), host)
			if r.Context().Err() != nil {
				return
			}
			ttl := 7 * 24 * time.Hour
			if mime == "" {
				ttl = 6 * time.Hour
			}
			a.db.Exec("INSERT OR REPLACE INTO icons(host,icon,mime,expires) VALUES(?,?,?,?)", host, data, mime, time.Now().Add(ttl).Unix())
		}
	}
	if len(data) == 0 || mime == "" {
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Write(data)
}
