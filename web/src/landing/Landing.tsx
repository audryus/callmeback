import {
  ArrowRight,
  Braces,
  Check,
  Clock,
  Fingerprint,
  Laptop,
  Link2,
  LogIn,
  Mail,
  PlugZap,
  Radio,
  ScanSearch,
  ShieldCheck,
} from 'lucide-react'
import { Fragment, useCallback, useRef, useState, type ComponentType, type SVGProps } from 'react'
import { GithubIcon, GoogleIcon, Logo, MicrosoftIcon } from '../components/BrandIcons'
import { LanguageSwitch } from '../components/LanguageSwitch'
import { RepoLink } from '../components/RepoLink'
import { localizeHref, m } from '../lib/i18n'
import { Intro, SoundToggle, Sparkles, Starfield } from './Fx'
import { InspectorDemo } from './InspectorDemo'
import './landing.css'
import { useParallax, useReveal } from './useFx'

type IconT = ComponentType<SVGProps<SVGSVGElement> & { size?: number }>

// Messages are read at render: the language is fixed for the page's life
// (changing it loads the page again under its new prefix).
const STEPS: { icon: IconT; title: () => string; text: () => string }[] = [
  { icon: LogIn, title: m.step1_title, text: m.step1_text },
  { icon: Link2, title: m.step2_title, text: m.step2_text },
  { icon: PlugZap, title: m.step3_title, text: m.step3_text },
  { icon: ScanSearch, title: m.step4_title, text: m.step4_text },
]

const FEATURES: { icon: IconT; title: () => string; text: () => string }[] = [
  { icon: Radio, title: m.feature1_title, text: m.feature1_text },
  { icon: Braces, title: m.feature2_title, text: m.feature2_text },
  { icon: Fingerprint, title: m.feature3_title, text: m.feature3_text },
  { icon: ShieldCheck, title: m.feature4_title, text: m.feature4_text },
  { icon: Clock, title: m.feature5_title, text: m.feature5_text },
  { icon: Mail, title: m.feature6_title, text: m.feature6_text },
]

const FAQ: { q: () => string; a: () => string }[] = [
  { q: m.faq1_q, a: m.faq1_a },
  { q: m.faq2_q, a: m.faq2_a },
  { q: m.faq3_q, a: m.faq3_a },
  { q: m.faq4_q, a: m.faq4_a },
  { q: m.faq5_q, a: m.faq5_a },
  { q: m.faq6_q, a: m.faq6_a },
]

// Protocol words, the same in every language. Decorative, hidden from
// assistive tech. Two copies so the marquee can loop without a jump.
const TICKER = ['POST', '200 OK', 'GET', 'JSON', 'PUT', '204', 'DELETE', 'FORM', 'PATCH', 'XML', 'WEBHOOK', 'CALLBACK']

// Requests orbiting the hero's core, also decorative.
const PACKETS = ['POST 200', 'GET ?code', 'PUT /orders', 'DELETE ?id', 'x-signature', 'json']

const SCENES: { id: string; label: () => string }[] = [
  { id: 'how', label: m.nav_how },
  { id: 'try', label: m.your_endpoint },
  { id: 'localhost', label: m.local_kicker },
  { id: 'features', label: m.nav_features },
  { id: 'signin', label: m.signin_kicker },
  { id: 'faq', label: m.nav_faq },
]

const YEAR = new Date().getFullYear()

/** "SCENE 02 / 06", the frame counter over each section. Decorative. */
function Scene({ n }: { n: number }) {
  return (
    <p className="scene-no" aria-hidden="true">
      <span>{m.scene()}</span> {String(n).padStart(2, '0')} <span>/ {String(SCENES.length).padStart(2, '0')}</span>
    </p>
  )
}

export function Landing() {
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const home = localizeHref('/')
  const signin = localizeHref('/signin')
  const title = m.hero_title_start().split(' ')

  const root = useRef<HTMLDivElement>(null)
  const [entered, setEntered] = useState(false)
  const enter = useCallback(() => setEntered(true), [])
  useParallax(root)
  useReveal(root)

  return (
    <div ref={root} className={`flash${entered ? ' entered' : ''}`}>
      {/* The display face is the landing page's alone: other pages don't load it. */}
      <link
        rel="stylesheet"
        href="https://fonts.googleapis.com/css2?family=Orbitron:wght@700;900&display=swap"
        precedence="default"
      />
      <Intro onDone={enter} />
      <Starfield />
      <div className="fx-scanlines" aria-hidden="true" />
      <Sparkles />

      <a className="skip" href="#main">
        {m.skip_to_content()}
      </a>

      <header className="nav">
        <div className="container nav-inner">
          <a href={home} className="brand" aria-label={m.brand_home()}>
            <Logo width={28} height={28} />
            <span>callmeback</span>
          </a>
          <nav aria-label="Primary" className="nav-links">
            <a href="#how">{m.nav_how()}</a>
            <a href="#features">{m.nav_features()}</a>
            <a href="#faq">{m.nav_faq()}</a>
          </nav>
          <div className="nav-cta">
            <RepoLink />
            <LanguageSwitch />
            <a href={signin} className="btn btn-ghost">
              {m.sign_in()}
            </a>
            <a href={signin} className="btn btn-primary btn-sm">
              {m.get_started()}
            </a>
          </div>
        </div>
      </header>

      <nav className="chapters" aria-label={m.nav_menu()}>
        {SCENES.map((scene, i) => (
          <a key={scene.id} href={`#${scene.id}`}>
            <span className="chapter-label">{scene.label()}</span>
            <span className="chapter-dot" aria-hidden="true">
              {i + 1}
            </span>
          </a>
        ))}
      </nav>

      <main id="main">
        <section className="hero">
          <div className="hero-fx" aria-hidden="true">
            <div className="floor" />
            <div className="core">
              <i className="ring r1" />
              <i className="ring r2" />
              <i className="ring r3" />
              <i className="orb" />
              <div className="orbit">
                {PACKETS.map((label, i) => (
                  <span key={label} style={{ ['--i' as string]: i }}>
                    {label}
                  </span>
                ))}
              </div>
            </div>
            <div className="flare" />
            <div className="vignette" />
          </div>

          <div className="container hero-grid">
            <div className="hero-copy">
              <p className="eyebrow">
                <span className="eyebrow-dot" aria-hidden="true" />
                {m.hero_eyebrow()}
                <span className="caret" aria-hidden="true" />
              </p>
              <h1 className="hero-title">
                {title.map((word, i) => (
                  <Fragment key={i}>
                    <span className="word" style={{ ['--w' as string]: i }}>
                      {word}
                    </span>{' '}
                  </Fragment>
                ))}
                <span className="word hl" style={{ ['--w' as string]: title.length }}>
                  {m.hero_title_highlight()}
                </span>
                <span className="word" style={{ ['--w' as string]: title.length + 1 }}>
                  {m.hero_title_end()}
                </span>
              </h1>
              <p className="lead">{m.hero_lead()}</p>
              <div className="hero-actions">
                <a href={signin} className="btn btn-primary btn-xl">
                  {m.create_your_endpoint()}
                  <ArrowRight size={18} aria-hidden="true" />
                </a>
                <a href="#how" className="btn btn-outline btn-xl">
                  {m.nav_how()}
                </a>
              </div>
              <p className="hero-note">{m.hero_note()}</p>
            </div>
            <div className="hero-demo">
              <div className="tilt">
                <InspectorDemo />
              </div>
            </div>
          </div>

          <div className="ticker" aria-hidden="true">
            <div className="ticker-track">
              {[...TICKER, ...TICKER].map((item, i) => (
                <span key={i}>{item}</span>
              ))}
            </div>
          </div>
        </section>

        <section id="how" className="section">
          <div className="container">
            <header className="section-head reveal">
              <Scene n={1} />
              <p className="kicker">{m.nav_how()}</p>
              <h2>{m.how_title()}</h2>
            </header>
            <ol className="steps">
              {STEPS.map(({ icon: Icon, title: stepTitle, text }, i) => (
                <li key={i} className="step reveal" style={{ ['--d' as string]: i }}>
                  <div className="step-top">
                    <span className="step-icon">
                      <Icon size={22} aria-hidden="true" />
                    </span>
                    <span className="step-num" aria-hidden="true">
                      0{i + 1}
                    </span>
                  </div>
                  <h3>{stepTitle()}</h3>
                  <p>{text()}</p>
                </li>
              ))}
            </ol>
          </div>
        </section>

        <section id="try" className="section" aria-labelledby="try-title">
          <div className="container split">
            <div className="reveal">
              <Scene n={2} />
              <p className="kicker">{m.your_endpoint()}</p>
              <h2 id="try-title">{m.try_title()}</h2>
              <p className="section-lead">{m.try_lead()}</p>
            </div>
            <div className="window reveal" style={{ ['--d' as string]: 1 }}>
              <div className="window-bar" aria-hidden="true">
                <span className="window-dots">
                  <i />
                  <i />
                  <i />
                </span>
                <span className="window-title">{m.terminal()}</span>
              </div>
              <pre className="terminal type" aria-label={m.terminal_label()}>
                <code>
                  <span className="line">
                    <span className="t-prompt">$</span> curl -X POST \
                  </span>
                  <span className="line">
                    {'    '}
                    <span className="t-url">{origin || 'https://callmeback.dev'}/c/7f3c9a2e-4b1d-…</span> \
                  </span>
                  <span className="line">
                    {'    '}-H <span className="syn-str">"Content-Type: application/json"</span> \
                  </span>
                  <span className="line">
                    {'    '}-d <span className="syn-str">'{'{"event":"order.paid","id":1042}'}'</span>
                  </span>
                  <span className="line"> </span>
                  <span className="line">
                    <span className="t-ok">HTTP/1.1 200 OK</span>
                    <span className="caret" aria-hidden="true" />
                  </span>
                </code>
              </pre>
            </div>
          </div>
        </section>

        <section id="localhost" className="section" aria-labelledby="local-title">
          <div className="container split">
            <div className="reveal">
              <Scene n={3} />
              <p className="kicker">
                <Laptop size={14} aria-hidden="true" /> {m.local_kicker()}
              </p>
              <h2 id="local-title">{m.local_title()}</h2>
              <p className="section-lead">{m.local_lead()}</p>
              <ul className="local-points">
                {[m.local_point1, m.local_point2, m.local_point3].map((point, i) => (
                  <li key={i}>
                    <Check size={18} aria-hidden="true" />
                    {point()}
                  </li>
                ))}
              </ul>
            </div>
            <div className="window reveal" style={{ ['--d' as string]: 1 }}>
              <div className="flow" aria-hidden="true">
                <span className="node">stripe.com</span>
                <span className="wire">
                  <i />
                </span>
                <span className="node node-hub">
                  <Logo width={22} height={22} />
                </span>
                <span className="wire">
                  <i />
                </span>
                <span className="node">
                  <Laptop size={18} />
                </span>
                <span className="wire">
                  <i />
                </span>
                <span className="node">:3000</span>
              </div>
              <pre className="terminal" aria-label={m.local_flow_label()}>
                <code>
                  <span className="t-prompt">POST</span> stripe.com →{' '}
                  <span className="t-url">{origin || 'https://callmeback.dev'}/f/2b9d6f4e-…</span>
                  {'\n'}
                  {'  ↓ '}
                  {m.local_flow_browser()}
                  {'\n'}
                  <span className="t-prompt">POST</span> <span className="t-url">http://localhost:3000/webhooks</span>
                  {'\n\n'}
                  <span className="t-ok">HTTP/1.1 200 OK</span>
                </code>
              </pre>
            </div>
          </div>
        </section>

        <section id="features" className="section">
          <div className="container">
            <header className="section-head reveal">
              <Scene n={4} />
              <p className="kicker">{m.nav_features()}</p>
              <h2>{m.features_title()}</h2>
            </header>
            <ul className="features">
              {FEATURES.map(({ icon: Icon, title: featureTitle, text }, i) => (
                <li key={i} className="feature reveal" style={{ ['--d' as string]: i % 3 }}>
                  <span className="feature-icon">
                    <Icon size={22} aria-hidden="true" />
                  </span>
                  <h3>{featureTitle()}</h3>
                  <p>{text()}</p>
                </li>
              ))}
            </ul>
          </div>
        </section>

        <section id="signin" className="section" aria-labelledby="signin-title">
          <div className="container signin">
            <div className="reveal">
              <Scene n={5} />
              <p className="kicker">{m.signin_kicker()}</p>
              <h2 id="signin-title">{m.signin_title()}</h2>
              <p className="section-lead">{m.signin_lead()}</p>
            </div>
            <div className="providers reveal" style={{ ['--d' as string]: 1 }}>
              <a className="provider" href={`${signin}?method=email`}>
                <Mail size={20} aria-hidden="true" />
                {m.continue_email()}
              </a>
              <a className="provider" href={`${signin}?method=github`}>
                <GithubIcon width={20} height={20} />
                {m.continue_with({ provider: 'GitHub' })}
              </a>
              <a className="provider" href={`${signin}?method=google`}>
                <GoogleIcon width={20} height={20} />
                {m.continue_with({ provider: 'Google' })}
              </a>
              <a className="provider" href={`${signin}?method=microsoft`}>
                <MicrosoftIcon width={20} height={20} />
                {m.continue_with({ provider: 'Microsoft' })}
              </a>
            </div>
          </div>
        </section>

        <section id="faq" className="section">
          <div className="container">
            <header className="section-head reveal">
              <Scene n={6} />
              <p className="kicker">{m.nav_faq()}</p>
              <h2>{m.faq_title()}</h2>
            </header>
            <div className="faq">
              {FAQ.map(({ q, a }, i) => (
                <details key={i} className="reveal" style={{ ['--d' as string]: i % 3 }}>
                  <summary>{q()}</summary>
                  <p>{a()}</p>
                </details>
              ))}
            </div>
          </div>
        </section>

        <section className="section finale">
          <div className="shock" aria-hidden="true">
            <i />
            <i />
            <i />
            <i />
          </div>
          <div className="container">
            <div className="cta reveal">
              <h2>{m.cta_title()}</h2>
              <p>{m.cta_text()}</p>
              <a href={signin} className="btn btn-primary btn-xl">
                {m.create_your_endpoint()}
                <ArrowRight size={18} aria-hidden="true" />
              </a>
            </div>
          </div>
        </section>
      </main>

      <footer className="footer">
        <div className="container footer-inner">
          <a href={home} className="brand" aria-label={m.brand_home()}>
            <Logo width={22} height={22} />
            <span>callmeback</span>
          </a>
          <p className="web-badge">{m.best_viewed()}</p>
          <p>© {YEAR} callmeback</p>
        </div>
      </footer>

      <SoundToggle scope={root} />
    </div>
  )
}
