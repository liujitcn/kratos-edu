/** 网页仅在安全上下文中使用实时后置相机，不接受图片或链接导入。 */
export async function scanCamera(cancel: string, unsupported: string): Promise<string> {
  const Detector = (
    window as Window & {
      BarcodeDetector?: new (settings: { formats: string[] }) => {
        detect(video: HTMLVideoElement): Promise<{ rawValue: string }[]>
      }
    }
  ).BarcodeDetector
  if (!navigator.mediaDevices?.getUserMedia || !Detector) throw new Error(unsupported)
  const detector = new Detector({ formats: ['qr_code'] })
  const stream = await navigator.mediaDevices.getUserMedia({
    video: { facingMode: { ideal: 'environment' } },
  })
  const video = document.createElement('video')
  const button = document.createElement('button')
  const overlay = document.createElement('div')
  overlay.style.cssText =
    'position:fixed;inset:0;background:#061220;z-index:99999;display:flex;align-items:center;justify-content:center;flex-direction:column'
  button.style.cssText =
    'color:#fff;background:#067e71;border:none;padding:12px 50px;border-radius:8px;margin-top:20px'
  button.textContent = cancel
  video.style.cssText = 'max-height:76vh;max-width:100%'
  video.autoplay = true
  video.playsInline = true
  video.muted = true
  video.srcObject = stream
  overlay.append(video, button)
  document.body.append(overlay)
  let closed = false
  const close = () => {
    closed = true
  }
  button.onclick = close
  window.addEventListener('pagehide', close)
  try {
    await video.play()
    while (!closed && !document.hidden) {
      if (video.readyState >= 2) {
        const result = await detector.detect(video)
        if (result[0]?.rawValue) return result[0].rawValue
      }
      await new Promise((resolve) => setTimeout(resolve, 150))
    }
    return ''
  } finally {
    window.removeEventListener('pagehide', close)
    for (const track of stream.getTracks()) track.stop()
    overlay.remove()
  }
}

/** 使用纯文本新窗口打印题面，避免执行题目中的标记。 */
export function printSheet(text: string) {
  const output = window.open('', '_blank')
  if (!output) return false
  const page = output.document.createElement('pre')
  page.style.cssText = 'white-space:pre-wrap;line-height:2;font-size:16px'
  page.textContent = text
  output.document.body.append(page)
  output.print()
  return true
}
