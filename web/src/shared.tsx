import { useEffect, useRef, useState, type ReactNode } from 'react'
import { ArrowUpRight, Check, X } from 'lucide-react'
import { siTiktok, siXiaohongshu, siX } from 'simple-icons'
import { type Clip, type Platform } from './domain'
import s from './App.module.css'

const brand = { 抖音: siTiktok, 小红书: siXiaohongshu, TikTok: siTiktok, X: siX }
export function Icon({ name }: { name: Platform }) {
  return (
    <span className={s.platformIcon} data-name={name} aria-hidden="true">
      <svg viewBox="0 0 24 24" fill="currentColor">
        <path d={brand[name].path} />
      </svg>
    </span>
  )
}
export function PlatformName({ name }: { name: Platform }) {
  return (
    <span className={s.platform}>
      <Icon name={name} />
      {name}
    </span>
  )
}
export function Cover({ clip }: { clip: Clip }) {
  const [failed, setFailed] = useState('')
  const [portrait, setPortrait] = useState('')
  const src = clip.coverVersion ? `./api/clips/${clip.id}/cover/${clip.coverVersion}` : ''
  if (!src || failed === src) {
    const status = src
      ? '封面加载失败'
      : clip.coverKind === 'pending'
        ? '封面待重试'
        : clip.coverKind === 'insufficient'
          ? '缺少画面描述'
          : clip.coverKind === 'offline'
            ? '暂无封面'
            : '封面制作中'
    return (
      <span className={s.art} data-empty="true">
        {status}
      </span>
    )
  }
  const generated = clip.coverKind !== 'original'
  const caption = generated ? '根据作品资料生成的示意封面' : '原视频封面'
  return (
    <>
      <span
        className={s.art}
        data-portrait={portrait === src}
        style={portrait === src ? { backgroundImage: `url("${src}")` } : undefined}
      >
        <img
          width="800"
          height="500"
          src={src}
          alt=""
          title={caption}
          loading="lazy"
          onLoad={({ currentTarget: img }) => {
            if (img.naturalWidth / img.naturalHeight < 1.2) setPortrait(src)
          }}
          onError={() => setFailed(src)}
        />
      </span>
      {generated && (
        <span className={s.generatedPoster} title={caption}>
          AI 配图
        </span>
      )}
    </>
  )
}
export function External({
  clip,
  children,
  className,
}: {
  clip: Clip
  children?: ReactNode
  className?: string
}) {
  return (
    <a
      className={className}
      href={clip.url}
      target="_blank"
      rel="noopener noreferrer"
      title={
        '在' +
        clip.platform +
        '查看原作' +
        (clip.platform === '小红书' ? '，可能需要登录或使用 App' : '')
      }
    >
      {children || (
        <>
          查看原作 <ArrowUpRight size={15} />
        </>
      )}
      <span className={s.srOnly}>
        {className || !children ? '「' + clip.title + '」' : ''}，在{clip.platform}新窗口打开
      </span>
    </a>
  )
}
export function Sheet({
  title,
  close,
  children,
  wide = false,
}: {
  title: string
  close: () => void
  children: ReactNode
  wide?: boolean
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const down = useRef(false)
  useEffect(() => {
    const el = dialog.current!
    const before = document.activeElement
    el.showModal()
    const old = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      el.close()
      document.body.style.overflow = old
      if (before instanceof HTMLElement) before.focus({ preventScroll: true })
    }
  }, [])
  return (
    <dialog
      ref={dialog}
      className={s.sheet}
      data-wide={wide}
      aria-labelledby="sheet-name"
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
      onPointerDown={(e) => {
        down.current = e.target === dialog.current
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget && down.current) close()
      }}
    >
      <div className={s.sheetInner}>
        <header>
          <h2 id="sheet-name">{title}</h2>
          <button type="button" className={s.icon} onClick={close} aria-label="关闭">
            <X size={21} />
          </button>
        </header>
        {children}
      </div>
    </dialog>
  )
}
export function Mark({ active }: { active: boolean }) {
  return active ? <Check size={16} /> : null
}
export function Hint({ error, children }: { error?: boolean; children: ReactNode }) {
  return (
    <p className={error ? s.error : s.hint} role={error ? 'alert' : undefined}>
      {children}
    </p>
  )
}
