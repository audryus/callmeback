import { Volume2, VolumeX } from 'lucide-react'
import { useEffect, useRef, useState, type RefObject } from 'react'
import { Logo } from '../components/BrandIcons'
import { m } from '../lib/i18n'
import { finePointer, reducedMotion } from './motion'

// The landing page's Flash-era effects: an intro loader, a warp starfield,
// a sparkle trail behind the pointer, pointer parallax, scroll reveals and
// opt-in interface sounds. All of it is decoration: hidden from assistive
// tech, and skipped under prefers-reduced-motion.


const INTRO_KEY = 'cmb_intro_seen'
const SOUND_KEY = 'cmb_sound'

function introSeen() {
  try {
    return sessionStorage.getItem(INTRO_KEY) === '1'
  } catch {
    return false
  }
}

/** The loader: counts to 100 %, then flashes open onto the page. Once per tab. */
export function Intro({ onDone }: { onDone: () => void }) {
  const [show] = useState(() => !reducedMotion() && !introSeen())
  const [pct, setPct] = useState(0)
  const [leaving, setLeaving] = useState(false)
  const [gone, setGone] = useState(!show)
  const done = useRef(onDone)
  useEffect(() => {
    done.current = onDone
  })

  useEffect(() => {
    // Skipped: stop counting (the cleanup cancels the frame).
    if (leaving) return
    if (!show) {
      done.current()
      return
    }
    try {
      sessionStorage.setItem(INTRO_KEY, '1')
    } catch {
      /* private mode: the intro just plays again */
    }
    const start = performance.now()
    let raf = 0
    const tick = (t: number) => {
      // Ease out, so it races and then "buffers" near the end, as they did.
      const p = Math.min(1, (t - start) / 1300)
      setPct(Math.round((1 - (1 - p) ** 3) * 100))
      if (p < 1) raf = requestAnimationFrame(tick)
      else setLeaving(true)
    }
    raf = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(raf)
  }, [show, leaving])

  useEffect(() => {
    if (!leaving) return
    done.current()
    const t = setTimeout(() => setGone(true), 650)
    return () => clearTimeout(t)
  }, [leaving])

  if (gone) return null
  return (
    <div className={`intro${leaving ? ' intro-out' : ''}`} aria-hidden="true" onClick={() => setLeaving(true)}>
      <div className="intro-rings">
        <i />
        <i />
        <i />
      </div>
      <div className="intro-card">
        <Logo width={56} height={56} />
        <p className="intro-name">callmeback</p>
        <div className="intro-bar">
          <span style={{ width: `${pct}%` }} />
        </div>
        <p className="intro-pct">
          {m.intro_loading()} <b>{String(pct).padStart(3, '0')}%</b>
        </p>
      </div>
      <p className="intro-skip">{m.intro_skip()} ▸▸</p>
    </div>
  )
}

type Draw = (ctx: CanvasRenderingContext2D, w: number, h: number) => void

/**
 * Sizes a full-screen canvas and draws on it every frame. setup runs once,
 * returns the frame function and, optionally, its own cleanup.
 */
function useCanvas(ref: RefObject<HTMLCanvasElement | null>, setup: () => { draw: Draw; cleanup?: () => void } | null) {
  useEffect(() => {
    const canvas = ref.current
    const ctx = canvas?.getContext('2d')
    if (!canvas || !ctx || reducedMotion()) return
    const fx = setup()
    if (!fx) return
    let w = 0
    let h = 0
    const resize = () => {
      const dpr = Math.min(window.devicePixelRatio || 1, 1.5)
      w = window.innerWidth
      h = window.innerHeight
      canvas.width = w * dpr
      canvas.height = h * dpr
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
    }
    resize()
    window.addEventListener('resize', resize)
    let raf = 0
    const loop = () => {
      fx.draw(ctx, w, h)
      raf = requestAnimationFrame(loop)
    }
    raf = requestAnimationFrame(loop)
    return () => {
      cancelAnimationFrame(raf)
      window.removeEventListener('resize', resize)
      fx.cleanup?.()
    }
  }, [ref, setup])
}

type Star = { x: number; y: number; z: number; hue: number }

function warp() {
  const stars: Star[] = Array.from({ length: 260 }, () => ({
    x: Math.random() * 2 - 1,
    y: Math.random() * 2 - 1,
    z: Math.random(),
    hue: Math.random() < 0.15 ? 48 : 140,
  }))
  let speed = 1
  let lastY = window.scrollY
  const onScroll = () => {
    speed = Math.min(14, speed + Math.abs(window.scrollY - lastY) * 0.06)
    lastY = window.scrollY
  }
  window.addEventListener('scroll', onScroll, { passive: true })

  const draw: Draw = (ctx, w, h) => {
    speed += (1 - speed) * 0.05
    // A translucent wipe in hyperspace leaves streaks; at cruise it clears.
    ctx.fillStyle = `rgba(2, 10, 6, ${speed > 3 ? 0.35 : 0.9})`
    ctx.fillRect(0, 0, w, h)
    const cx = w / 2
    const cy = h * 0.42
    const f = Math.max(w, h) * 0.5
    for (const st of stars) {
      const pz = st.z
      st.z -= 0.0022 * speed
      if (st.z <= 0.02) {
        st.x = Math.random() * 2 - 1
        st.y = Math.random() * 2 - 1
        st.z = 1
        continue
      }
      const x = cx + (st.x / st.z) * f
      const y = cy + (st.y / st.z) * f
      if (x < 0 || x > w || y < 0 || y > h) continue
      ctx.strokeStyle = `hsla(${st.hue}, 90%, 72%, ${Math.min(1, (1 - st.z) * 1.4)})`
      ctx.lineWidth = (1 - st.z) * 2.2
      ctx.beginPath()
      ctx.moveTo(cx + (st.x / pz) * f, cy + (st.y / pz) * f)
      ctx.lineTo(x, y)
      ctx.stroke()
    }
  }
  return { draw, cleanup: () => window.removeEventListener('scroll', onScroll) }
}

/** Stars flying at the viewer; scrolling kicks them into hyperspace. */
export function Starfield() {
  const ref = useRef<HTMLCanvasElement>(null)
  useCanvas(ref, warp)
  return <canvas ref={ref} className="fx-stars" aria-hidden="true" />
}

type Spark = { x: number; y: number; vx: number; vy: number; life: number; hue: number; size: number }

function glitter() {
  if (!finePointer()) return null
  const sparks: Spark[] = []
  const add = (x: number, y: number, n: number, force: number) => {
    for (let i = 0; i < n; i++) {
      const a = Math.random() * Math.PI * 2
      const v = Math.random() * force
      sparks.push({
        x,
        y,
        vx: Math.cos(a) * v,
        vy: Math.sin(a) * v - 0.4,
        life: 1,
        hue: Math.random() < 0.2 ? 50 : 130 + Math.random() * 30,
        size: 1.5 + Math.random() * 2.5,
      })
    }
    if (sparks.length > 400) sparks.splice(0, sparks.length - 400)
  }
  const move = (e: PointerEvent) => add(e.clientX, e.clientY, 2, 1.2)
  const burst = (e: PointerEvent) => add(e.clientX, e.clientY, 28, 5)
  window.addEventListener('pointermove', move, { passive: true })
  window.addEventListener('pointerdown', burst, { passive: true })

  let painted = false
  const draw: Draw = (ctx, w, h) => {
    // Nothing to draw and the canvas is already clear: skip the frame.
    if (sparks.length === 0 && !painted) return
    painted = sparks.length > 0
    ctx.clearRect(0, 0, w, h)
    ctx.globalCompositeOperation = 'lighter'
    for (let i = sparks.length - 1; i >= 0; i--) {
      const p = sparks[i]
      p.x += p.vx
      p.y += p.vy
      p.vy += 0.06
      p.vx *= 0.97
      p.life -= 0.022
      if (p.life <= 0) {
        sparks.splice(i, 1)
        continue
      }
      const r = p.size * p.life
      ctx.fillStyle = `hsla(${p.hue}, 100%, 70%, ${p.life})`
      // A four-point twinkle, not a dot.
      ctx.beginPath()
      ctx.moveTo(p.x, p.y - r * 2)
      ctx.lineTo(p.x + r * 0.4, p.y - r * 0.4)
      ctx.lineTo(p.x + r * 2, p.y)
      ctx.lineTo(p.x + r * 0.4, p.y + r * 0.4)
      ctx.lineTo(p.x, p.y + r * 2)
      ctx.lineTo(p.x - r * 0.4, p.y + r * 0.4)
      ctx.lineTo(p.x - r * 2, p.y)
      ctx.lineTo(p.x - r * 0.4, p.y - r * 0.4)
      ctx.closePath()
      ctx.fill()
    }
    ctx.globalCompositeOperation = 'source-over'
  }
  return {
    draw,
    cleanup: () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerdown', burst)
    },
  }
}

/** The glitter trail every 2003 homepage had behind its cursor. */
export function Sparkles() {
  const ref = useRef<HTMLCanvasElement>(null)
  useCanvas(ref, glitter)
  return <canvas ref={ref} className="fx-sparkles" aria-hidden="true" />
}

let audio: AudioContext | null = null

function blip(freq: number, length: number, type: OscillatorType = 'square') {
  if (!audio) {
    // No Web Audio (blocked, unsupported, too many contexts): stay silent
    // rather than throw from every hover.
    try {
      audio = new AudioContext()
    } catch {
      return
    }
  }
  // Made on a hover (a returning visitor with sound on), the context starts
  // suspended; a later click's resume() is what lets it play.
  if (audio.state === 'suspended') audio.resume().catch(() => {})
  const now = audio.currentTime
  const osc = audio.createOscillator()
  const gain = audio.createGain()
  osc.type = type
  osc.frequency.setValueAtTime(freq, now)
  osc.frequency.exponentialRampToValueAtTime(freq * 1.5, now + length)
  gain.gain.setValueAtTime(0.035, now)
  gain.gain.exponentialRampToValueAtTime(0.0001, now + length)
  osc.connect(gain).connect(audio.destination)
  osc.start(now)
  osc.stop(now + length)
}

/** Off by default, as a good Flash site asked first. Hover blips, click chirps. */
export function SoundToggle({ scope }: { scope: RefObject<HTMLElement | null> }) {
  const [on, setOn] = useState(() => {
    try {
      return localStorage.getItem(SOUND_KEY) === 'on'
    } catch {
      return false
    }
  })

  useEffect(() => {
    try {
      localStorage.setItem(SOUND_KEY, on ? 'on' : 'off')
    } catch {
      /* not saved: fine */
    }
    const root = scope.current
    if (!on || !root) return
    const over = (e: PointerEvent) => {
      const el = (e.target as Element).closest('a, button, summary')
      if (el && !el.contains(e.relatedTarget as Node)) blip(1320, 0.04)
    }
    const down = (e: PointerEvent) => {
      if ((e.target as Element).closest('a, button, summary')) blip(440, 0.12, 'triangle')
    }
    root.addEventListener('pointerover', over)
    root.addEventListener('pointerdown', down)
    return () => {
      root.removeEventListener('pointerover', over)
      root.removeEventListener('pointerdown', down)
    }
  }, [on, scope])

  return (
    <button
      type="button"
      className="sound"
      aria-pressed={on}
      aria-label={m.sound()}
      onClick={() => {
        setOn(!on)
        if (!on) blip(660, 0.18, 'triangle')
      }}
    >
      {on ? <Volume2 size={16} aria-hidden="true" /> : <VolumeX size={16} aria-hidden="true" />}
      <span className="sound-eq" aria-hidden="true">
        <i />
        <i />
        <i />
        <i />
      </span>
      <span>{on ? m.sound_on() : m.sound_off()}</span>
    </button>
  )
}
