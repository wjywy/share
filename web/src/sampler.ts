function waitEvent(video: HTMLVideoElement, kind: string) {
  return new Promise<void>((resolve, reject) => {
    const fail = () => {
      cleanup()
      reject(new Error('浏览器无法读取此视频，请尝试 MP4（H.264）格式'))
    }
    const done = () => {
      cleanup()
      resolve()
    }
    const timer = setTimeout(fail, 12000)
    const cleanup = () => {
      clearTimeout(timer)
      video.removeEventListener('error', fail)
      video.removeEventListener(kind, done)
    }
    video.addEventListener('error', fail)
    video.addEventListener(kind, done)
  })
}
export async function sample(file: File, signal: AbortSignal) {
  const v = document.createElement('video')
  const src = URL.createObjectURL(file)
  v.preload = 'auto'
  v.playsInline = true
  v.muted = true
  try {
    const ready = waitEvent(v, 'loadeddata')
    v.src = src
    await ready
    if (!Number.isFinite(v.duration) || v.duration < 0.1 || v.duration > 86400)
      throw new Error('暂不支持该时长的视频')
    const canvas = document.createElement('canvas')
    const factor = Math.min(1, 480 / Math.max(v.videoWidth, v.videoHeight))
    canvas.width = Math.round(v.videoWidth * factor)
    canvas.height = Math.round(v.videoHeight * factor)
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('当前浏览器无法抽取画面')
    const frames: string[] = []
    for (const fraction of [0.03, 0.16, 0.34, 0.52, 0.72, 0.94]) {
      signal.throwIfAborted()
      const done = waitEvent(v, 'seeked')
      v.currentTime = v.duration * fraction
      await done
      ctx.drawImage(v, 0, 0, canvas.width, canvas.height)
      frames.push(canvas.toDataURL('image/jpeg', 0.77).split(',')[1])
    }
    return { duration: v.duration, frames, authorized: true }
  } finally {
    v.removeAttribute('src')
    v.load()
    URL.revokeObjectURL(src)
  }
}
