import { useEffect, useRef, useState } from 'react'
import {
  ArrowUpRight,
  Check,
  ChevronDown,
  ClipboardCopy,
  Download,
  FileCode2,
  FileVideo,
  Film,
  LoaderCircle,
  RotateCcw,
  Sparkles,
  X,
} from 'lucide-react'
import { api, errorText, type Clip, type Recipe, type Storyboard } from './domain'
import { baseline, download, prompt, type Brief } from './prompt'
import { Cover, External, Hint, PlatformName, Sheet } from './shared'
import { sample } from './sampler'
import s from './App.module.css'

export function Studio({
  clip: c,
  close,
  remote,
  cloud,
}: {
  clip: Clip
  close: () => void
  remote?: boolean
  cloud?: boolean
}) {
  const [recipe, setRecipe] = useState<Recipe | null>(null)
  const [busy, setBusy] = useState('正在分析作品资料')
  const [err, setErr] = useState('')
  const [authorized, setAuth] = useState(false)
  const [remember, setRemember] = useState(false)
  const [saved, setSaved] = useState(false)
  const touched = useRef(false)
  const [brief, setBrief] = useState<Brief>({
    topic: c.idea,
    duration: 30,
    format: '9:16 竖屏',
    engine: 'Codex',
  })
  const [modified, setModified] = useState<string | null>(null)
  const [plan, setPlan] = useState<Storyboard | null>(null)
  const [planEdited, setPlanEdited] = useState(false)
  const [writing, setWriting] = useState(false)
  const [planError, setPlanError] = useState('')
  const draftRequest = useRef<AbortController | null>(null)
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState(false)
  const controller = useRef<AbortController | null>(null)
  const editor = useRef<HTMLTextAreaElement>(null)
  const time = useRef(0)
  const generated = prompt(c, recipe, brief, plan)
  const content = modified ?? generated
  function cancelPlan(clear = true) {
    draftRequest.current?.abort()
    setWriting(false)
    setPlanError('')
    if (clear) {
      setPlan(null)
      setPlanEdited(false)
    }
  }
  async function writePlan() {
    const task = new AbortController()
    draftRequest.current = task
    setWriting(true)
    setPlanError('')
    try {
      const { topic, duration, format } = brief
      const data = await api<Storyboard>(
        'clips/' + c.id + '/storyboard',
        'POST',
        { topic: topic.trim(), duration, format, reference: recipe },
        task.signal,
      )
      if (task.signal.aborted) return
      setPlan(data)
      setPlanEdited(false)
    } catch (e) {
      if (!task.signal.aborted) setPlanError(errorText(e) + '，原提示词已保留')
    } finally {
      if (!task.signal.aborted) setWriting(false)
    }
  }
  const analyze = async (file?: File) => {
    cancelPlan(false)
    controller.current?.abort()
    const task = new AbortController()
    controller.current = task
    setErr('')
    setBusy(file ? '正在本机提取 6 张画面' : '正在分析作品资料')
    try {
      const body = file ? { ...(await sample(file, task.signal)), remember } : {}
      task.signal.throwIfAborted()
      if (file) setBusy('本机视觉模型正在分析构图和动作')
      const result = await api<Recipe>('clips/' + c.id + '/analyze', 'POST', body, task.signal)
      if (task.signal.aborted) return
      setPlan(null)
      setPlanEdited(false)
      setRecipe(result)
      if (!file || result.remembered) setSaved(!!result.remembered)
      if (!c.idea && !touched.current) setBrief((b) => (b.topic ? b : { ...b, topic: result.idea }))
    } catch (e) {
      if (!task.signal.aborted)
        setErr(errorText(e) + (file ? '，已保留当前方案' : '，可继续使用基础方案'))
    } finally {
      if (!task.signal.aborted) setBusy('')
    }
  }
  useEffect(() => {
    void analyze()
    return () => {
      controller.current?.abort()
      draftRequest.current?.abort()
      window.clearTimeout(time.current)
    }
  }, [c.id])
  useEffect(() => {
    setCopied(false)
    setCopyError(false)
  }, [content])
  async function forget() {
    cancelPlan()
    try {
      await api('clips/' + c.id + '/visual', 'DELETE')
      setRecipe(null)
      setSaved(false)
      setRemember(false)
      await analyze()
    } catch (e) {
      setErr(errorText(e))
    }
  }
  function change(data: Partial<Brief>) {
    if (
      (modified !== null || (planEdited && data.engine === undefined)) &&
      !window.confirm('修改参数会重新生成提示词，覆盖手动编辑的内容。继续吗？')
    )
      return
    if (data.topic !== undefined) touched.current = true
    if (data.engine === undefined) cancelPlan()
    setModified(null)
    setBrief({ ...brief, ...data })
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(content)
      setCopied(true)
      window.clearTimeout(time.current)
      time.current = window.setTimeout(() => setCopied(false), 2400)
    } catch {
      editor.current?.focus()
      editor.current?.select()
      setCopyError(true)
    }
  }
  return (
    <Sheet title="一键仿写" close={close} wide>
      <div className={s.sheetBody}>
        <div className={s.reference}>
          <Cover clip={c} />
          <div>
            <strong>{c.title}</strong>
            <div className={s.sourceRow}>
              <PlatformName name={c.platform} />
              <External clip={c} />
            </div>
          </div>
        </div>
        <div className={s.evidence}>
          <strong>{c.ai.method}</strong>
          <span>
            {c.evidenceUrl ? (
              <a href={c.evidenceUrl} rel="noopener noreferrer" target="_blank">
                {c.ai.basis} <ArrowUpRight size={14} />
              </a>
            ) : (
              c.ai.basis
            )}
          </span>
          <p>{c.ai.detail}</p>
          {c.subject && <p>{c.subject}</p>}
        </div>
        {c.platform === '小红书' && <Hint>小红书分享链接可能需在 App 内登录后查看。</Hint>}
        <div className={s.recipe}>
          <div className={s.row}>
            <strong>
              <Sparkles size={16} /> 创作手法
            </strong>
            <span className={s.meta} role="status">
              {busy ? (
                <>
                  <LoaderCircle size={14} className={s.spin} />
                  {busy}
                </>
              ) : recipe?.frames ? (
                recipe.frames + ' 帧 · 视觉分析'
              ) : recipe ? (
                '作品资料 · AI 推演'
              ) : (
                '基础方案'
              )}
            </span>
          </div>
          <p>
            {recipe?.frames ? (
              <>
                <b>画面观察</b>　{recipe.visual}
              </>
            ) : (
              baseline(c)
            )}
          </p>
          {err && (
            <Hint error>
              {err}{' '}
              <button className={s.textButton} onClick={() => analyze()}>
                重新分析资料
              </button>
            </Hint>
          )}
          {recipe && (
            <details>
              <summary>
                {recipe.frames ? '查看创作建议' : '查看 AI 拆解'}
                <ChevronDown size={15} />
              </summary>
              <dl>
                {[
                  ['开场', recipe.hook],
                  ['画面', recipe.frames ? '' : recipe.visual],
                  ['节奏', recipe.edit],
                  ['声音', recipe.sound],
                ].map(
                  ([key, v]) =>
                    v && (
                      <div key={key}>
                        <dt>{key}</dt>
                        <dd>{v}</dd>
                      </div>
                    ),
                )}
              </dl>
              <Hint>{c.tags.join(' · ')}</Hint>
              <Hint>
                {recipe.model} ·{' '}
                {recipe.frames
                  ? '仅分析采样静帧，声音和剪辑为创作建议。'
                  : '基于创作依据、标题、标签与笔记推演，未读取原视频。'}
              </Hint>
            </details>
          )}
          {saved && (
            <div className={s.row}>
              <span className={s.meta}>
                {recipe?.remembered ? '已记住这次拆解' : '已保留上一次拆解'}
              </span>
              <button className={s.textButton} disabled={!!busy} onClick={forget}>
                清除记录
              </button>
            </div>
          )}
        </div>
        {cloud && <Hint>DeepSeek 根据作品资料推演。生成分镜时会发送新选题，请勿填写私密信息。</Hint>}
        {!remote && (
          <details className={s.frameInput}>
            <summary>
              <FileVideo size={17} />
              分析本地视频
              <ChevronDown size={15} />
            </summary>
            <Hint>只将 6 张采样帧发送给本机 Ollama，不保存原片和画面。视频内的声音不会被读取。</Hint>
            <label className={s.checkbox}>
              <input type="checkbox" checked={authorized} onChange={(e) => setAuth(e.target.checked)} />
              我有权分析该素材
            </label>
            <label className={s.checkbox}>
              <input
                type="checkbox"
                checked={remember}
                onChange={(e) => setRemember(e.target.checked)}
              />
              记住这次拆解，仅保存文字{saved ? '（替换旧记录）' : ''}
            </label>
            <label className={s.upload} data-disabled={!authorized}>
              选择视频并分析
              <input
                type="file"
                accept="video/*"
                disabled={!authorized}
                onChange={(e) => {
                  const file = e.target.files?.[0]
                  if (file) void analyze(file)
                  e.target.value = ''
                }}
              />
            </label>
            {busy && (
              <button
                className={s.textButton}
                onClick={() => {
                  controller.current?.abort()
                  setBusy('')
                }}
              >
                <X size={14} />
                停止分析
              </button>
            )}
          </details>
        )}
        <div className={s.row}>
          <label htmlFor="topic">新选题</label>
          {recipe?.idea && recipe.idea !== brief.topic && (
            <button className={s.textButton} onClick={() => change({ topic: recipe.idea })}>
              换个选题
            </button>
          )}
        </div>
        <input
          id="topic"
          className={s.input}
          value={brief.topic}
          maxLength={100}
          placeholder="输入你想创作的新主题，留空自动构思"
          onChange={(e) => change({ topic: e.target.value })}
        />
        <div className={s.parameters}>
          <label>
            使用工具
            <select value={brief.engine} onChange={(e) => change({ engine: e.target.value })}>
              <option>Codex</option>
              <option>通用 AI</option>
            </select>
          </label>
          <label>
            时长
            <select
              value={brief.duration}
              onChange={(e) => change({ duration: Number(e.target.value) })}
            >
              {[15, 30, 45, 60, 90].map((n) => (
                <option value={n} key={n}>
                  {n} 秒
                </option>
              ))}
            </select>
          </label>
          <label>
            画幅
            <select value={brief.format} onChange={(e) => change({ format: e.target.value })}>
              <option>9:16 竖屏</option>
              <option>16:9 横屏</option>
              <option>1:1 方形</option>
            </select>
          </label>
        </div>
        <div className={s.row}>
          <label htmlFor="prompt">创作提示词</label>
          {modified !== null ? (
            <button className={s.textButton} onClick={() => setModified(null)}>
              <RotateCcw size={14} />
              恢复生成内容
            </button>
          ) : writing ? (
            <button className={s.textButton} onClick={() => cancelPlan()}>
              <LoaderCircle size={15} className={s.spin} /> 正在写分镜 · 停止
            </button>
          ) : plan ? (
            <button className={s.textButton} onClick={() => cancelPlan()}>
              <RotateCcw size={14} /> 移除分镜
            </button>
          ) : (
            <button
              className={s.textButton}
              disabled={!!busy || !brief.topic.trim()}
              onClick={writePlan}
            >
              <Film size={15} /> 按选题生成分镜
            </button>
          )}
        </div>
        {planError && <Hint error>{planError}</Hint>}
        {plan && modified === null && (
          <section className={s.storyboard} aria-label="分镜草案">
            <strong role="status">已写入提示词 · {plan.shots.length} 镜 · 可逐镜修改</strong>
            <ol>
              {plan.shots.map((shot, index) => (
                <li key={shot.start}>
                  <span>
                    {shot.start}–{shot.end} 秒
                  </span>
                  <textarea
                    aria-label={`第 ${index + 1} 镜`}
                    rows={2}
                    maxLength={300}
                    placeholder="输入本镜画面与声音"
                    value={shot.action}
                    onChange={(e) => {
                      const action = e.target.value
                      setPlanEdited(true)
                      setPlan({
                        ...plan,
                        shots: plan.shots.map((item, i) => (i === index ? { ...item, action } : item)),
                      })
                    }}
                  />
                </li>
              ))}
            </ol>
            <small>{plan.model} 生成的草案，使用前请核对事实和动作。</small>
          </section>
        )}
        <textarea
          ref={editor}
          id="prompt"
          className={s.prompt}
          value={content}
          onChange={(e) => {
            touched.current = true
            cancelPlan(false)
            setModified(e.target.value)
          }}
        />
        {modified !== null && <Hint>已保留手动编辑。要应用最新分析，请点「恢复生成内容」。</Hint>}
        {copyError && <Hint error>浏览器没有授予剪贴板权限，已选中文本，请手动复制。</Hint>}
        <Hint>
          可编辑 · {content.length} 字。粘贴到 {brief.engine} 即可使用。也可将 SKILL.md 放进项目的
          .agents/skills/framepick-director/ 目录复用。
        </Hint>
        <Hint>
          {[
            c.source,
            c.published,
            c.metricSource && (c.likes != null || c.views != null) ? c.metricSource : '',
          ]
            .filter(Boolean)
            .join(' · ')}
          。
          {c.coverKind === 'original'
            ? '封面来自原视频。'
            : c.coverVersion
              ? 'AI 配图根据作品资料生成。'
              : ''}
          作品在原平台播放。
        </Hint>
      </div>
      <footer className={s.footer}>
        <button
          className={s.smallAction}
          disabled={!content.trim()}
          aria-label="下载提示词文本"
          title="下载 TXT"
          onClick={() => download(content, false)}
        >
          <Download size={18} />
        </button>
        <button
          className={s.secondary}
          disabled={!content.trim()}
          onClick={() => download(content, true)}
        >
          <FileCode2 size={17} />
          SKILL.md
        </button>
        <button className={s.primary} disabled={!content.trim()} onClick={copy}>
          {copied ? (
            <>
              <Check size={17} />
              已复制
            </>
          ) : (
            <>
              <ClipboardCopy size={17} />
              复制提示词
            </>
          )}
        </button>
      </footer>
    </Sheet>
  )
}
