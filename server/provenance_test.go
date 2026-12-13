package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func proof() AIProof {
	return AIProof{Method: "代码动画", Basis: "作者声明", Detail: "作者说明全部动画由 Claude Code 编写代码生成"}
}

func TestEvidenceRequiredForEveryWrite(t *testing.T) {
	a := fixture(t)
	h := a.handler(t.TempDir())
	before, _ := all(a.db)
	valid := Clip{URL: "https://x.com/example/status/919191911111", Title: "海面上的一片云", AI: proof()}
	other := Clip{URL: "https://v.douyin.com/Somelink/", Title: "AI 讲解视频", Tags: []string{"AI 生成", "Vibe Coding"}}
	call(t, h, "POST", "clips", []Clip{valid, other}, 400)
	after, _ := all(a.db)
	if len(before) != len(after) {
		t.Fatal("partial write")
	}
	for _, s := range []string{"", "AI", "只有标签没有证据", "不是 AI 生成的内容", "疑似 AI 生成的动效", "仅用 AI 生成字幕", "普通拍摄，不涉及 AI 生成画面", "仅介绍 AI 生成动画的教程", "未使用 AI 制作的短片", "NOT AI generated video", "no AI generated content"} {
		other.AI = proof()
		other.AI.Detail = s
		if other.AI.validate() == nil {
			t.Fatalf("admitted invalid disclosure: %q", s)
		}
		call(t, h, "POST", "clips", []Clip{other}, 400)
	}
	other.AI = proof()
	other.AI.Basis = "看起来像AI"
	call(t, h, "POST", "clips", []Clip{other}, 400)
	other.AI = proof()
	other.AI.Method = "实拍"
	call(t, h, "POST", "clips", []Clip{other}, 400)
	call(t, h, "POST", "clips", []Clip{valid}, 200)
	_, _, id, _ := identify(valid.URL)
	call(t, h, "PUT", "clips/"+id, other, 400)
	if got, e := byID(a.db, id); e != nil || got.AI != valid.AI || got.Title != valid.Title {
		t.Fatal("invalid edit replaced item")
	}
}
func TestCandidateIsolationAndReview(t *testing.T) {
	a := fixture(t)
	h := a.handler(t.TempDir())
	c := Clip{URL: "https://www.douyin.com/video/7654321891099", Title: "AI 创作课", Tags: []string{"AI 生成", "Vibe Coding"}}
	other := Clip{URL: "https://x.com/post/status/7654123098", Title: "普通视频"}
	_, _, id, _ := identify(c.URL)
	r, e := importBatch(a.db, []Clip{c, other}, "跨平台授权源")
	if e != nil || r.pending != 2 || r.active != 0 {
		t.Fatal(e, r)
	}
	if strings.Contains(string(call(t, h, "GET", "library", nil, 200)), id) {
		t.Error("candidate in library")
	}
	if strings.Contains(string(call(t, h, "POST", "preview", map[string]string{"url": c.URL}, 200)), "existing") {
		t.Error("candidate reported as active")
	}
	call(t, h, "POST", "clips/"+id+"/analyze", FrameRequest{}, 404)
	call(t, h, "POST", "clips/"+id+"/storyboard", storyBrief{Topic: "纸船", Duration: 15, Format: "1:1 方形"}, 404)
	call(t, h, "PUT", "clips/"+id+"/saved", map[string]bool{"saved": true}, 404)
	_, _, id2, _ := identify(other.URL)
	call(t, h, "DELETE", "candidates/"+id2, nil, 200)
	if _, e = importBatch(a.db, []Clip{other}, "跨平台授权源"); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(call(t, h, "GET", "candidates", nil, 200)), id2) {
		t.Error("dismissed candidate reappeared")
	}
	c.AI = proof()
	call(t, h, "POST", "clips", []Clip{c}, 200)
	if _, e = byID(a.db, id); e != nil {
		t.Fatal(e)
	}
	if string(call(t, h, "GET", "candidates", nil, 200)) != "[]\n" {
		t.Error("candidate was not removed after admission")
	}
}

func TestOldDatabaseUpgrade(t *testing.T) {
	name := filepath.Join(t.TempDir(), "before.db")
	db, e := database(name)
	if e != nil {
		t.Fatal(e)
	}
	initial, _ := all(db)
	const mark = 327
	// Simulate a non-AI bundled link, a saved retired pick and a user's private note.
	old := []Clip{
		{URL: "https://www.douyin.com/video/987601234567890", Source: "精选", Title: "旧的实拍样片"},
		{URL: "https://www.douyin.com/video/987601234567891", Source: "精选", Title: "已收藏的旧片"},
		{URL: "https://x.com/person/status/987601234567892", Source: "手动收录", Title: "手动导入过的作品", Notes: "保留我的笔记"},
	}
	for i := range old {
		c := &old[i]
		c.Platform, _, c.ID, _ = identify(c.URL)
		record, _ := json.Marshal(c)
		stamp := 0
		if i == 1 {
			stamp = mark
		}
		if _, e = db.Exec("INSERT INTO clips(id,data,source,saved) VALUES(?,?,?,?)", c.ID, record, c.Source, stamp); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("INSERT INTO visual_analysis(id,data) VALUES(?,?)", old[1].ID, []byte(`{"remembered":true}`)); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE clips SET saved=42 WHERE id=?", initial[0].ID); e != nil {
		t.Fatal(e)
	}
	db.Close()
	for i := 0; i < 2; i++ {
		db, e = database(name)
		if e != nil {
			t.Fatal(e)
		}
		a := newApp(db)
		live, _ := all(db)
		if len(live) != len(initial) || live[0].Saved != 42 {
			t.Fatal("unexpected live records", len(live))
		}
		var n int
		if e = db.QueryRow("SELECT count(*) FROM clips").Scan(&n); e != nil || n != len(initial) {
			t.Fatal("stale work persisted")
		}
		var pending []Clip
		if e = json.Unmarshal(call(t, a.handler(t.TempDir()), "GET", "candidates", nil, 200), &pending); e != nil || len(pending) != 2 || pending[0].ID != old[1].ID || pending[0].Saved != mark || pending[1].Notes != old[2].Notes {
			t.Fatal("legacy candidate loss", e, pending)
		}
		if i == 0 {
			db.Close()
		}
	}
	defer db.Close()
	old[1].AI = proof()
	if _, e = insertMany(db, []Clip{old[1]}, "手动收录"); e != nil {
		t.Fatal(e)
	}
	restored, e := byID(db, old[1].ID)
	if e != nil || restored.Saved != mark || restored.Source != "手动收录" {
		t.Fatal("saved state missing", restored)
	}
	var n int
	if e = db.QueryRow("SELECT count(*) FROM visual_analysis WHERE id=?", old[1].ID).Scan(&n); e != nil || n != 1 {
		t.Fatal("opted-in notes lost", e)
	}
}

func TestDisclosureSpecificity(t *testing.T) {
	for _, row := range []struct {
		method, detail string
		valid          bool
	}{
		{"视频生成", "这是 AI 生成视频的教程", false},
		{"视频生成", "视频里的字幕由 AI 生成", false},
		{"视频生成", "视频由摄影师拍摄，仅用 AI 做了调色", false},
		{"视频生成", "我学习 AI 生成视频以后写的一篇教程", false},
		{"视频生成", "A painted video made at my studio", false},
		{"视频生成", "AI 创作，AI 创作，AI 创作", false},
		{"视频生成", "视频有 AI 生成的话题标签", false},
		{"视频生成", "#AIGC #AI 生成视频 #视频生成", false},
		{"视频生成", "https://example.org/ai-generated-video", false},
		{"视频生成", "我用 AI 做了一支原创 MV", true},
		{"视频生成", "这首配乐由 Suno 合成", false},
		{"视频生成", "作者使用可灵生成了全部海底镜头", true},
		{"视频生成", "All scenes generated with Veo 3", true},
		{"视频生成", "我用 AI 生成了整段教程的动画画面", true},
		{"图生视频", "作者用可灵把自己的插画制作成了连续镜头", true},
		{"代码动画", "我用 Claude Code 编写代码绘制轨道运动", true},
		{"音乐生成", "作者用 Suno 创作了片中的原创配乐", true},
	} {
		p := AIProof{Method: row.method, Basis: "作者声明", Detail: row.detail}
		if err := p.validate(); (err == nil) != row.valid {
			t.Errorf("%q expected %t, got %v", row.detail, row.valid, err)
		}
	}
}

func TestCatalogProofAndReferences(t *testing.T) {
	a := fixture(t)
	list, e := all(a.db)
	if e != nil || len(list) == 0 {
		t.Fatalf("empty catalog %v", e)
	}
	for _, c := range list {
		if c.AI.validate() != nil || c.AI.Basis == "本人创作" {
			t.Errorf("invalid disclosure for %s", c.Title)
		}
		if c.AI.Basis == "制作记录" && !strings.HasPrefix(c.EvidenceURL, "https://") {
			t.Errorf("missing production record for %s", c.Title)
		}
	}
	clip := Clip{URL: "https://v.douyin.com/testEvidence/", Title: "只有主题图", AI: proof(), EvidenceURL: "https://example.invalid/untrusted"}
	for _, source := range []string{"手动收录", "跨平台授权源"} {
		out, e := prepare(clip, source)
		if e != nil || out.EvidenceURL != "" {
			t.Errorf("untrusted production link from %s", source)
		}
	}
}

func TestSelfAttestationIsLocalOnly(t *testing.T) {
	a := fixture(t)
	c := Clip{URL: "https://x.com/creator/status/1234567899123456", Title: "一场数字烟火", AI: proof()}
	c.AI.Basis = "本人创作"
	if n, err := importBatch(a.db, []Clip{c}, "跨平台授权源"); err != nil || n.pending != 1 || n.active != 0 {
		t.Fatal("unverified self attestation", n, err)
	}
	if n, err := insertMany(a.db, []Clip{c}, "手动收录"); err != nil || n != 1 {
		t.Fatal("local self attestation was refused", n, err)
	}
}
