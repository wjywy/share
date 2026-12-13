package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
)

// Page links are restricted by identify. Thumbnail hosts are a separate,
// platform-specific allowlist. Never follow an image redirect or accept an
// address, a signed URL or an image from an untrusted import as the poster.
func posterHost(platform, raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 4096 || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch platform {
	case "X":
		return host == "pbs.twimg.com" && (strings.HasPrefix(u.Path, "/ext_tw_video_thumb/") || strings.HasPrefix(u.Path, "/amplify_video_thumb/") || strings.HasPrefix(u.Path, "/tweet_video_thumb/"))
	case "TikTok":
		return strings.HasSuffix(host, ".tiktokcdn.com") || strings.HasSuffix(host, ".tiktokcdn-us.com") || strings.HasSuffix(host, ".tiktokcdn-eu.com")
	case "抖音":
		return strings.HasSuffix(host, ".douyinpic.com") || strings.HasSuffix(host, ".douyincdn.com") || strings.HasSuffix(host, ".byteimg.com")
	case "小红书":
		return strings.HasSuffix(host, ".xhscdn.com")
	}
	return false
}

func (a *app) posterGet(ctx context.Context, link string, max int64) ([]byte, string) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if e != nil {
		return nil, ""
	}
	req.Header.Set("User-Agent", "Framepick/1.0 (public video preview)")
	res, e := a.client.Do(req)
	if e != nil {
		return nil, ""
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return nil, res.Header.Get("Location")
	}
	if res.StatusCode != http.StatusOK || res.ContentLength > max {
		return nil, ""
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, max+1))
	if e != nil || int64(len(b)) > max {
		return nil, ""
	}
	return b, ""
}

// Accept only a video Open Graph object that declares the exact permalink,
// or TikTok's item-specific structured data. Do not pick the first page image.
func pagePoster(b []byte, platform, id, externalID string) string {
	z := html.NewTokenizer(bytes.NewReader(b))
	meta := map[string]string{}
	for {
		typ := z.Next()
		if typ == html.ErrorToken {
			break
		}
		if typ != html.StartTagToken && typ != html.SelfClosingTagToken {
			continue
		}
		name, attrs := z.TagName()
		tag := string(name)
		if tag != "meta" && tag != "script" {
			continue
		}
		var key, v, script string
		for attrs {
			k, val, more := z.TagAttr()
			attrs = more
			switch string(k) {
			case "property":
				key = string(val)
			case "content":
				v = string(val)
			case "id":
				script = string(val)
			}
		}
		if tag == "meta" && strings.HasPrefix(key, "og:") && meta[key] == "" {
			meta[key] = v
		}
		if platform == "TikTok" && tag == "script" && script == "__UNIVERSAL_DATA_FOR_REHYDRATION__" && z.Next() == html.TextToken {
			var data struct {
				Scope struct {
					Detail struct {
						Info struct {
							Item struct {
								ID    string `json:"id"`
								Video struct {
									Cover string `json:"cover"`
								} `json:"video"`
							} `json:"itemStruct"`
						} `json:"itemInfo"`
					} `json:"webapp.video-detail"`
				} `json:"__DEFAULT_SCOPE__"`
			}
			if json.Unmarshal(z.Text(), &data) == nil {
				item := data.Scope.Detail.Info.Item
				if item.ID == externalID && item.Video.Cover != "" {
					return item.Video.Cover
				}
			}
		}
	}
	_, _, canonical, e := identify(meta["og:url"])
	if e == nil && canonical == id && (meta["og:type"] == "video" || strings.HasPrefix(meta["og:type"], "video.") || meta["og:video"] != "") {
		return meta["og:image"]
	}
	return ""
}

func (a *app) original(ctx context.Context, c Clip) []byte {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	platform, link, id, e := identify(c.URL)
	if e != nil || platform != c.Platform || id != c.ID {
		return nil
	}
	var src string
	for hop := 0; hop < 3; hop++ {
		u, _ := url.Parse(link)
		u.RawQuery = ""
		short := u.Host == "v.douyin.com" || u.Host == "xhslink.com" || u.Host == "www.xhslink.com" || u.Host == "vm.tiktok.com" || u.Host == "vt.tiktok.com" || strings.HasPrefix(u.Path, "/t/")
		b, location := a.posterGet(ctx, u.String(), 2<<20)
		if location == "" {
			src = pagePoster(b, platform, id, path.Base(u.Path))
			if src == "" && platform == "TikTok" && !short {
				raw, _ := a.posterGet(ctx, "https://www.tiktok.com/oembed?url="+url.QueryEscape(u.String()), 128<<10)
				var meta struct {
					ID        string `json:"embed_product_id"`
					Type      string `json:"type"`
					Thumbnail string `json:"thumbnail_url"`
				}
				if json.Unmarshal(raw, &meta) == nil && meta.Type == "video" && meta.ID == path.Base(u.Path) {
					src = meta.Thumbnail
				}
			}
			break
		}
		p, next, nextID, err := identify(location)
		if err != nil || p != platform || (!short && nextID != id) {
			return nil
		}
		link, id = next, nextID
	}
	if !posterHost(platform, src) {
		return nil
	}
	data, _ := a.posterGet(ctx, src, 4<<20)
	return posterJPEG(data)
}

func posterJPEG(data []byte) []byte {
	cfg, typ, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || (typ != "jpeg" && typ != "png" && typ != "webp") || cfg.Width < 240 || cfg.Height < 160 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 8400000 || cfg.Width > cfg.Height*3 || cfg.Height > cfg.Width*3 {
		return nil
	}
	src, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return nil
	}
	// Reject blank frames and tiny corner marks on a uniform background.
	var bins [64]int
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			r, g, b, _ := src.At(x*cfg.Width/32, y*cfg.Height/32).RGBA()
			i := (r>>14)*16 + (g>>14)*4 + (b >> 14)
			bins[i]++
			if bins[i] > 950 {
				return nil
			}
		}
	}
	longest := max(cfg.Width, cfg.Height)
	if longest > 1080 {
		dst := image.NewRGBA(image.Rect(0, 0, cfg.Width*1080/longest, cfg.Height*1080/longest))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		src = dst
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, src, &jpeg.Options{Quality: 86}) != nil || buf.Len() > 900<<10 {
		return nil
	}
	return buf.Bytes()
}
