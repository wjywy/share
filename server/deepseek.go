package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func deepSeekKey() (string, error) {
	if v := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")); v != "" {
		return v, nil
	}
	path := os.Getenv("DEEPSEEK_API_KEY_FILE")
	if path == "" {
		return "", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return "", errors.New("无法读取 DeepSeek 密钥文件")
	}
	return strings.TrimSpace(string(raw)), nil
}

// The host is fixed and the HTTP client refuses redirects. Never surface an upstream body.
func (a *app) deepPost(ctx context.Context, endpoint string, body, out any) error {
	if a.secret == "" {
		return errors.New("未配置 DeepSeek")
	}
	data, e := json.Marshal(body)
	if e != nil {
		return errors.New("请求数据错误")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.deepseek.com/"+endpoint, bytes.NewReader(data))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	req.Header.Set("Content-Type", "application/json")
	resp, e := a.client.Do(req)
	if e != nil {
		return errors.New("暂时无法连接 DeepSeek")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("DeepSeek 请求失败 (HTTP %d)", resp.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out) != nil {
		return errIncomplete
	}
	return nil
}

func (a *app) chat(ctx context.Context, system, input string, limit int, dest any) error {
	return a.multimodal(ctx, a.text, system, input, limit, dest)
}
func (a *app) multimodal(ctx context.Context, model, system string, input any, limit int, dest any) error {
	body := map[string]any{"model": model, "stream": false, "thinking": map[string]string{"type": "disabled"}, "response_format": map[string]string{"type": "json_object"}, "temperature": 0.15, "max_tokens": limit, "messages": []map[string]any{{"role": "system", "content": system}, {"role": "user", "content": input}}}
	var res struct {
		Choices []struct {
			Message struct{ Content string }
			Reason  string `json:"finish_reason"`
		}
	}
	if err := a.deepPost(ctx, "chat/completions", body, &res); err != nil {
		return err
	}
	if len(res.Choices) == 0 || res.Choices[0].Reason == "length" || json.Unmarshal([]byte(res.Choices[0].Message.Content), dest) != nil {
		return errIncomplete
	}
	return nil
}

func (a *app) cloudText(ctx context.Context, system string, user map[string]any, fields []string, compact bool) (map[string]string, error) {
	if !a.spend("generation", a.allowance, 1) {
		return nil, errors.New("今日在线生成已达上限")
	}
	system += "\n只输出 JSON 对象，包含这些字符串字段，逐一填写具体内容：" + strings.Join(fields, "、")
	if compact {
		system += "。每项限一句短句。"
	}
	raw := map[string]json.RawMessage{}
	if err := a.chat(ctx, system, user["content"].(string), 1200, &raw); err != nil {
		return nil, err
	}
	return validatedOutput(fields, raw)
}

type hit struct {
	URL     string `json:"url"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Snippet string `json:"snippet"`
	Content string `json:"content,omitempty"`
}

func (a *app) search(ctx context.Context, q string) ([]hit, error) {
	var data struct{ Results []hit }
	limited, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	err := a.deepPost(limited, "v1/tools/search", map[string]any{"query": q, "count": 25, "need_content": true}, &data)
	if err == nil && data.Results == nil {
		return nil, errIncomplete
	}
	return data.Results, err
}
func (a *app) fetchPage(ctx context.Context, link string) (hit, error) {
	var page hit
	limited, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	err := a.deepPost(limited, "v1/tools/fetch", map[string]string{"url": link}, &page)
	page.URL = link
	return page, err
}
