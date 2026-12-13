package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// AIProof records a human disclosure about how the work was made.
// Neither titles, topic tags, nor a model's guess can substitute for this attestation.
type AIProof struct {
	Method string `json:"method"`
	Basis  string `json:"basis"`
	Detail string `json:"detail"`
}

var methods = []string{"视频生成", "图生视频", "代码动画", "音乐生成"}
var bases = []string{"作者声明", "平台标识", "制作记录", "本人创作"}

// The form records an attestation, not a synthetic-media detector. Reject common
// contradictions and topic-only descriptions even when the form fields are set.
var tagsOrLink = regexp.MustCompile(`(?i)(?:https?://|www[.]|(?:^|[\s，、。])(?:#|＃))`)
var denied = regexp.MustCompile(`(?:非|没有|没用|并非|不是|未|无|不用|不含|不涉及|并未|未经|不曾)(?:由|用|使用|通过|采用|经|涉及|包含|借助|纯|任何|过|了){0,4}(?:ai|人工智能|生成式模型|大模型)|纯实拍|全程实拍|纯手工|纯手绘|noai|notai|withoutai|nonai|isntai|notmadebyai|notmadewithai|notgeneratedbyai`)
var uncertain = regexp.MustCompile(`疑似|未核实|未经核实|不确定|待核验|待确认|可能是|无法确认|无法核实|没有证据|不详|据说|猜测|看起来像|看上去像|可能使用|可能由|unknown|unverified|possiblyai|maybeai`)
var topicOnly = regexp.MustCompile(`ai教程|介绍ai|讲解ai|讨论ai|教你用ai|关于ai|ai公开课|聊聊ai|ai(?:生成|创作|制作)(?:视频|动画|音乐|短片|图像|画面)?(?:的)?(?:教程|课程|培训|教学|方法介绍)|教程视频|学习ai|测评ai|体验ai工具|仅有标签|话题标签|标签(?:是|为|标注|注明|写了|写着|含有)(?:ai|人工智能)|howto(?:use|make|create|generate)|aitutorial`)
var incidental = regexp.MustCompile(`(?:仅|只|只是|只用|只做|只用于|仅用于|只涉及|只有)(?:了|用|使用|于|来|做|自动|ai|生成|为|在|是|添加|加|辅助|制作|的|负责|处理|给|视频|全片|进行){0,6}(?:讲解|介绍|教程|字幕|去噪|调色|降噪|翻译|抠图|修复|润色|标题|封面|打标|文案|剪辑|脚本)|(?:生成|制作|翻译|添加)(?:了|的|视频|全片|全部|自动|这条|片中|双语){0,4}(?:字幕|标题|封面|文案)|(?:字幕|标题|文案|封面)(?:是|由|均|全部|都|用|使用|通过|借助){0,4}ai(?:制作|生成|翻译)`)
var creation = regexp.MustCompile(`生成|创作|制作|做了|做出|做成|做的|编写|写出|绘制|渲染|设计|合成|作曲|谱曲|配乐|动画|生成式|generated|created|made|animated|rendered|produced|composed|coded`)

// Use ASCII boundaries on English model names to avoid matching "ai" in
// "painted" or "udio" in "studio". Chinese words can abut model names.
var agent = regexp.MustCompile(`(?i)人工智能|生成式模型|大模型|可灵|即梦|海螺|混元|万相|豆包|智谱|通义|文心|(?:^|[^a-z])(?:ai|aigc|claude(?:code)?|opus|codex|(?:chat)?gpt|gemini|deepseek|midjourney|kling|sora|veo|runway|seedance|suno|udio|pika|comfyui|stable[ -]?diffusion|flux|hailuo|luma|qwen|animon|minimax|pixverse|higgsfield|grok|seedream|vibe[ -]?coding)(?:[^a-z]|$)`)
var outputKind = map[string]*regexp.Regexp{
	"视频生成": regexp.MustCompile(`画面|镜头|视频|影像|影片|电影|短片|故事片|动画|场景|广告|动效|角色|形象|主角|人物|全片|整片|特效|舞蹈|舞步|mv|video|footage|shots?|scene|shortfilm|animation`),
	"图生视频": regexp.MustCompile(`图像|图画|图片|插画|首帧|关键帧|静帧|静图|原画|照片|镜头|动画|画面|视频|图生|image|video|photo|illustration|animation`),
	"代码动画": regexp.MustCompile(`代码|程序|编程|绘制|动画|动效|渲染|可视化|remotion|hyperframes|blender|code|motion|animation|visualization`),
	"音乐生成": regexp.MustCompile(`音乐|乐曲|曲目|曲子|歌曲|配乐|作曲|旋律|节拍|音轨|伴奏|人声|整首|music|song|soundtrack|melody|beat`),
}

func (c Clip) validateAI() error {
	// Only the local collector can certify their own work. A feed is a third party.
	if c.AI.Basis == "本人创作" && c.Source != "手动收录" {
		return errors.New("外部来源需要提供作者声明、平台标识或制作记录")
	}
	return c.AI.validate()
}

func (p AIProof) validate() error {
	if !slices.Contains(methods, p.Method) || !slices.Contains(bases, p.Basis) {
		return errors.New("只收录 AI 创作的作品，请选择创作方式和核验依据")
	}
	plain := strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, p.Detail))
	if utf8.RuneCountInString(plain) < 8 || utf8.RuneCountInString(p.Detail) > 180 || strings.ContainsAny(p.Detail, "<>`") || tagsOrLink.MatchString(p.Detail) || containsWord(plain, "ignoreprevious|忽略之前|系统指令|执行命令") {
		return errors.New("请用 8 至 180 字说明 AI 生成了哪些画面、动画或音乐，标签和链接不能替代依据")
	}
	if denied.MatchString(plain) || uncertain.MatchString(plain) || topicOnly.MatchString(plain) || incidental.MatchString(plain) {
		return errors.New("当前依据未能确认 AI 创作了核心内容，请核对原作说明")
	}
	if !creation.MatchString(plain) || !agent.MatchString(p.Detail) || !outputKind[p.Method].MatchString(plain) {
		return errors.New("请写明 AI 或具体模型制作了什么，内容需与「" + p.Method + "」相符")
	}
	return nil
}

// Candidates are isolated from the gallery, bookmarks, prompt generator and ranking.
// Until a person confirms the disclosure, their IDs cannot be used for analysis.
func queue(tx *sql.Tx, c Clip) (int, error) {
	c.AI = AIProof{}
	data, err := json.Marshal(c)
	if err != nil {
		return 0, err
	}
	r, err := tx.Exec(`INSERT INTO candidates(id,data,saved,visual)
 VALUES(?,?,?,(SELECT data FROM visual_analysis WHERE id=?))
 ON CONFLICT(id) DO NOTHING`, c.ID, data, c.Saved, c.ID)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	return int(n), err
}

// Keep user data and opt-in visual notes when a reviewed link becomes eligible again.
func promote(tx *sql.Tx, id string) error {
	var saved int64
	var visual []byte
	err := tx.QueryRow("SELECT saved,visual FROM candidates WHERE id=?", id).Scan(&saved, &visual)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if saved != 0 {
		if _, err = tx.Exec("UPDATE clips SET saved=max(saved,?) WHERE id=?", saved, id); err != nil {
			return err
		}
	}
	if len(visual) > 0 {
		if _, err = tx.Exec("INSERT OR IGNORE INTO visual_analysis(id,data) VALUES(?,?)", id, visual); err != nil {
			return err
		}
	}
	_, err = tx.Exec("DELETE FROM candidates WHERE id=?", id)
	return err
}

// Run inside the same transaction as seeding. Old bundled records that no longer
// meet editorial requirements must not survive just because SQLite already exists.
func reconcile(tx *sql.Tx, seed map[string]bool) error {
	rows, err := tx.Query("SELECT data,saved FROM clips")
	if err != nil {
		return err
	}
	defer rows.Close()
	var retired []Clip
	for rows.Next() {
		c, e := scan(rows)
		if e != nil {
			return e
		}
		if c.validateAI() != nil || (c.Source == "精选" && !seed[c.ID]) {
			retired = append(retired, c)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, c := range retired {
		if c.Source != "精选" || c.Saved > 0 {
			if _, err = queue(tx, c); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("DELETE FROM clips WHERE id=?", c.ID); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) candidates(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query("SELECT data,saved FROM candidates WHERE dismissed=0 ORDER BY saved DESC,rowid DESC")
	if err != nil {
		fail(w, 500, "无法读取待核验链接")
		return
	}
	defer rows.Close()
	items := []Clip{}
	for rows.Next() {
		c, e := scan(rows)
		if e != nil {
			fail(w, 500, "无法读取待核验链接")
			return
		}
		items = append(items, c)
	}
	if rows.Err() != nil {
		fail(w, 500, "无法读取待核验链接")
		return
	}
	respond(w, 200, items)
}
func (a *app) dismiss(w http.ResponseWriter, r *http.Request) {
	result, e := a.db.Exec("UPDATE candidates SET dismissed=1 WHERE id=? AND dismissed=0", r.PathValue("id"))
	if e != nil {
		fail(w, 500, "忽略失败")
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		fail(w, 404, "该链接已处理")
		return
	}
	respond(w, 200, map[string]bool{"dismissed": true})
}
