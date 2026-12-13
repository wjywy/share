export const platforms = ['抖音', '小红书', 'TikTok', 'X'] as const
export const methods = ['视频生成', '图生视频', '代码动画', '音乐生成']
export const bases = ['作者声明', '平台标识', '制作记录', '本人创作']
export interface AIProof {
  method: string
  basis: string
  detail: string
}
export type Platform = (typeof platforms)[number]
export type Kind = 'video' | 'app' | 'custom'
export interface Resource {
  id: string
  kind: 'app' | 'custom'
  coverVersion?: string
  coverKind?: 'homepage' | 'illustration' | 'pending' | 'offline'
  title: string
  category: string
  description: string
  tags: string[]
  url: string
  body?: string
  source: string
  added: number
  saved?: number
  mine?: boolean
}
export interface Clip {
  mine?: boolean
  ai: AIProof
  evidenceUrl?: string
  id: string
  url: string
  title: string
  platform: Platform
  category: string
  tags: string[]
  subject?: string
  coverKind?: 'original' | 'generated' | 'illustration' | 'pending' | 'insufficient' | 'offline'
  coverVersion?: string
  likes?: number
  views?: number
  published?: string
  metricSource?: string
  source: string
  notes?: string
  idea: string
  method: string
  saved: number
  added: number
}
export interface Recipe {
  hook: string
  visual: string
  edit: string
  sound: string
  idea: string
  model: string
  frames: number
  remembered?: boolean
}
export interface Storyboard {
  model: string
  shots: { start: number; end: number; action: string }[]
}
export interface Library {
  resources: Resource[]
  appCategories: string[]
  contentCategories: string[]
  autoCovers?: boolean
  videoCovers?: boolean
  remote: boolean
  cloud: boolean
  clips: Clip[]
  categories: string[]
}
export interface Status {
  pending: number
  textReady: boolean
  visionReady: boolean
  textModel: string
  visionModel: string
  dailyAt: string
  remote: boolean
  cloud: boolean
  syncing: boolean
  sources: { name: string; ready: boolean; last?: string; result?: string }[]
}
export const hand = '手动收录'
export const orders = ['精选推荐', '点赞最多', '播放最多', '最新发布', '最近收录'] as const
export type Order = (typeof orders)[number]
export const tabs = ['发现灵感', '我的收藏', '我的收录'] as const
export type Tab = (typeof tabs)[number]
export type Filter = {
  kind: Kind
  method: string
  category: string
  platforms: Platform[]
  tags: string[]
  order: Order
  days: number
  q: string
}
export const initial: Filter = {
  kind: 'video',
  method: '',
  category: '全部',
  platforms: [],
  tags: [],
  order: orders[0],
  days: 0,
  q: '',
}
export function numberText(n: number) {
  if (n >= 1e8) return Number((n / 1e8).toFixed(2)) + '亿'
  if (n >= 1e4) return Number((n / 1e4).toFixed(1)) + '万'
  return n.toLocaleString('zh-CN')
}
export async function api<T>(
  path: string,
  method = 'GET',
  data?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const r = await fetch('./api/' + path, {
    method,
    signal,
    ...(data === undefined
      ? {}
      : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) }),
  })
  const result = await r.json().catch(() => null)
  if (!r.ok || result == null) throw new Error(result?.error || '服务暂时不可用，请稍后重试')
  return result
}
export function errorText(e: unknown) {
  return e instanceof TypeError
    ? '无法连接服务，请检查后重试'
    : e instanceof Error
      ? e.message
      : '操作失败，请重试'
}
export function scope(data: Clip[], tab: Tab) {
  if (tab === tabs[1]) return data.filter((c) => c.saved).sort((a, b) => b.saved - a.saved)
  if (tab === tabs[2]) return data.filter((c) => c.mine).sort((a, b) => b.added - a.added)
  // Alternate the editorial selection and the newest discoveries.
  const recent = data.filter((c) => c.source === 'DeepSeek 检索')
  if (!recent.length) return data
  const mixed: Clip[] = []
  let i = 0
  for (const c of data) {
    if (c.source === 'DeepSeek 检索') continue
    mixed.push(c)
    if (mixed.length % 3 === 1 && i < recent.length) mixed.push(recent[i++])
  }
  return mixed.concat(recent.slice(i))
}
export function filterClips(data: Clip[], f: Filter) {
  const start = new Date()
  start.setHours(0, 0, 0, 0)
  start.setDate(start.getDate() - f.days + 1)
  const terms = f.q
    .toLowerCase()
    .replace(
      /vibe\s*(?:coding)?\s*(?:生成的?|制作的?)?\s*(知识|视频|编程)?(?:大赏|视频)?/gi,
      (_, word) => (word === '知识' ? 'vibe 知识 ' : 'vibe '),
    )
    .replace(/知识(视频|短片|大赏)/g, '知识')
    .replace(/生活常识\s*类?\s*知识/g, '生活常识')
    .replace(/it\s*类?\s*知识/g, 'it知识')
    .trim()
    .split(/\s+/)
    .filter(Boolean)
  const result = data.filter((c) => {
    if (f.method && c.ai.method !== f.method) return false
    if (f.category !== '全部' && c.category !== f.category) return false
    if (f.platforms.length && !f.platforms.includes(c.platform)) return false
    if (!f.tags.every((t) => c.tags.includes(t))) return false
    if (f.days && (!c.published || new Date(c.published + 'T00:00:00') < start)) return false
    const content = [
      'AI 创作 AI 生成 AI 视频 AIGC',
      c.ai.method,
      c.ai.detail,
      c.title,
      c.category,
      c.platform,
      c.platform === '抖音' ? 'douyin' : c.platform === '小红书' ? 'xhs rednote' : '',
      c.platform === 'X' ? 'twitter 推特' : '',
      c.tags.includes('Vibe Coding') ? 'vibe视频 vibe coding vibe编程' : '',
      ...c.tags,
      c.notes,
      c.url.split('?')[0],
      c.method,
    ]
      .join(' ')
      .toLowerCase()
    return terms.every((t) =>
      t === 'x' ? c.platform === 'X' : content.includes(t) || content.replaceAll(' ', '').includes(t),
    )
  })
  switch (f.order) {
    case '点赞最多':
      return result.filter((c) => c.likes != null).sort((a, b) => b.likes! - a.likes!)
    case '播放最多':
      return result.filter((c) => c.views != null).sort((a, b) => b.views! - a.views!)
    case '最新发布':
      return result.filter((c) => c.published).sort((a, b) => b.published!.localeCompare(a.published!))
    case '最近收录':
      return result.sort((a, b) => b.added - a.added)
    default:
      return result
  }
}
export function extract(value: string) {
  const url =
    value.match(/https?:\/\/[^\s，。；！？、【】《》“”]+/i)?.[0]?.replace(/[.,;!?\])）]+$/, '') || ''
  const title = url
    ? value
        .replace(url, ' ')
        .replace(/\s+/g, ' ')
        .replace(/^.*?复制打开抖音[，,]?(?:看看)?(?:【[^】]*的作品】)?/i, '')
        .replace(
          /(复制此链接|打开抖音|打开小红书|复制本条|Copy and open|点击链接|复制后打开|复制本段).*/i,
          '',
        )
        .replace(/^.*?【(.{1,100}?)】.*/, '$1')
        .replace(/^\s*[\d.:/# ]+/, '')
        .trim()
        .slice(0, 100)
    : ''
  return { url, title }
}

export function readFilter(): Filter {
  const query = new URLSearchParams(window.location.search)
  const order = orders.find((v) => v === query.get('order')) || initial.order
  const days = Number(query.get('days'))
  return {
    kind: query.get('kind') === 'app' ? 'app' : query.get('kind') === 'custom' ? 'custom' : 'video',
    category: query.get('category') || initial.category,
    method: methods.find((m) => m === query.get('method')) || '',
    platforms: platforms.filter((p) => query.getAll('platform').includes(p)),
    tags: [...new Set(query.getAll('tag').filter(Boolean))],
    order,
    days: [7, 30, 90].includes(days) ? days : 0,
    q: query.get('q') || '',
  }
}
export function storeFilter(f: Filter) {
  const params = new URLSearchParams()
  if (f.kind !== 'video') params.set('kind', f.kind)
  if (f.category !== initial.category) params.set('category', f.category)
  if (f.method) params.set('method', f.method)
  for (const t of f.tags) params.append('tag', t)
  for (const p of f.platforms) params.append('platform', p)
  if (f.days) params.set('days', String(f.days))
  if (f.order !== initial.order) params.set('order', f.order)
  if (f.q) params.set('q', f.q)
  const search = params.toString()
  history.replaceState(null, '', location.pathname + (search ? '?' + search : ''))
}
export function toggleTag(f: Filter, v: string) {
  return f.tags.includes(v) ? f.tags.filter((t) => t !== v) : [...f.tags, v]
}
