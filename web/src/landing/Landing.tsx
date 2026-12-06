import {
  ArrowRight,
  Braces,
  Clock,
  Fingerprint,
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
import { InspectorDemo } from './InspectorDemo'
import './landing.css'

type IconT = ComponentType<SVGProps<SVGSVGElement> & { size?: number }>

const STEPS: { icon: IconT; title: string; text: string }[] = [
  {
    icon: LogIn,
    title: 'Sign in',
    text: 'Use a one-time code sent to your email, or continue with GitHub, Google or Microsoft. No password to remember.',
  },
  {
    icon: Link2,
    title: 'Create an endpoint',
    text: 'You get a unique URL like /c/7f3c9a2e-…. It’s yours, and nobody can guess it.',
  },
  {
    icon: PlugZap,
    title: 'Paste it as your callback URL',
    text: 'Give the URL to the system that needs a callback: a payment provider, an OAuth app, a webhook, a CI job.',
  },
  {
    icon: ScanSearch,
    title: 'See what arrived',
    text: 'Every request shows up as it lands, with its method, headers, query string and body.',
  },
]

const FEATURES: { icon: IconT; title: string; text: string }[] = [
  { icon: Radio, title: 'Live feed', text: 'Requests appear as they arrive. No refreshing, no polling scripts.' },
  { icon: Braces, title: 'Body as sent', text: 'JSON is pretty-printed, form data is decoded, and the raw bytes are always one click away.' },
  { icon: Fingerprint, title: 'Unique UUID URLs', text: 'Each endpoint is a random UUID. Make one per integration, environment or test.' },
  { icon: ShieldCheck, title: 'Headers included', text: 'Check signatures, auth tokens and user agents to see exactly who called and how.' },
  { icon: Clock, title: 'Full history', text: 'Scroll back through earlier calls to compare payloads or see when something changed.' },
  { icon: Mail, title: 'Any method, any type', text: 'GET, POST, PUT, PATCH, DELETE. JSON, XML, form posts or plain text: it’s all captured.' },
]

const FAQ: { q: string; a: string }[] = [
  {
    q: 'What is a callback URL?',
    a: 'Many services tell you about events by sending an HTTP request to a URL you choose: a payment that succeeded, a login that finished, a job that completed. callmeback gives you that URL and shows you every request sent to it.',
  },
  {
    q: 'What does my endpoint reply with?',
    a: 'It answers 200 OK right away, so the sending system treats the delivery as successful and doesn’t keep retrying.',
  },
  {
    q: 'Who can see my requests?',
    a: 'Only you, after you sign in. Anyone who knows the endpoint URL can send to it, which is how callbacks work, but nobody else can read what arrived.',
  },
  {
    q: 'How do I sign in?',
    a: 'Enter your email and we’ll send a one-time code, or continue with your GitHub, Google or Microsoft account. You never create a password.',
  },
  {
    q: 'Can I have more than one endpoint?',
    a: 'Yes. Make one per integration or environment so their traffic stays separate.',
  },
]

const SIGNIN_HREF = '/signin'
const YEAR = new Date().getFullYear()

export function Landing() {
  const origin = typeof window !== 'undefined' ? window.location.origin : ''

  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>

      <header className="nav">
        <div className="container nav-inner">
          <a href="/" className="brand" aria-label="callmeback home">
            <Logo width={28} height={28} />
            <span>callmeback</span>
          </a>
          <nav aria-label="Primary" className="nav-links">
            <a href="#how">How it works</a>
            <a href="#features">Features</a>
            <a href="#faq">FAQ</a>
          </nav>
          <div className="nav-cta">
            <a href={SIGNIN_HREF} className="btn btn-ghost">
              Sign in
            </a>
            <a href={SIGNIN_HREF} className="btn btn-primary btn-sm">
              Get started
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
                Callback & webhook inspector
              </p>
              <h1>
                See exactly what other systems <span className="hl">send you</span>.
              </h1>
              <p className="lead">
                Create an endpoint, paste its URL into any service that sends callbacks, and watch each request arrive with its
                headers, query string and body.
              </p>
              <div className="hero-actions">
                <a href={SIGNIN_HREF} className="btn btn-primary">
                  Create your endpoint
                  <ArrowRight size={18} aria-hidden="true" />
                </a>
                <a href="#how" className="btn btn-outline">
                  How it works
                </a>
              </div>
              <p className="hero-note">Free to start · Sign in with email, GitHub, Google or Microsoft</p>
            </div>
            <div className="hero-demo">
              <InspectorDemo />
            </div>
          </div>
        </section>

        <section id="how" className="section">
          <div className="container">
            <header className="section-head">
              <p className="kicker">How it works</p>
              <h2>From sign-in to your first callback in under a minute</h2>
            </header>
            <ol className="steps">
              {STEPS.map(({ icon: Icon, title, text }, i) => (
                <li key={title} className="step">
                  <div className="step-top">
                    <span className="step-icon">
                      <Icon size={20} aria-hidden="true" />
                    </span>
                    <span className="step-num" aria-hidden="true">
                      0{i + 1}
                    </span>
                  </div>
                  <h3>{title}</h3>
                  <p>{text}</p>
                </li>
              ))}
            </ol>
          </div>
        </section>

        <section className="section section-alt" aria-labelledby="try-title">
          <div className="container split">
            <div>
              <p className="kicker">Your endpoint</p>
              <h2 id="try-title">One URL, anything can call it</h2>
              <p className="section-lead">
                Anything that can make an HTTP request can send to your endpoint, from <code>curl</code> to your payment
                provider’s webhook settings. Whatever arrives shows up in your dashboard.
              </p>
            </div>
            <pre className="terminal" aria-label="Example curl command">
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

        <section id="features" className="section">
          <div className="container">
            <header className="section-head">
              <p className="kicker">Features</p>
              <h2>Everything you need to debug an integration</h2>
            </header>
            <ul className="features">
              {FEATURES.map(({ icon: Icon, title, text }) => (
                <li key={title} className="feature">
                  <span className="feature-icon">
                    <Icon size={20} aria-hidden="true" />
                  </span>
                  <h3>{title}</h3>
                  <p>{text}</p>
                </li>
              ))}
            </ul>
          </div>
        </section>

        <section className="section section-alt" aria-labelledby="signin-title">
          <div className="container signin">
            <div>
              <p className="kicker">Sign in your way</p>
              <h2 id="signin-title">No passwords. Use the account you already have.</h2>
              <p className="section-lead">
                Get a one-time code by email, or continue with GitHub, Google or Microsoft.
              </p>
            </div>
            <div className="providers">
              <a className="provider" href={`${SIGNIN_HREF}?method=email`}>
                <Mail size={20} aria-hidden="true" />
                Continue with email code
              </a>
              <a className="provider" href={`${SIGNIN_HREF}?method=github`}>
                <GithubIcon width={20} height={20} />
                Continue with GitHub
              </a>
              <a className="provider" href={`${SIGNIN_HREF}?method=google`}>
                <GoogleIcon width={20} height={20} />
                Continue with Google
              </a>
              <a className="provider" href={`${SIGNIN_HREF}?method=microsoft`}>
                <MicrosoftIcon width={20} height={20} />
                Continue with Microsoft
              </a>
            </div>
          </div>
        </section>

        <section id="faq" className="section">
          <div className="container">
            <header className="section-head">
              <p className="kicker">FAQ</p>
              <h2>Questions</h2>
            </header>
            <div className="faq">
              {FAQ.map(({ q, a }) => (
                <details key={q}>
                  <summary>{q}</summary>
                  <p>{a}</p>
                </details>
              ))}
            </div>
          </div>
        </section>

        <section className="section">
          <div className="container">
            <div className="cta">
              <h2>Stop guessing what the callback sent</h2>
              <p>Create an endpoint and see your first request in seconds.</p>
              <a href={SIGNIN_HREF} className="btn btn-primary">
                Create your endpoint
                <ArrowRight size={18} aria-hidden="true" />
              </a>
            </div>
          </div>
        </section>
      </main>

      <footer className="footer">
        <div className="container footer-inner">
          <a href="/" className="brand" aria-label="callmeback home">
            <Logo width={22} height={22} />
            <span>callmeback</span>
          </a>
          <p>© {YEAR} callmeback</p>
        </div>
      </footer>
    </>
  )
}
