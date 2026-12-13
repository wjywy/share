import { KindPicker } from './Resources'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { discovery } from './prompt'
import { Check, ClipboardCopy, FileJson, LoaderCircle, RefreshCw, Trash2, Upload } from 'lucide-react'
import {
  api,
  errorText,
  extract,
  methods,
  bases,
  type Kind,
  type Clip,
  type Status,
  type Platform,
} from './domain'
import { Hint, PlatformName, Sheet, External } from './shared'
import s from './App.module.css'
interface Preview {
  title?: string
  id: string
  existing?: string
  platform: Platform
  url: string
}
type SaveFn = (message: string, id?: string) => Promise<void>
type Props = {
  select: (kind: Kind, batch?: boolean) => void
  remote?: boolean
  batchMode?: boolean
  close: () => void
  done: SaveFn
  categories: string[]
  edit?: Clip
  candidate?: Clip
}

export function Importer({
  close,
  done,
  categories,
  edit,
  candidate,
  select,
  batchMode,
  remote,
}: Props) {
  const initial = edit || candidate
  const [method, setMethod] = useState(edit?.ai.method || '')
  const [basis, setBasis] = useState(edit?.ai.basis || '')
  const [detail, setDetail] = useState(edit?.ai.detail || '')
  const [input, setInput] = useState(initial?.url || '')
  const [title, setTitle] = useState<string | null>(initial?.title ?? null)
  const [subject, setSubject] = useState(initial?.subject || '')
  const [notes, setNotes] = useState(initial?.notes || '')
  const [category, setCategory] = useState(initial?.category || '')
  const [tags, setTags] = useState(initial?.tags?.join('，') || '')
  const [published, setPublished] = useState(initial?.published || '')
  const [likes, setLikes] = useState(initial?.likes?.toString() || '')
  const [views, setViews] = useState(initial?.views?.toString() || '')
  const [pending, setPending] = useState(false)
  const [batch, setBatch] = useState<unknown[] | null>(batchMode ? [] : null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [preview, setPreview] = useState<Preview | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [json, setJSON] = useState('')
  const [topic, setTopic] = useState('')
  const [copied, setCopied] = useState(false)
  const [fallback, setFallback] = useState('')
  const errorNotice = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (error) errorNotice.current?.scrollIntoView({ block: 'nearest' })
  }, [error])
  async function collect() {
    const instruction = discovery(topic, categories)
    try {
      await navigator.clipboard.writeText(instruction)
      setCopied(true)
    } catch {
      setFallback(instruction)
    }
  }
  const parsed = extract(input)
  const displayTitle = title ?? (parsed.title || preview?.title || '')
  useEffect(() => {
    if (!parsed.url || initial || batch !== null) return
    const controller = new AbortController()
    setPending(true)
    const t = setTimeout(() => {
      api<Preview>('preview', 'POST', { url: parsed.url }, controller.signal)
        .then((v) => {
          if (!controller.signal.aborted) setPreview(v)
        })
        .catch((e) => {
          if (!controller.signal.aborted) setError(errorText(e))
        })
        .finally(() => {
          if (!controller.signal.aborted) setPending(false)
        })
    }, 350)
    return () => {
      clearTimeout(t)
      controller.abort()
    }
  }, [parsed.url, initial, batch !== null])
  async function submit(e: FormEvent) {
    e.preventDefault()
    if (busy) return
    if (!batch && !parsed.url) {
      setError('请粘贴含有完整链接的分享文字')
      return
    }
    if (!batch && preview?.existing) {
      await done('作品已在库中，已为你打开', preview.id)
      return
    }
    if (!batch && !displayTitle.trim()) {
      setError('请填写一个简短的作品标题')
      return
    }
    setBusy(true)
    setError('')
    const item = {
      ai: { method, basis, detail: detail.trim() },
      url: parsed.url,
      title: displayTitle,
      notes,
      subject,
      category,
      tags: tags
        .split(/[,，、#\n]/)
        .map((t) => t.trim())
        .filter(Boolean),
      published,
      likes: likes ? Number(likes) : null,
      views: views ? Number(views) : null,
    }
    try {
      if (edit) {
        await api('clips/' + edit.id, 'PUT', item)
        await done('修改已保存')
        return
      }
      const list = batch || [item]
      const result = await api<{ count: number; id: string }>('clips', 'POST', list)
      const repeated = list.length - result.count
      await done(
        result.count
          ? '已收录 ' + result.count + ' 条作品' + (repeated ? '，跳过 ' + repeated + ' 条重复作品' : '')
          : '作品已在库中',
        list.length === 1 ? result.id : undefined,
      )
    } catch (e) {
      setError(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  const drop = async () => {
    if (!edit) return
    setBusy(true)
    try {
      await api('clips/' + edit.id, 'DELETE')
      await done('已删除收录')
    } catch (e) {
      setError(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  function parseBatch(raw: string) {
    const data = JSON.parse(raw.trim().replace(/^```(?:json)?|```$/gi, ''))
    if (
      !Array.isArray(data) ||
      data.length < 1 ||
      data.length > (remote ? 20 : 500) ||
      data.some((o) => typeof o?.url !== 'string' || typeof o.title !== 'string')
    )
      throw new Error('请按示例提供含 url 和 title 的数组，最多 ' + (remote ? 20 : 500) + ' 条')
    const missing = data.findIndex(
      (o) =>
        !methods.includes(o.ai?.method) ||
        !bases.includes(o.ai?.basis) ||
        typeof o.ai?.detail !== 'string' ||
        Array.from(o.ai.detail.trim()).length < 8,
    )
    if (missing !== -1)
      throw new Error(
        `第 ${missing + 1} 条缺少 AI 创作依据，请按示例填写 ai.method、ai.basis 和 ai.detail`,
      )
    setBatch(data)
    setError('')
  }
  function paste(raw: string) {
    setJSON(raw)
    setBatch([])
    setError('')
    if (!raw.trim()) return
    try {
      parseBatch(raw)
    } catch (e) {
      setError(e instanceof SyntaxError ? '请粘贴完整的 JSON 数组' : errorText(e))
    }
  }
  async function read(file: File) {
    setJSON('')
    setBatch([])
    try {
      if (file.size > 2 * 1024 * 1024) throw new Error('文件不能超过 2 MB')
      parseBatch(await file.text())
    } catch (e) {
      setError(e instanceof SyntaxError ? '无法解析 JSON 文件' : errorText(e))
    }
  }
  return (
    <Sheet title={edit ? '编辑收录' : candidate ? '核验 AI 作品' : '收录链接'} close={close}>
      <form className={s.sheetForm} onSubmit={submit}>
        <div className={s.sheetBody}>
          {!initial && (
            <KindPicker
              kind="video"
              importing
              batch={batch !== null}
              select={(k) => {
                if (k !== 'video') {
                  select(k)
                  return
                }
                setJSON('')
                setBatch(null)
                setError('')
              }}
              onBatch={() => {
                if (!batch) setBatch([])
                setError('')
              }}
            />
          )}
          {remote && (
            <Hint>提交的作品和创作依据将公开展示。当前浏览器可编辑和删除，请勿填写私密信息。</Hint>
          )}
          {batch !== null ? (
            <div className={s.formGrid}>
              <details className={s.more}>
                <summary>用联网 AI 搜集作品</summary>
                <div className={s.formGrid}>
                  <label>
                    搜集主题
                    <input
                      className={s.input}
                      value={topic}
                      maxLength={120}
                      placeholder="例如，用 AI 生成的城市漫游"
                      onChange={(e) => {
                        setTopic(e.target.value)
                        setCopied(false)
                        setFallback('')
                      }}
                    />
                  </label>
                  <button
                    type="button"
                    disabled={!topic.trim()}
                    className={s.secondary}
                    onClick={collect}
                  >
                    <ClipboardCopy size={16} />
                    {copied ? '已复制检索指令' : '复制检索指令'}
                  </button>
                  {fallback && (
                    <textarea
                      className={s.input}
                      readOnly
                      aria-label="检索指令"
                      value={fallback}
                      onFocus={(e) => e.target.select()}
                    />
                  )}
                  <Hint>把指令发给能联网的 Codex 或其他 AI，核对链接后将返回的 JSON 粘贴到下方。</Hint>
                </div>
              </details>
              <Hint>
                仅收录 AI 创作的作品。每条须包含链接、标题和 AI 创作依据，最多 {remote ? 20 : 500} 条。
              </Hint>
              <label>
                粘贴 JSON 数组
                <textarea
                  rows={5}
                  spellCheck={false}
                  placeholder="粘贴内容，或选择下方的 JSON 文件"
                  className={s.input}
                  value={json}
                  onChange={(e) => paste(e.target.value)}
                />
              </label>
              <label className={s.fileDrop}>
                <FileJson size={24} />
                {batch.length ? '已读取 ' + batch.length + ' 条，点击重新选择' : '选择 JSON 文件'}
                <input
                  type="file"
                  accept=".json,application/json"
                  onChange={(e) => {
                    const f = e.target.files?.[0]
                    if (f) void read(f)
                    e.target.value = ''
                  }}
                />
              </label>
              <a download className={s.textButton} href="./example.json">
                下载格式示例
              </a>
            </div>
          ) : (
            <div className={s.formGrid}>
              <div className={s.admission}>
                <strong>只收录 AI 创作的作品</strong>
                <p>
                  请核对 AI 是否生成了主要画面、代码动画或音乐。仅讲解 AI
                  工具、自动加字幕或调色的作品不收录。
                </p>
                {candidate && <External clip={candidate} />}
              </div>
              <label>
                作品链接
                <textarea
                  className={s.input}
                  required
                  disabled={!!initial}
                  rows={3}
                  placeholder="粘贴抖音、小红书、TikTok 或 X 的作品链接，也可以粘贴整段分享文案"
                  value={input}
                  maxLength={4096}
                  onChange={(e) => {
                    if (extract(e.target.value).url !== parsed.url) {
                      setBasis('')
                      setDetail('')
                      setMethod('')
                      setPreview(null)
                      setTitle(null)
                      setPending(false)
                    }
                    setInput(e.target.value)
                    setError('')
                  }}
                />
              </label>
              {input && !parsed.url && <Hint error>未识别到 http 或 https 链接</Hint>}
              {pending && <Hint>正在识别来源和公开标题…</Hint>}
              {preview && (
                <div className={s.statusLine}>
                  <PlatformName name={preview.platform} />
                  <span>
                    {preview.existing
                      ? '已收录 · ' + preview.existing
                      : preview.platform === '小红书'
                        ? '可能需要在 App 内登录'
                        : '已识别来源'}
                  </span>
                </div>
              )}
              {!preview?.existing && (
                <>
                  <label>
                    作品标题
                    <input
                      className={s.input}
                      required
                      value={displayTitle}
                      onChange={(e) => setTitle(e.target.value)}
                      maxLength={100}
                      placeholder="给这条灵感起个名字"
                    />
                  </label>
                  <div className={s.two}>
                    <label>
                      AI 创作方式
                      <select required value={method} onChange={(e) => setMethod(e.target.value)}>
                        <option value="">请选择</option>
                        {methods.map((m) => (
                          <option key={m}>{m}</option>
                        ))}
                      </select>
                    </label>
                    <label>
                      核验依据
                      <select required value={basis} onChange={(e) => setBasis(e.target.value)}>
                        <option value="">请选择</option>
                        {bases.map((v) => (
                          <option key={v}>{v}</option>
                        ))}
                      </select>
                    </label>
                  </div>
                  <label>
                    AI 生成了什么
                    <textarea
                      required
                      minLength={8}
                      maxLength={180}
                      rows={2}
                      className={s.input}
                      placeholder="例如，作者说明用可灵生成了全部海底镜头"
                      value={detail}
                      onChange={(e) => setDetail(e.target.value)}
                    />
                  </label>
                  <label>
                    题材
                    <select value={category} onChange={(e) => setCategory(e.target.value)}>
                      <option value="">自动识别</option>
                      {categories.map((c) => (
                        <option key={c}>{c}</option>
                      ))}
                    </select>
                  </label>
                  <label>
                    标签
                    <input
                      className={s.input}
                      value={tags}
                      onChange={(e) => setTags(e.target.value)}
                      maxLength={160}
                      placeholder="可选，用逗号分隔，如转场、生活常识"
                    />
                  </label>
                  <label>
                    画面描述（选填，公开）
                    <textarea
                      rows={2}
                      className={s.input}
                      value={subject}
                      maxLength={240}
                      onChange={(e) => setSubject(e.target.value)}
                      placeholder="例如，一只橘猫在厨房搅汤，小猫探头看着锅里"
                    />
                  </label>
                  <label>
                    观察笔记
                    <textarea
                      rows={4}
                      className={s.input}
                      value={notes}
                      maxLength={1500}
                      onChange={(e) => setNotes(e.target.value)}
                      placeholder="可选，记录开头、运镜、节奏等细节，提高分析准确性"
                    />
                  </label>
                  <details className={s.more}>
                    <summary>补充发布日期与热度数据</summary>
                    <div className={s.formGrid}>
                      <label>
                        发布日期
                        <input
                          className={s.input}
                          type="date"
                          value={published}
                          onChange={(e) => setPublished(e.target.value)}
                        />
                      </label>
                      <div className={s.two}>
                        <label>
                          点赞数
                          <input
                            className={s.input}
                            type="number"
                            min="0"
                            max="10000000000000"
                            placeholder="未知可留空"
                            value={likes}
                            onChange={(e) => setLikes(e.target.value)}
                          />
                        </label>
                        <label>
                          播放量
                          <input
                            className={s.input}
                            type="number"
                            min="0"
                            max="10000000000000"
                            placeholder="未知可留空"
                            value={views}
                            onChange={(e) => setViews(e.target.value)}
                          />
                        </label>
                      </div>
                    </div>
                  </details>
                  <Hint>优先使用原视频封面。取不到时，AI 会依据标题、画面描述和创作依据单独配图。</Hint>
                </>
              )}
            </div>
          )}
          {error && (
            <div ref={errorNotice}>
              <Hint error>{error}</Hint>
            </div>
          )}
          {edit && (
            <div className={s.row}>
              {deleting ? (
                <>
                  <span>确定移除这条记录及收藏吗？</span>
                  <button type="button" className={s.danger} onClick={drop}>
                    确认删除
                  </button>
                  <button className={s.textButton} type="button" onClick={() => setDeleting(false)}>
                    取消
                  </button>
                </>
              ) : (
                <button type="button" className={s.danger} onClick={() => setDeleting(true)}>
                  <Trash2 size={15} />
                  删除收录
                </button>
              )}
            </div>
          )}
        </div>
        <footer className={s.footer}>
          <button
            className={s.primary}
            type="submit"
            disabled={busy || batch?.length === 0 || (!batch && pending && !displayTitle)}
          >
            {busy ? (
              <LoaderCircle size={17} className={s.spin} />
            ) : batch ? (
              <Upload size={17} />
            ) : (
              <Check size={17} />
            )}
            {edit ? '保存修改' : batch ? '确认导入' : preview?.existing ? '打开已有作品' : '收录并仿写'}
          </button>
        </footer>
      </form>
    </Sheet>
  )
}
function Review({
  count,
  review,
  refresh,
}: {
  count: number
  review: (c: Clip) => void
  refresh: () => void
}) {
  const [items, setItems] = useState<Clip[] | null>(null)
  const [limit, setLimit] = useState(6)
  const [error, setError] = useState('')
  const [open, setOpen] = useState(false)
  useEffect(() => {
    if (!open) return
    const task = new AbortController()
    setError('')
    api<Clip[]>('candidates', 'GET', undefined, task.signal)
      .then((list) => {
        if (!task.signal.aborted) setItems(list)
      })
      .catch((e) => {
        if (!task.signal.aborted) setError(errorText(e))
      })
    return () => task.abort()
  }, [open, count])
  async function dismiss(c: Clip) {
    try {
      await api('candidates/' + c.id, 'DELETE')
      setItems((old) => old?.filter((item) => item.id !== c.id) || null)
      refresh()
    } catch (e) {
      setError(errorText(e))
    }
  }
  return (
    <details className={s.review} onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>待核验链接 · {count} 条</summary>
      <Hint>这些链接还没有进入作品库。请先前往原站核对制作依据，再决定是否收录。</Hint>
      {error && <Hint error>{error}</Hint>}
      {!items && !error && <Hint>正在读取…</Hint>}
      {items?.slice(0, limit).map((c) => (
        <div key={c.id} className={s.reviewRow}>
          <External clip={c}>{c.title} ↗</External>
          <div className={s.row}>
            <span className={s.meta}>
              {c.platform}
              {c.saved ? ' · 原收藏' : ''}
            </span>
            <div>
              {!c.saved && c.source !== '手动收录' && (
                <button className={s.textButton} onClick={() => void dismiss(c)}>
                  忽略
                </button>
              )}
              <button className={s.textButton} onClick={() => review(c)}>
                核验收录
              </button>
            </div>
          </div>
        </div>
      ))}
      {items && items.length > limit && (
        <button className={s.textButton} onClick={() => setLimit((n) => n + 6)}>
          查看更多
        </button>
      )}
    </details>
  )
}

export function Settings({
  close,
  reload,
  review,
}: {
  close: () => void
  reload: () => Promise<void>
  review: (c: Clip) => void
}) {
  const [state, set] = useState<Status | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const read = () =>
    api<Status>('status')
      .then(set)
      .catch((e) => setErr(errorText(e)))
  useEffect(() => {
    void read()
  }, [])
  useEffect(() => {
    if (state?.syncing) {
      const id = setInterval(() => {
        void api<Status>('status')
          .then((next) => {
            set(next)
            if (!next.syncing) void reload()
          })
          .catch((e) => setErr(errorText(e)))
      }, 3500)
      return () => clearInterval(id)
    }
  }, [state?.syncing])
  async function refresh() {
    setBusy(true)
    setErr('')
    try {
      await api('sync', 'POST', {})
      await Promise.all([read(), reload()])
    } catch (e) {
      setErr(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Sheet title="数据与模型" close={close}>
      <div className={s.sheetBody}>
        <div className={s.section}>
          <h3>关于灵感库</h3>
          <p>
            视频需由 AI
            生成主要画面、动画或音乐。依据来自作者声明、平台标识、制作记录或本人说明，详见仿写面板。点击作品可在原平台打开，部分链接需要登录或使用
            App。
          </p>
          <p>
            点赞和播放分别排序，只统计有对应数据的作品。不同平台口径和采集时间有差异，榜单仅覆盖当前库。部分
            TikTok 数据取自 Urlebird 公开页快照。
          </p>
          <p>
            应用封面优先展示官网首页快照，未能取得可用截图时展示标有「AI
            生成」的功能插画。官网可能更新，请以实际页面为准。视频使用原封面或按该作品资料生成的 AI
            配图，点击可前往原平台。
          </p>
        </div>
        {err && <Hint error>{err}</Hint>}
        {!state && !err && <Hint>正在读取状态…</Hint>}
        {state && (
          <>
            {state.pending > 0 && <Review count={state.pending} review={review} refresh={read} />}
            <div className={s.section}>
              <h3>{state.cloud ? 'DeepSeek 服务' : '本机模型'}</h3>
              {[
                [state.textModel, state.textReady, '文字'],
                ...(!state.remote ? [[state.visionModel, state.visionReady, '画面']] : []),
              ].map(([model, ready, label]) => (
                <div key={String(label)} className={s.statusLine}>
                  <span>
                    {label} · {model}
                  </span>
                  <span data-live={ready}>
                    {ready ? (state.cloud && label === '文字' ? '已配置' : '已就绪') : '未连接'}
                  </span>
                </div>
              ))}
              <p>
                {state.cloud
                  ? 'DeepSeek 根据公开作品资料分析手法，生成分镜时接收你填写的选题。个人笔记不会发送。'
                  : '文字分析使用创作依据、标题、标签和笔记，未连接时仍可使用基础方案。'}
                {!state.remote && '本地视频只在浏览器采样，画面交给本机 Ollama 分析。'}
              </p>
            </div>
            <div className={s.section}>
              <h3>每日检索</h3>
              <p>
                {state.dailyAt === 'off'
                  ? '定时检索已关闭'
                  : '北京时间每天 ' + state.dailyAt + ' 检索一次'}
                {state.syncing ? ' · 正在检索' : ''}
              </p>
              {state.sources
                .filter((src) => !state.cloud || src.ready)
                .map((src) => (
                  <div key={src.name}>
                    <div className={s.statusLine}>
                      <span>{src.name}</span>
                      <span data-live={src.ready}>{src.ready ? '已配置' : '未配置'}</span>
                    </div>
                    {src.last && (
                      <Hint>
                        {new Date(src.last).toLocaleString()} · {src.result}
                      </Hint>
                    )}
                  </div>
                ))}
              <p>检索范围取决于公开索引和已授权的数据源。只有符合创作要求的视频才会发布。 </p>
              {!state.remote && state.sources.some((src) => src.ready) && (
                <button className={s.secondary} onClick={refresh} disabled={busy || state.syncing}>
                  <RefreshCw size={15} className={busy ? s.spin : ''} />
                  {busy || state.syncing ? '正在同步' : '立即同步'}
                </button>
              )}
            </div>
          </>
        )}
      </div>
    </Sheet>
  )
}
