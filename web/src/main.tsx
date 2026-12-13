import { useCallback, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  ArrowDownWideNarrow,
  ArrowUpRight,
  Bookmark,
  Check,
  ChevronDown,
  CircleHelp,
  Compass,
  Eye,
  FolderOpen,
  Heart,
  Info,
  LayoutGrid,
  List,
  LoaderCircle,
  Pencil,
  Plus,
  Search,
  SearchX,
  SlidersHorizontal,
  Sparkles,
  X,
} from 'lucide-react'
import {
  api,
  errorText,
  filterClips,
  readFilter,
  storeFilter,
  toggleTag,
  type Kind,
  type Resource,
  initial,
  methods,
  numberText,
  orders,
  platforms,
  scope,
  tabs,
  type Clip,
  type Filter,
  type Library,
  type Tab,
  type Platform,
} from './domain'
import { Cover, External, Mark, PlatformName } from './shared'
import { KindPicker, ResourceCard, ResourceDetail, ResourceForm } from './Resources'
import { Studio } from './Studio'
import { Importer, Settings } from './Manage'
import s from './App.module.css'

type Panel =
  | { kind: 'studio'; clip: Clip }
  | { kind: 'import'; clip?: Clip; candidate?: Clip; mode?: Kind; batch?: boolean; resource?: Resource }
  | { kind: 'resource'; item: Resource }
  | { kind: 'settings' }
type Change = (v: Partial<Filter>) => void
const navIcons = [Compass, Bookmark, FolderOpen]
function Tools({
  f,
  change,
  data,
  list,
  setList,
}: {
  f: Filter
  change: Change
  data: Clip[]
  list: boolean
  setList: (b: boolean) => void
}) {
  const [open, set] = useState('')
  const bar = useRef<HTMLDivElement>(null)
  const btn = useRef<HTMLButtonElement | null>(null)
  useEffect(() => {
    if (!open) return
    function outside(e: Event) {
      if (!bar.current?.contains(e.target as Node)) set('')
    }
    function escape(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        set('')
        btn.current?.focus()
      }
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])
  const menu = (key: string) => ({
    'aria-expanded': open === key,
    onClick: (e: React.MouseEvent<HTMLButtonElement>) => {
      btn.current = e.currentTarget
      set(open === key ? '' : key)
    },
  })
  function toggle(p: Platform) {
    change({
      platforms: f.platforms.includes(p) ? f.platforms.filter((v) => v !== p) : [...f.platforms, p],
    })
  }
  const count = Number(!!f.days) + Number(!!f.method) + f.tags.length
  const tags = [...new Set([...data.flatMap((c) => c.tags), ...f.tags])]
  const related = new Set(
    data
      .filter(
        (c) =>
          f.tags.every((t) => c.tags.includes(t)) &&
          (!f.method || f.method === c.ai.method) &&
          (f.category === '全部' || f.category === c.category),
      )
      .flatMap((c) => c.tags),
  )
  return (
    <div className={s.tools} ref={bar}>
      <div className={s.anchor}>
        <button className={s.tool} {...menu('platform')} data-set={!!f.platforms.length}>
          {!f.platforms.length
            ? '全部平台'
            : f.platforms.length === 1
              ? f.platforms[0]
              : f.platforms.length + ' 个平台'}{' '}
          <ChevronDown size={15} />
        </button>
        {open === 'platform' && (
          <div className={s.popover}>
            <button onClick={() => change({ platforms: [] })}>
              全部平台
              <Mark active={!f.platforms.length} />
            </button>
            {platforms.map((p) => (
              <button key={p} aria-pressed={f.platforms.includes(p)} onClick={() => toggle(p)}>
                <PlatformName name={p} />
                <Mark active={f.platforms.includes(p)} />
              </button>
            ))}
          </div>
        )}
      </div>
      <div className={s.anchor}>
        <button className={s.tool} {...menu('filter')} data-set={!!count}>
          <SlidersHorizontal size={16} />
          筛选{count > 0 && <span className={s.count}>{count}</span>}
        </button>
        {open === 'filter' && (
          <div className={s.filters}>
            <div className={s.row}>
              <strong>AI 创作方式</strong>
              <button className={s.textButton} onClick={() => change({ tags: [], days: 0, method: '' })}>
                重置
              </button>
            </div>
            <div className={s.chips}>
              {methods.map((m) => (
                <button
                  key={m}
                  aria-pressed={f.method === m}
                  onClick={() => change({ method: f.method === m ? '' : m })}
                >
                  {m}
                </button>
              ))}
            </div>
            <strong>发布时间</strong>
            <div className={s.chips}>
              {[0, 7, 30, 90].map((n) => (
                <button key={n} aria-pressed={n === f.days} onClick={() => change({ days: n })}>
                  {n ? '近 ' + n + ' 天' : '不限'}
                </button>
              ))}
            </div>
            <strong>创作标签</strong> <small>同时匹配所选标签</small>
            <div className={s.chips}>
              {tags.map((t) => (
                <button
                  key={t}
                  aria-pressed={f.tags.includes(t)}
                  disabled={!related.has(t) && !f.tags.includes(t)}
                  onClick={() => change({ tags: toggleTag(f, t) })}
                >
                  {t}
                </button>
              ))}
            </div>
            <button className={s.primary} onClick={() => set('')}>
              完成
            </button>
          </div>
        )}
      </div>
      <div className={s.anchor}>
        <button className={s.tool} {...menu('order')} data-set={f.order !== orders[0]}>
          <ArrowDownWideNarrow size={17} />
          {f.order}
          <ChevronDown size={15} />
        </button>
        {open === 'order' && (
          <div className={s.popover}>
            {orders.map((o) => (
              <button
                key={o}
                aria-pressed={f.order === o}
                onClick={() => {
                  change({ order: o })
                  set('')
                }}
              >
                {o}
                <Mark active={f.order === o} />
              </button>
            ))}
            <small>仅排列有对应数据的作品</small>
          </div>
        )}
      </div>
      <div className={s.views}>
        <button aria-label="网格视图" aria-pressed={!list} onClick={() => setList(false)}>
          <LayoutGrid size={17} />
        </button>
        <button aria-label="列表视图" aria-pressed={list} onClick={() => setList(true)}>
          <List size={19} />
        </button>
      </div>
    </div>
  )
}
function Card({
  c,
  show,
  save,
  tag,
  filter,
}: {
  c: Clip
  show: (p: Panel) => void
  save: () => void
  tag: (v: string) => void
  filter: Filter
}) {
  const views = filter.order === '播放最多' || c.likes == null
  const value = views ? c.views : c.likes
  const Metric = views ? Eye : Heart
  const characters = Array.from(c.title)
  const label = (views ? '播放量' : '点赞数') + ' ' + value?.toLocaleString() + ' · ' + c.metricSource
  return (
    <article className={s.card}>
      <div className={s.cover}>
        <External clip={c} className={s.imageLink}>
          <Cover clip={c} />
          <span className={s.badge}>
            <PlatformName name={c.platform} />
          </span>
          {filter.order === '最新发布' && c.published ? (
            <span className={s.metric}>{c.published}</span>
          ) : (
            value != null && (
              <span className={s.metric} title={label} aria-label={label}>
                <Metric size={14} />
                {numberText(value)}
              </span>
            )
          )}
          <span className={s.leave}>
            查看原作
            <ArrowUpRight size={15} />
          </span>
        </External>
        <button
          aria-pressed={!!c.saved}
          className={s.save}
          aria-label={(c.saved ? '取消收藏' : '收藏') + '「' + c.title + '」'}
          title={c.saved ? '取消收藏' : '收藏'}
          onClick={save}
        >
          <Bookmark size={17} fill={c.saved ? 'currentColor' : 'none'} />
        </button>
      </div>
      <div className={s.caption}>
        <div className={s.titleLine}>
          <h2>
            <External clip={c}>
              {characters.slice(0, -1).join('')}
              <span className={s.last}>
                {characters.at(-1)}
                <ArrowUpRight size={15} />
              </span>
            </External>
          </h2>
          {c.mine && (
            <button
              type="button"
              className={s.edit}
              onClick={() => show({ kind: 'import', clip: c })}
              aria-label="编辑收录"
            >
              <Pencil size={15} />
            </button>
          )}
        </div>
        <div className={s.cardBottom}>
          <div className={s.tagRow}>
            {[
              ...new Set([
                c.category,
                ...c.tags.filter(
                  (t) =>
                    !filter.tags.includes(t) &&
                    !(t === 'Vibe Coding' && /vibe/i.test(filter.q)) &&
                    t.replace(/[^\x00-\x7f]/g, 'xx').length <= 13,
                ),
              ]),
            ]
              .slice(0, 2)
              .map((v, i) => (
                <button
                  key={v}
                  aria-pressed={i === 0 ? filter.category === v : filter.tags.includes(v)}
                  onClick={() => tag(v)}
                >
                  {v}
                </button>
              ))}
          </div>
          <button className={s.remix} onClick={() => show({ kind: 'studio', clip: c })}>
            <Sparkles size={15} />
            一键仿写
          </button>
        </div>
      </div>
    </article>
  )
}
function App() {
  const [library, setLibrary] = useState<Library | null>(null)
  const [tab, setTab] = useState<Tab>(tabs[0])
  const [f, setFilter] = useState<Filter>(readFilter)
  useEffect(() => {
    storeFilter(f)
  }, [f])
  const [panel, setPanel] = useState<Panel | null>(null)
  const [list, setList] = useState(() => localStorage.getItem('view') === 'list')
  const [toast, setToast] = useState('')
  const [error, setError] = useState('')
  const [limit, setLimit] = useState(24)
  const [revision, setRevision] = useState(0)
  const timer = useRef(0)
  const input = useRef<HTMLInputElement>(null)
  const pending = useRef(new Set<string>())
  const categoryBar = useRef<HTMLDivElement>(null)
  function notice(message: string) {
    window.clearTimeout(timer.current)
    setToast(message)
    timer.current = window.setTimeout(() => setToast(''), 2600)
  }
  const refresh = useCallback(async () => {
    setError('')
    const data = await api<Library>('library')
    setLibrary(data)
    return data
  }, [])
  useEffect(() => {
    refresh().catch((e) => setError(errorText(e)))
  }, [refresh, revision])
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (panel) return
      if (
        ((e.key === '/' && !(e.target instanceof HTMLInputElement)) ||
          ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k')) &&
        !e.isComposing
      ) {
        e.preventDefault()
        input.current?.focus()
        input.current?.select()
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [panel])
  const waiting =
    (library?.autoCovers &&
      f.kind === 'app' &&
      library.resources.some((x) => x.kind === 'app' && !x.coverKind)) ||
    (library?.videoCovers && f.kind === 'video' && library.clips.some((x) => !x.coverKind))
  useEffect(() => {
    if (!waiting) return
    const controller = new AbortController()
    let tries = 0
    const timer = window.setInterval(async () => {
      if (document.hidden) return
      if (++tries >= 12) window.clearInterval(timer)
      try {
        const { resources, clips } = await api<Library>('library', 'GET', undefined, controller.signal)
        const merge = (x: Resource) => {
          if (x.coverKind || x.kind !== 'app') return x
          const update = resources.find(
            (v) => v.id === x.id && v.url === x.url && v.description === x.description,
          )
          return update?.coverKind
            ? { ...x, coverKind: update.coverKind, coverVersion: update.coverVersion }
            : x
        }
        const mergeClip = (x: Clip) => {
          if (x.coverKind) return x
          const update = clips.find(
            (v) =>
              v.id === x.id &&
              v.title === x.title &&
              v.subject === x.subject &&
              v.ai.detail === x.ai.detail,
          )
          return update?.coverKind
            ? { ...x, coverKind: update.coverKind, coverVersion: update.coverVersion }
            : x
        }
        setLibrary((prev) =>
          prev
            ? { ...prev, resources: prev.resources.map(merge), clips: prev.clips.map(mergeClip) }
            : prev,
        )
        setPanel((prev) =>
          prev?.kind === 'resource'
            ? { ...prev, item: merge(prev.item) }
            : prev?.kind === 'studio' && !prev.clip.coverKind
              ? { ...prev, clip: mergeClip(prev.clip) }
              : prev,
        )
      } catch {
        /* a failed background check can wait for the next interval */
      }
    }, 10000)
    return () => {
      controller.abort()
      window.clearInterval(timer)
    }
  }, [waiting, f.kind, library?.resources.length, library?.clips.length])
  const change: Change = (v) => {
    setFilter((prev) => ({ ...prev, ...v }))
    setLimit(24)
  }
  const reset = () => {
    change({ ...initial, kind: f.kind })
    categoryBar.current?.scrollTo({ left: 0 })
  }
  const navigate = (v: Tab) => {
    reset()
    setTab(v)
    window.scrollTo({ top: 0 })
  }
  const done = async (message: string, id?: string) => {
    const data = await refresh()
    const entry = data.clips.find((c) => c.id === id)
    if (panel?.kind === 'import' && !panel.clip) {
      navigate(entry?.mine || !entry ? tabs[2] : tabs[0])
      change({ ...initial })
    }
    setPanel(entry ? { kind: 'studio', clip: entry } : null)
    if (!entry) notice(message)
  }
  const save = async (c: Clip) => {
    if (pending.current.has(c.id)) return
    pending.current.add(c.id)
    try {
      const response = await api<{ saved: number }>('clips/' + c.id + '/saved', 'PUT', {
        saved: !c.saved,
      })
      setLibrary(
        (prev) =>
          prev && {
            ...prev,
            clips: prev.clips.map((i) => (i.id === c.id ? { ...i, saved: response.saved } : i)),
          },
      )
      notice(response.saved ? '已加入我的收藏' : '已取消收藏')
    } catch (e) {
      notice(errorText(e))
    } finally {
      pending.current.delete(c.id)
    }
  }
  const switchKind = (kind: Kind) => {
    change({ ...initial, kind })
    categoryBar.current?.scrollTo({ left: 0 })
  }
  const selectImport = (mode: Kind, batch = false) => setPanel({ kind: 'import', mode, batch })
  const resourceDone = async (message: string, kind: Kind, mine: boolean) => {
    await refresh()
    setPanel(null)
    navigate(mine ? tabs[2] : tabs[0])
    switchKind(kind)
    notice(message)
  }
  const toggleMark = async (item: Resource) => {
    if (pending.current.has(item.id)) return
    pending.current.add(item.id)
    try {
      const { saved } = await api<{ saved: number }>('resources/' + item.id + '/saved', 'PUT', {
        saved: !item.saved,
      })
      setLibrary(
        (prev) =>
          prev && {
            ...prev,
            resources: prev.resources.map((v) => (v.id === item.id ? { ...v, saved } : v)),
          },
      )
      notice(saved ? '已加入我的收藏' : '已取消收藏')
    } catch (e) {
      notice(errorText(e))
    } finally {
      pending.current.delete(item.id)
    }
  }
  const videos = f.kind === 'video'
  const resourceList = (library?.resources || []).filter(
    (v) => v.kind === f.kind && (tab === tabs[0] || (tab === tabs[1] ? v.saved : v.mine)),
  )
  if (tab === tabs[1]) resourceList.sort((a, b) => (b.saved || 0) - (a.saved || 0))
  const words = f.q.toLowerCase().trim().split(/\s+/)
  const shown = resourceList.filter(
    (x) =>
      (f.category === '全部' || x.category === f.category) &&
      f.tags.every((t) => x.tags.includes(t)) &&
      words.every((t) =>
        [x.title, x.url, x.category, x.description, ...x.tags, x.body]
          .join(' ')
          .toLowerCase()
          .includes(t),
      ),
  )
  const data = scope(library?.clips || [], tab)
  const categories = videos
    ? (library?.categories || []).filter((v) => data.some((c) => c.category === v))
    : ((f.kind === 'app' ? library?.appCategories : library?.contentCategories) || []).filter((v) =>
        resourceList.some((x) => x.category === v),
      )
  const result = filterClips(data, f)
  const size = videos ? result.length : shown.length
  const filtered = !!(
    f.tags.length ||
    f.method ||
    f.platforms.length ||
    f.q ||
    f.days ||
    f.order !== initial.order ||
    f.category !== initial.category
  )
  const nav = tabs.map((v, i) => {
    const I = navIcons[i]
    return (
      <button key={v} aria-current={tab === v ? 'page' : undefined} onClick={() => navigate(v)}>
        <I size={17} />
        {v}
      </button>
    )
  })
  const selected: [string, Partial<Filter>][] = []
  if (f.method) selected.push([f.method, { method: '' }])
  f.tags.forEach((t) => selected.push([t, { tags: toggleTag(f, t) }]))
  if (f.days) selected.push(['近 ' + f.days + ' 天', { days: 0 }])
  f.platforms.forEach((p) => selected.push([p, { platforms: f.platforms.filter((x) => x !== p) }]))
  const cardProps = (c: Clip) => ({
    c,
    filter: f,
    show: setPanel,
    save: () => void save(c),
    tag: (v: string) => {
      if (v === c.category) change({ category: v === f.category ? '全部' : v })
      else change({ tags: toggleTag(f, v) })
      window.scrollTo({ top: 0 })
    },
  })
  const add = () => selectImport(f.kind)
  const close = () => setPanel(null)
  return (
    <>
      <a href="#main" className={s.skip}>
        跳到作品列表
      </a>
      <header className={s.header}>
        <div className={s.bar}>
          <a className={s.logo} href="./" aria-label="Framepick 首页">
            <img alt="" width="37" height="37" src="./mark.svg" />
            <span lang="en">Framepick</span>
          </a>
          <nav className={s.nav}>{nav}</nav>
          <div className={s.search}>
            <Search size={18} />
            <input
              ref={input}
              type="text"
              aria-label="搜索灵感"
              placeholder={
                videos
                  ? '搜索视频、工具或标签'
                  : f.kind === 'app'
                    ? '搜索应用、用途或标签'
                    : '搜索分享、正文或标签'
              }
              value={f.q}
              onKeyDown={(e) => {
                if (e.key === 'Escape') change({ q: '' })
              }}
              onChange={(e) => change({ q: e.target.value })}
            />
            {f.q ? (
              <button aria-label="清空搜索" onClick={() => change({ q: '' })}>
                <X size={16} />
              </button>
            ) : (
              <kbd>/</kbd>
            )}
          </div>
          <button className={s.add} onClick={add}>
            <Plus size={18} />
            <span>收录链接</span>
          </button>
          <button
            aria-label="数据与模型"
            title="数据与模型"
            className={s.help}
            onClick={() => setPanel({ kind: 'settings' })}
          >
            <CircleHelp size={21} />
          </button>
        </div>
      </header>
      <main id="main" className={s.main}>
        <div className={s.topline}>
          <div className={s.heading}>
            <h1 className={s.srOnly}>{tab === tabs[0] ? 'AI 灵感广场' : tab}</h1>
            <KindPicker kind={f.kind} select={switchKind} />
            {library && (
              <span className={s.total} aria-live="polite">
                {size} 条
              </span>
            )}
          </div>
          {videos && (
            <Tools
              f={f}
              data={data}
              change={change}
              list={list}
              setList={(v) => {
                setList(v)
                localStorage.setItem('view', v ? 'list' : 'grid')
              }}
            />
          )}
        </div>
        {library && (videos ? data : resourceList).length > 0 && (
          <div className={s.categories} ref={categoryBar}>
            {['全部', ...categories].map((v) => (
              <button key={v} aria-pressed={f.category === v} onClick={() => change({ category: v })}>
                {v}
              </button>
            ))}
          </div>
        )}
        {(selected.length > 0 || f.order !== initial.order || f.q) && (
          <div className={s.active}>
            {selected.map(([name, values], i) => (
              <button key={name + i} onClick={() => change(values)}>
                {name}
                <X size={13} />
              </button>
            ))}
            {f.order === '点赞最多' || f.order === '播放最多' ? (
              <span>
                <Info size={14} />
                仅统计已收录的{f.order === '点赞最多' ? '点赞' : '播放'}快照
              </span>
            ) : null}
            <button onClick={reset}>清空条件</button>
          </div>
        )}
        {!library ? (
          <div className={s.empty}>
            {error ? (
              <>
                <h2>{error}</h2>
                <button className={s.primary} onClick={() => setRevision((k) => k + 1)}>
                  重新加载
                </button>
              </>
            ) : (
              <LoaderCircle className={s.spin} />
            )}
          </div>
        ) : size === 0 ? (
          <div className={s.empty}>
            <SearchX size={36} />
            <h2>
              {filtered
                ? '没有匹配的灵感'
                : tab === tabs[1]
                  ? '还没有收藏'
                  : f.kind === 'custom'
                    ? '分享你的第一份 AI 创作'
                    : '收录第一条灵感'}
            </h2>
            <p>
              {filtered
                ? '试试其他关键词，或放宽筛选条件。'
                : tab === tabs[1]
                  ? '点击作品右上角的书签，就能在这里找到它。'
                  : f.kind === 'custom'
                    ? '可以分享一段提示词、一个工作流，或任何有链接的 AI 作品。'
                    : '粘贴一条分享链接，建立自己的作品库。'}
            </p>
            <button
              className={s.primary}
              onClick={() => (filtered ? reset() : tab === tabs[1] ? navigate(tabs[0]) : add())}
            >
              {filtered ? '清空筛选' : tab === tabs[1] ? '去发现灵感' : '收录链接'}
            </button>
          </div>
        ) : !videos ? (
          <div className={s.resourceGrid}>
            {shown.slice(0, limit).map((item) => (
              <ResourceCard
                key={item.id}
                item={item}
                edit={() => setPanel({ kind: 'import', mode: item.kind, resource: item })}
                open={() => setPanel({ kind: 'resource', item })}
                save={() => void toggleMark(item)}
                tag={(v) => {
                  change(
                    v === item.category
                      ? { category: f.category === v ? '全部' : v }
                      : { tags: toggleTag(f, v) },
                  )
                  window.scrollTo({ top: 0 })
                }}
              />
            ))}
          </div>
        ) : (
          <div className={list ? s.list : s.grid}>
            {result.slice(0, limit).map((c) => (
              <Card key={c.id} {...cardProps(c)} />
            ))}
          </div>
        )}
        {size > limit && (
          <div className={s.moreResults}>
            <button className={s.secondary} onClick={() => setLimit((n) => n + 24)}>
              加载更多
              <ChevronDown size={16} />
            </button>
          </div>
        )}
        {size > 0 && (
          <div className={s.note}>
            {videos
              ? '只收录 AI 创作的作品 · 点击封面在原平台观看'
              : f.kind === 'app'
                ? '独立应用每日检索 · 点击域名访问原站'
                : '社区分享 · 请尊重原作者的使用许可'}{' '}
            <button className={s.textButton} onClick={() => setPanel({ kind: 'settings' })}>
              数据说明
            </button>
          </div>
        )}
      </main>
      <nav aria-label="移动导航" className={s.mobileNav}>
        {nav}
      </nav>
      {toast && (
        <div role="status" className={s.toast}>
          <Check size={16} />
          {toast}
        </div>
      )}
      {panel?.kind === 'studio' && (
        <Studio clip={panel.clip} close={close} remote={library?.remote} cloud={library?.cloud} />
      )}
      {panel?.kind === 'resource' && <ResourceDetail item={panel.item} close={close} />}
      {panel?.kind === 'import' && panel.mode && panel.mode !== 'video' && library && (
        <ResourceForm
          key={panel.mode}
          kind={panel.mode}
          library={library}
          editing={panel.resource}
          select={selectImport}
          close={close}
          done={resourceDone}
        />
      )}
      {panel?.kind === 'import' && (!panel.mode || panel.mode === 'video') && (
        <Importer
          select={selectImport}
          batchMode={panel.batch}
          remote={library?.remote}
          categories={library?.categories || []}
          edit={panel.clip}
          candidate={panel.candidate}
          close={close}
          done={done}
        />
      )}
      {panel?.kind === 'settings' && (
        <Settings
          close={close}
          review={(c) => setPanel({ kind: 'import', candidate: c })}
          reload={async () => {
            await refresh()
          }}
        />
      )}
    </>
  )
}
document.addEventListener('keydown', () => {
  document.body.dataset.keyboard = 'true'
})
document.addEventListener('pointerdown', () => {
  document.body.dataset.keyboard = 'false'
})
createRoot(document.getElementById('root')!).render(<App />)
