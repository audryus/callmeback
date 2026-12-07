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
import type { ComponentType, SVGProps } from 'react'
import { GithubIcon, GoogleIcon, Logo, MicrosoftIcon } from '../components/BrandIcons'
import { LanguageSwitch } from '../components/LanguageSwitch'
import { RepoLink } from '../components/RepoLink'
import { localizeHref, m } from '../lib/i18n'
import { InspectorDemo } from './InspectorDemo'
import './landing.css'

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

const YEAR = new Date().getFullYear()

export function Landing() {
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const home = localizeHref('/')
  const signin = localizeHref('/signin')

  return (
    <>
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

      <main id="main">
        <section className="hero">
          <div className="hero-glow" aria-hidden="true" />
          <div className="container hero-grid">
            <div className="hero-copy">
              <p className="eyebrow">
                <span className="eyebrow-dot" aria-hidden="true" />
                {m.hero_eyebrow()}
              </p>
              <h1>
                {m.hero_title_start()} <span className="hl">{m.hero_title_highlight()}</span>
                {m.hero_title_end()}
              </h1>
              <p className="lead">
                {m.hero_lead()}
              </p>
              <div className="hero-actions">
                <a href={signin} className="btn btn-primary">
                  {m.create_your_endpoint()}
                  <ArrowRight size={18} aria-hidden="true" />
                </a>
                <a href="#how" className="btn btn-outline">
                  {m.nav_how()}
                </a>
              </div>
              <p className="hero-note">{m.hero_note()}</p>
            </div>
            <div className="hero-demo">
              <InspectorDemo />
            </div>
          </div>
        </section>

        <section id="how" className="section">
          <div className="container">
            <header className="section-head">
              <p className="kicker">{m.nav_how()}</p>
              <h2>{m.how_title()}</h2>
            </header>
            <ol className="steps">
              {STEPS.map(({ icon: Icon, title, text }, i) => (
                <li key={i} className="step">
                  <div className="step-top">
                    <span className="step-icon">
                      <Icon size={20} aria-hidden="true" />
                    </span>
                    <span className="step-num" aria-hidden="true">
                      0{i + 1}
                    </span>
                  </div>
                  <h3>{title()}</h3>
                  <p>{text()}</p>
                </li>
              ))}
            </ol>
          </div>
        </section>

        <section className="section section-alt" aria-labelledby="try-title">
          <div className="container split">
            <div>
              <p className="kicker">{m.your_endpoint()}</p>
              <h2 id="try-title">{m.try_title()}</h2>
              <p className="section-lead">{m.try_lead()}</p>
            </div>
            <pre className="terminal" aria-label={m.terminal_label()}>
              <code>
                <span className="t-prompt">$</span> curl -X POST \{'\n'}
                {'    '}
                <span className="t-url">{origin || 'https://callmeback.dev'}/c/7f3c9a2e-4b1d-…</span> \{'\n'}
                {'    '}-H <span className="syn-str">"Content-Type: application/json"</span> \{'\n'}
                {'    '}-d <span className="syn-str">'{'{"event":"order.paid","id":1042}'}'</span>
                {'\n\n'}
                <span className="t-ok">HTTP/1.1 200 OK</span>
              </code>
            </pre>
          </div>
        </section>

        <section id="localhost" className="section" aria-labelledby="local-title">
          <div className="container split">
            <div>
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
            <pre className="terminal" aria-label={m.local_flow_label()}>
              <code>
                <span className="t-prompt">POST</span> stripe.com → <span className="t-url">{origin || 'https://callmeback.dev'}/f/2b9d6f4e-…</span>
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
        </section>

        <section id="features" className="section">
          <div className="container">
            <header className="section-head">
              <p className="kicker">{m.nav_features()}</p>
              <h2>{m.features_title()}</h2>
            </header>
            <ul className="features">
              {FEATURES.map(({ icon: Icon, title, text }, i) => (
                <li key={i} className="feature">
                  <span className="feature-icon">
                    <Icon size={20} aria-hidden="true" />
                  </span>
                  <h3>{title()}</h3>
                  <p>{text()}</p>
                </li>
              ))}
            </ul>
          </div>
        </section>

        <section className="section section-alt" aria-labelledby="signin-title">
          <div className="container signin">
            <div>
              <p className="kicker">{m.signin_kicker()}</p>
              <h2 id="signin-title">{m.signin_title()}</h2>
              <p className="section-lead">{m.signin_lead()}</p>
            </div>
            <div className="providers">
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
            <header className="section-head">
              <p className="kicker">{m.nav_faq()}</p>
              <h2>{m.faq_title()}</h2>
            </header>
            <div className="faq">
              {FAQ.map(({ q, a }, i) => (
                <details key={i}>
                  <summary>{q()}</summary>
                  <p>{a()}</p>
                </details>
              ))}
            </div>
          </div>
        </section>

        <section className="section">
          <div className="container">
            <div className="cta">
              <h2>{m.cta_title()}</h2>
              <p>{m.cta_text()}</p>
              <a href={signin} className="btn btn-primary">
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
          <p>© {YEAR} callmeback</p>
        </div>
      </footer>
    </>
  )
}
