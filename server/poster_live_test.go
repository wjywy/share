package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveVideoPoster(t *testing.T) {
	if os.Getenv("VERIFY_POSTERS") != "yes" {
		t.Skip()
	}
	key, err := deepSeekKey()
	if err != nil || key == "" {
		t.Fatal("missing key")
	}
	a := fixture(t)
	a.secret = key
	a.text = "deepseek-flash"
	a.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.deepseek.com" {
			return http.DefaultTransport.RoundTrip(r)
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	for _, c := range []Clip{
		{Title: "一列火车穿过向日葵田", URL: "https://www.douyin.com/video/99888111199999999", Subject: "红色蒸汽火车拖着一串白烟，在盛开的金色向日葵田中向右驶过。", AI: AIProof{Method: "视频生成", Basis: "作者声明", Detail: "作者说明用可灵生成蒸汽火车驶过花田的镜头。"}},
		{Title: "海底潜航", URL: "https://www.douyin.com/video/99888111188888888", Subject: "圆窗黄色潜水艇向下照亮一只发光的粉红色水母，周围是深蓝色海水。", AI: AIProof{Method: "视频生成", Basis: "作者声明", Detail: "作者说明用可灵生成潜水艇在海底遇到水母的镜头。"}},
	} {
		if n, e := insertMany(a.db, []Clip{c}, "DeepSeek 检索"); e != nil || n != 1 {
			t.Fatal(n, e)
		}
		if ok, e := a.processPoster(context.Background(), time.Now()); !ok || e != nil {
			t.Fatal(e)
		}
		_, _, id, _ := identify(c.URL)
		var data []byte
		var kind string
		if e := a.db.QueryRow("SELECT image,kind FROM clip_covers WHERE item=?", id).Scan(&data, &kind); e != nil || kind != illustration {
			t.Error(kind, e)
			continue
		}
		if e := os.WriteFile("../.checks/"+id+".svg", data, 0600); e != nil {
			t.Fatal(e)
		}
		t.Log(id, len(data))
	}
}
