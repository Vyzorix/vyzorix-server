import { css, cx } from '@emotion/css';
import { useRef, useState } from 'react';
import { Icon, type IconName } from '@vyzorix/ui';
import { useAuthStore } from '@/stores';
import { complianceNoticeText, useCompliancePosture } from '@/hooks/compliance/use-compliance-posture';
import { screenshot, type ScreenshotTopic } from '@/lib/screenshots';
import { AppVersion } from '@/ui/components/shared/app-version';
import { FacebookGlyph } from '@/ui/components/shared/facebook-glyph';
import { VYZORIX_FACEBOOK_LABEL, VYZORIX_FACEBOOK_URL } from '@/lib/social';
import { T, fadeUp, menuFade, pastelRainbow, reduceMotion, softPulse, spin } from './landing-theme';
import { ButtonLink, Container, DeviceFrame, Eyebrow, Heading, IconBadge, Marquee, Reveal, Section, Sparkle } from './landing-ui';

const DOCS_URL = 'https://vyzorix.github.io/documentation/';

type Tone = 'primary' | 'blue' | 'purple' | 'green' | 'amber';

const NAV_LINKS = [
  { label: 'Platform', href: '/#platform' },
  { label: 'How it works', href: '/#how' },
  { label: 'Security', href: '/#security' },
  { label: 'Console', href: '/#console' },
  { label: 'About', href: '/about' },
  { label: 'Docs', href: DOCS_URL },
];

const TECH = ['Go', 'Android', 'ARM64', 'SQLite', 'Turso', 'Docker', 'OpenAPI'];

const FEATURES: Array<{
  icon: IconName;
  tone: Tone;
  title: string;
  body: string;
  topic: ScreenshotTopic;
  fallback?: ScreenshotTopic;
  link: string;
}> = [
  {
    icon: 'smartphone',
    tone: 'purple',
    title: 'Enrol a phone in minutes',
    body: 'Approve a device from the inbox, name it, tag it, and keep its settings and thresholds in one place. One to one hundred phones is the whole estate, and a farm can hold up to five hundred per organisation.',
    topic: 'devices',
    link: 'See the device list',
  },
  {
    icon: 'terminal',
    tone: 'blue',
    title: 'Operate it like a server',
    body: 'Open a real PTY over the relay, run signed commands, and watch CPU, memory, battery, thermal, network and storage samples arrive on the dashboard.',
    topic: 'terminal',
    fallback: 'telemetry',
    link: 'See telemetry',
  },
  {
    icon: 'box',
    tone: 'green',
    title: 'Deploy with a signed pipeline',
    body: 'Declare an app in vyzorix.toml. The CLI builds and publishes an ARM64 artifact, the server signs the rollout, and every device acknowledges it.',
    topic: 'updates',
    link: 'See the pipeline',
  },
];

const ORBIT: Array<{ src?: string; text?: string; label: string }> = [
  { src: '/providers/github.svg', label: 'GitHub' },
  { src: '/providers/gitlab.svg', label: 'GitLab' },
  { src: '/providers/slack.svg', label: 'Slack' },
  { src: '/providers/pagerduty.svg', label: 'PagerDuty' },
  { src: '/providers/opsgenie.svg', label: 'Opsgenie' },
  { text: 'Go', label: 'Go' },
  { text: 'ARM64', label: 'ARM64' },
  { text: 'SQLite', label: 'SQLite' },
];

const PRODUCTS: Array<{ icon: IconName; tone: Tone; title: string; body: string }> = [
  { icon: 'smartphone', tone: 'primary', title: 'Devices', body: 'Enrol, name, tag and retire phones from one list.' },
  { icon: 'terminal', tone: 'blue', title: 'Terminal', body: 'A real PTY over the relay, with recordings and limits.' },
  { icon: 'activity', tone: 'green', title: 'Telemetry', body: 'CPU, memory, battery, thermal, network and storage.' },
  { icon: 'scroll-text', tone: 'amber', title: 'Logs', body: 'Search device and app logs without leaving the console.' },
  { icon: 'bell', tone: 'purple', title: 'Alerts', body: 'Org-scoped rules that page Slack, PagerDuty or Opsgenie.' },
  { icon: 'box', tone: 'primary', title: 'Updates', body: 'Push signed ARM64 artifacts and track acknowledgements.' },
  { icon: 'shield', tone: 'blue', title: 'Permissions', body: 'Scoped grants per device or estate, with an audit trail.' },
  { icon: 'server', tone: 'green', title: 'Provisioning', body: 'Bring a new phone in with a provider and a guide.' },
  { icon: 'key', tone: 'amber', title: 'API keys', body: 'Automate the estate with scoped keys and OpenAPI.' },
];

const TELEMETRY: Array<{ icon: IconName; label: string }> = [
  { icon: 'cpu', label: 'CPU' },
  { icon: 'database', label: 'Memory' },
  { icon: 'power', label: 'Battery' },
  { icon: 'gauge', label: 'Thermal' },
  { icon: 'globe', label: 'Network' },
  { icon: 'hard-drive', label: 'Storage' },
];

const TRUST = ['HMAC-signed commands', 'Step-up MFA', 'Scoped RBAC', 'Audit log'];

const INSIGHTS: Array<{
  tag: string;
  title: string;
  body: string;
  topic: ScreenshotTopic;
  fallback?: ScreenshotTopic;
  href: string;
}> = [
  {
    tag: 'The estate',
    title: 'Why the phone in your drawer is a server',
    body: 'A Debian userspace, a container runtime and a signed control plane, on hardware you already own.',
    topic: 'provisioning',
    fallback: 'devices',
    href: DOCS_URL,
  },
  {
    tag: 'Security',
    title: 'Signed commands, step-up MFA, scoped grants',
    body: 'Every command is HMAC-signed per device. High-risk actions need a fresh proof, not just a session.',
    topic: 'alerts',
    href: DOCS_URL,
  },
  {
    tag: 'Pipeline',
    title: 'From vyzorix.toml to a signed ARM64 artifact',
    body: 'The manifest is the source of truth; the builder cross-compiles, the server signs, the devices acknowledge.',
    topic: 'updates',
    href: DOCS_URL,
  },
];

const FOOTER_COLUMNS: Array<{ title: string; links: Array<[string, string]> }> = [
  {
    title: 'Product',
    links: [
      ['Devices', '/login'],
      ['Terminal', '/login'],
      ['Telemetry', '/login'],
      ['Alerts', '/login'],
      ['Updates', '/login'],
      ['Socials', '/marketing/socials'],
    ],
  },
  {
    title: 'Platform',
    links: [
      ['Android', '#platform'],
      ['ARM64', '#platform'],
      ['Docker', '#platform'],
      ['SQLite / Turso', '#platform'],
      ['OpenAPI', DOCS_URL],
    ],
  },
  {
    title: 'Integrations',
    links: [
      ['GitHub', '/#platform'],
      ['GitLab', '/#platform'],
      ['Slack', '/#platform'],
      ['PagerDuty', '/#platform'],
      ['Opsgenie', '/#platform'],
    ],
  },
  {
    title: 'Resources',
    links: [
      ['Documentation', DOCS_URL],
      ['Guides', DOCS_URL],
      ['Changelog', DOCS_URL],
    ],
  },
  {
    title: 'Company',
    links: [
      ['About', '/about'],
      ['Contact', '/#newsletter'],
      ['Status', '/#console'],
    ],
  },
  {
    title: 'Legal',
    links: [
      ['Terms', '/legal/terms'],
      ['Privacy', '/legal/privacy'],
      ['Cookies', '/legal/cookies'],
      ['Security', '/legal/security'],
    ],
  },
];

function consoleHref(isAuthenticated: boolean) {
  return isAuthenticated ? '/app' : '/login';
}

function startHref(isAuthenticated: boolean) {
  return isAuthenticated ? '/app' : '/get-started';
}

export function TopBar() {
  return (
    <div className={styles.topbar}>
      <Container className={styles.topbarInner}>
        <span className={styles.topbarNote}>Android · Linux · ARM64</span>
        <nav className={styles.topbarNav} aria-label="Utility">
          <a href={DOCS_URL}>Docs</a>
          <a href="/#newsletter">Contact</a>
        </nav>
      </Container>
    </div>
  );
}

export function Navbar() {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const [open, setOpen] = useState(false);
  const href = startHref(isAuthenticated);

  return (
    <header className={styles.navbar}>
      <Container className={styles.navbarInner}>
        <a href="/" className={styles.brand} aria-label="Vyzorix home">
          <img src="/brand/vyzorix_icon_on_light.svg" alt="" width={26} height={26} />
          <span className={styles.brandText}>Vyzorix</span>
        </a>
        <nav className={styles.navLinks} aria-label="Main">
          {NAV_LINKS.map((link) => (
            <a key={link.label} href={link.href} className={styles.navLink}>
              {link.label}
            </a>
          ))}
        </nav>
        <div className={styles.navActions}>
          <a href="/login" className={styles.navSignIn}>
            Sign in
          </a>
          <ButtonLink href={href} size="sm" variant="primary">
            {isAuthenticated ? 'Open console' : 'Get started'}
          </ButtonLink>
          <button
            type="button"
            className={styles.navMenuBtn}
            aria-expanded={open}
            aria-label="Menu"
            onClick={() => setOpen((value) => !value)}
          >
            <Icon name={open ? 'x' : 'menu'} size="lg" />
          </button>
        </div>
      </Container>
      {open ? (
        <div className={styles.mobileMenu}>
          <Container className={styles.mobileMenuInner}>
            {NAV_LINKS.map((link) => (
              <a key={link.label} href={link.href} className={styles.mobileLink} onClick={() => setOpen(false)}>
                {link.label}
              </a>
            ))}
            <a href="/login" className={styles.mobileLink} onClick={() => setOpen(false)}>
              Sign in
            </a>
            <ButtonLink href={href} size="md" variant="primary">
              {isAuthenticated ? 'Open console' : 'Get started'}
            </ButtonLink>
          </Container>
        </div>
      ) : null}
    </header>
  );
}

export function Hero() {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const [copied, setCopied] = useState(false);

  const copy = () => {
    if (typeof navigator === 'undefined' || !navigator.clipboard) return;
    void navigator.clipboard
      .writeText('vyzorix deploy --env lab')
      .then(() => {
        setCopied(true);
        window.setTimeout(() => setCopied(false), 1600);
      })
      .catch(() => undefined);
  };

  return (
    <div className={styles.heroWrap}>
      <section className={styles.hero}>
        <Container>
          <div className={styles.heroInner}>
            <span className={styles.heroFade} style={{ animationDelay: '0ms', display: 'inline-block' }}>
              <Eyebrow>Android device estate</Eyebrow>
            </span>
            <Heading
              as="h1"
              size="display"
              className={cx(styles.heroTitle, styles.heroFade)}
              style={{ animationDelay: '80ms' }}
            >
              Your old phones.
              <br />
              Your own server.
            </Heading>
            <p className={cx(styles.heroLede, styles.heroFade)} style={{ animationDelay: '160ms' }}>
              Vyzorix turns one to one hundred Android phones into a private Linux server estate: enrol a device,
              run signed commands, watch telemetry, and deploy apps — on hardware you already own.
            </p>
            <div className={cx(styles.heroCtas, styles.heroFade)} style={{ animationDelay: '240ms' }}>
              <div className={styles.heroCtaCol}>
                <span className={styles.heroCtaLabel}>Private by default</span>
                <ButtonLink href={startHref(isAuthenticated)} size="lg" variant="primary" icon="arrow-right">
                  {isAuthenticated ? 'Open the console' : 'Get started free'}
                </ButtonLink>
              </div>
              <div className={styles.heroCtaCol}>
                <span className={styles.heroCtaLabel}>One to one hundred phones</span>
                <ButtonLink href="#how" size="lg" variant="secondary">
                  See how it works
                </ButtonLink>
              </div>
            </div>
            <div className={cx(styles.command, styles.heroFade)} style={{ animationDelay: '320ms' }}>
              <span className={styles.commandIcon}>
                <Sparkle />
              </span>
              <span className={styles.commandTitle}>Quick start</span>
              <span className={styles.commandDivider} />
              <code className={styles.commandCode}>vyzorix deploy --env lab</code>
              <button type="button" className={styles.commandCopy} onClick={copy} aria-label="Copy command">
                <Icon name={copied ? 'check' : 'copy'} size="md" />
              </button>
            </div>
          </div>
        </Container>
        <Container className={styles.heroStrip}>
          <span className={styles.heroStripLabel}>Built with</span>
          <Marquee duration={34} gap={48}>
            {TECH.map((tech) => (
              <span key={tech} className={styles.tech}>
                {tech}
              </span>
            ))}
          </Marquee>
        </Container>
      </section>
    </div>
  );
}

export function AlternatingFeatures() {
  return (
    <Section id="how">
      <Container>
        <Reveal>
          <div className={styles.sectionHead}>
            <Eyebrow>How it works</Eyebrow>
            <Heading size="xl">From the drawer to the datacenter.</Heading>
            <p>
              Three moves: bring a phone in, operate it like a server, then ship to the whole estate.
              The console keeps the state; the server keeps the signatures.
            </p>
          </div>
        </Reveal>
        <div className={styles.featureRows}>
          {FEATURES.map((feature, index) => (
            <Reveal key={feature.title} delay={index * 80}>
              <div className={cx(styles.featureRow, index % 2 === 1 && styles.featureRowReverse)}>
                <div className={styles.featureText}>
                  <IconBadge name={feature.icon} tone={feature.tone} />
                  <Heading as="h3" size="lg">
                    {feature.title}
                  </Heading>
                  <p>{feature.body}</p>
                  <ButtonLink href="#console" variant="link" icon="arrow-right">
                    {feature.link}
                  </ButtonLink>
                </div>
                <div className={cx(styles.featureFrame, frameClass(feature.tone))}>
                  <DeviceFrame
                    src={
                      screenshot(feature.topic) ??
                      (feature.fallback ? screenshot(feature.fallback) : undefined)
                    }
                    alt={feature.title}
                  />
                </div>
              </div>
            </Reveal>
          ))}
        </div>
      </Container>
    </Section>
  );
}

function Orbit() {
  return (
    <div className={styles.orbitBg} aria-hidden="true">
      <div className={styles.orbitField}>
        {[5, 12, 19, 26, 33].map((inset) => (
          <span key={inset} className={styles.orbitRing} style={{ inset: `${inset}%` }} />
        ))}
        <div className={styles.orbitSpin}>
          {ORBIT.map((item, index) => {
            const angle = (360 / ORBIT.length) * index;
            return (
              <div
                key={item.label}
                className={styles.orbitNode}
                style={{ transform: `rotate(${angle}deg) translateX(var(--vyz-orbit-radius))` }}
              >
                <div className={styles.orbitCounter} style={{ transform: `rotate(-${angle}deg)` }}>
                  <div className={styles.orbitAnti}>
                    <span className={styles.orbitChip}>
                      {item.src ? <img src={item.src} alt="" loading="lazy" /> : <b>{item.text}</b>}
                    </span>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

export function OrbitSection() {
  return (
    <Section id="platform" tone="canvas" className={styles.orbitSection} ariaLabel="Integrations">
      <Orbit />
      <div className={styles.orbitClear} aria-hidden="true" />
      <Container className={styles.orbitContent}>
        <Reveal>
          <Eyebrow>Integrations</Eyebrow>
          <Heading size="xl">Plays well with your stack.</Heading>
          <p>
            Connect the tools you already use. Vyzorix signs the commands; your git host, alert
            channel and container runtime keep doing the work.
          </p>
          <div className={styles.orbitActions}>
            <ButtonLink href="#console" variant="primary" icon="arrow-right">
              See the console
            </ButtonLink>
            <ButtonLink href={DOCS_URL} variant="secondary">
              Read the docs
            </ButtonLink>
          </div>
        </Reveal>
      </Container>
    </Section>
  );
}

export function ProductGrid() {
  return (
    <Section id="console">
      <Container>
        <Reveal>
          <div className={styles.sectionHead}>
            <Eyebrow>The console</Eyebrow>
            <Heading size="xl">One console. The whole estate.</Heading>
            <p>
              Devices, terminal, telemetry, logs, alerts, updates, permissions and provisioning — one
              surface, one audit trail, no stitching five tools together.
            </p>
          </div>
        </Reveal>
        <Reveal delay={80}>
          <div className={styles.productShot}>
            <DeviceFrame src={screenshot('devices')} alt="The Vyzorix device console" size="large" />
          </div>
        </Reveal>
        <div className={styles.productGrid}>
          {PRODUCTS.map((product, index) => (
            <Reveal key={product.title} delay={index * 35} className={styles.fill}>
              <a href={consoleHref(false)} className={styles.productCard}>
                <IconBadge name={product.icon} tone={product.tone} />
                <h3>{product.title}</h3>
                <p>{product.body}</p>
                <span className={styles.productArrow}>
                  <Icon name="arrow-right" size="sm" />
                </span>
              </a>
            </Reveal>
          ))}
        </div>
        <Reveal delay={60}>
          <div className={styles.telemetryRow}>
            {TELEMETRY.map((item) => (
              <span key={item.label} className={styles.telemetryChip}>
                <Icon name={item.icon} size="sm" />
                {item.label}
              </span>
            ))}
          </div>
          <div className={styles.trustRow} id="security">
            {TRUST.map((item) => (
              <span key={item} className={styles.trustItem}>
                <Icon name="check-circle" size="md" />
                {item}
              </span>
            ))}
          </div>
        </Reveal>
      </Container>
    </Section>
  );
}

export function DemoBand() {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);

  return (
    <Section tone="canvas">
      <Container>
        <div className={styles.demoGrid}>
          <Reveal>
            <div className={styles.demoText}>
              <Eyebrow>Live preview</Eyebrow>
              <Heading size="xl">See it in action.</Heading>
              <p>
                The console is a real control surface, not a marketing mock. Device rows, signed
                commands, telemetry and alerts, all in one place.
              </p>
              <ButtonLink href={consoleHref(isAuthenticated)} size="lg" variant="primary" icon="arrow-right">
                Open the console
              </ButtonLink>
            </div>
          </Reveal>
          <Reveal delay={100}>
            <div className={styles.demoShot}>
              <div className={styles.demoDevice}>
                <DeviceFrame
                  src={screenshot('telemetry') ?? screenshot('terminal')}
                  alt="Vyzorix telemetry dashboard"
                />
                <span className={styles.demoBadge}>
                  <span className={styles.demoDot} /> Live preview
                </span>
              </div>
            </div>
          </Reveal>
        </div>
      </Container>
    </Section>
  );
}

export function InsightsCarousel() {
  const track = useRef<HTMLDivElement>(null);

  const scroll = (direction: number) => {
    track.current?.scrollBy({ left: direction * 360, behavior: 'smooth' });
  };

  return (
    <Section>
      <Container>
        <div className={styles.carouselHead}>
          <div>
            <Eyebrow>Field notes</Eyebrow>
            <Heading size="xl">Read before you enrol.</Heading>
          </div>
          <div className={styles.carouselArrows}>
            <button type="button" onClick={() => scroll(-1)} aria-label="Previous">
              <Icon name="arrow-left" size="md" />
            </button>
            <button type="button" onClick={() => scroll(1)} aria-label="Next">
              <Icon name="arrow-right" size="md" />
            </button>
          </div>
        </div>
      </Container>
      <div className={styles.carouselTrack} ref={track}>
        {INSIGHTS.map((card) => (
          <a key={card.title} href={card.href} className={styles.insightCard}>
            <div className={styles.insightShot}>
              <DeviceFrame
                src={
                  screenshot(card.topic) ??
                  (card.fallback ? screenshot(card.fallback) : undefined)
                }
                alt={card.title}
                size="compact"
              />
            </div>
            <div className={styles.insightBody}>
              <span className={styles.insightTag}>{card.tag}</span>
              <h3>{card.title}</h3>
              <p>{card.body}</p>
              <span className={styles.insightLink}>
                Read more <Icon name="arrow-right" size="sm" />
              </span>
            </div>
          </a>
        ))}
      </div>
    </Section>
  );
}

export function Manifesto() {
  return (
    <Section tone="soft">
      <Container>
        <Reveal>
          <div className={styles.manifesto}>
            <img src="/brand/vyzorix_icon_on_light.svg" alt="" width={44} height={44} />
            <blockquote>“Your data stays on your hardware. Every command is signed. The estate is yours.”</blockquote>
            <p>The Vyzorix principle</p>
          </div>
        </Reveal>
      </Container>
    </Section>
  );
}

export function Community() {
  return (
    <Section id="open-source">
      <Container>
        <div className={styles.communityGrid}>
          <Reveal>
            <div className={styles.communityText}>
              <Eyebrow>Private by design</Eyebrow>
              <Heading size="xl">Built for the phones you already own.</Heading>
              <p>
                Vyzorix keeps the estate on your hardware and the control plane in one console.
                Enrol a device, sign every command, and keep the audit trail.
              </p>
              <div className={styles.communityActions}>
                <ButtonLink href="/#console" variant="primary" icon="arrow-right">
                  See the console
                </ButtonLink>
                <ButtonLink href={DOCS_URL} variant="secondary">
                  Read the docs
                </ButtonLink>
              </div>
              <div className={styles.communityMeta}>
                <span>Private by default</span>
                <span>·</span>
                <span>Signed commands</span>
                <span>·</span>
                <span>Your hardware</span>
              </div>
            </div>
          </Reveal>
          <Reveal delay={100}>
            <div className={styles.communityShot}>
              <DeviceFrame
                src={screenshot('alerts') ?? screenshot('devices')}
                alt="The Vyzorix alert console"
                size="large"
              />
            </div>
          </Reveal>
        </div>
      </Container>
    </Section>
  );
}

export function PreFooter() {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);

  return (
    <section className={styles.preFooter}>
      <div className={styles.preFooterGlow} aria-hidden="true" />
      <Container>
        <Reveal>
          <Heading size="display" className={styles.preFooterTitle}>
            Bring your own phones.
          </Heading>
          <p className={styles.preFooterLede}>
            Vyzorix runs on the estate you already own. Enrol one to one hundred Android phones and get a
            private Linux server estate with one console and one audit trail.
          </p>
          <div className={styles.preFooterActions}>
            <ButtonLink href={startHref(isAuthenticated)} size="lg" variant="primary" icon="arrow-right">
              {isAuthenticated ? 'Open the console' : 'Get started free'}
            </ButtonLink>
            <ButtonLink href={DOCS_URL} size="lg" variant="secondary" className={styles.preFooterSecondary}>
              Read the docs
            </ButtonLink>
          </div>
        </Reveal>
        <Reveal delay={120}>
          <div className={styles.preFooterShot}>
            <DeviceFrame src={screenshot('devices')} alt="The Vyzorix device console" size="large" />
          </div>
        </Reveal>
      </Container>
    </section>
  );
}

export function Newsletter() {
  const [email, setEmail] = useState('');
  const [done, setDone] = useState(false);

  return (
    <Section id="newsletter">
      <Container>
        <div className={styles.newsletterGrid}>
          <div className={styles.newsletterCard}>
            <Heading size="lg">Still have questions?</Heading>
            <p>Read the docs, contact the team, or explore the console. The docs are the contract.</p>
            <div className={styles.newsletterActions}>
              <ButtonLink href={DOCS_URL} variant="link" icon="arrow-right">
                Read the docs
              </ButtonLink>
              <ButtonLink href="/#console" variant="link" icon="arrow-right">
                See the console
              </ButtonLink>
            </div>
          </div>
          <div className={styles.newsletterCard}>
            <Heading size="lg">Get every update</Heading>
            <p>Release notes and field notes. No noise.</p>
            {done ? (
              <p className={styles.newsletterDone}>
                <Icon name="check-circle" size="md" /> You are on the list.
              </p>
            ) : (
              <form
                className={styles.newsletterForm}
                onSubmit={(event) => {
                  event.preventDefault();
                  if (email.trim()) setDone(true);
                }}
              >
                <input
                  type="email"
                  required
                  placeholder="you@example.com"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                  aria-label="Email address"
                />
                <ButtonLink type="submit" variant="primary">
                  Subscribe
                </ButtonLink>
              </form>
            )}
            <span className={styles.newsletterNote}>By subscribing you agree to the privacy policy.</span>
          </div>
        </div>
      </Container>
    </Section>
  );
}

/**
 * States the deployment's compliance posture. It renders nothing until the public
 * endpoint answers, so a static host or an unreachable API leaves no gap.
 */
function ComplianceNotice() {
  const posture = useCompliancePosture();
  if (!posture.data) return null;

  return (
    <p className={styles.footerCompliance} role="note">
      {complianceNoticeText(posture.data)}
    </p>
  );
}

export function Footer() {
  return (
    <footer className={styles.footer}>
      <Container>
        <div className={styles.footerTop}>
          <div className={styles.footerBrand}>
            <span className={styles.footerBrandName}>
              <img src="/brand/vyzorix_icon_on_light.svg" alt="" width={24} height={24} />
              Vyzorix
            </span>
            <p>A private control plane for a small Android device estate.</p>
            <div className={styles.footerSocial}>
              <a href="/#newsletter" aria-label="Contact">
                <Icon name="mail" size="md" />
              </a>
              <a href={DOCS_URL} aria-label="Documentation">
                <Icon name="book-open" size="md" />
              </a>
            </div>
            <a
              className={styles.footerFollow}
              href={VYZORIX_FACEBOOK_URL}
              target="_blank"
              rel="noreferrer"
              aria-label={VYZORIX_FACEBOOK_LABEL}
            >
              <FacebookGlyph size={18} />
              <span>{VYZORIX_FACEBOOK_LABEL}</span>
            </a>
          </div>
          <div className={styles.footerCols}>
            {FOOTER_COLUMNS.map((column) => (
              <div key={column.title} className={styles.footerCol}>
                <h4>{column.title}</h4>
                <ul>
                  {column.links.map(([label, href]) => (
                    <li key={label}>
                      <a href={href}>{label}</a>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        </div>
        <ComplianceNotice />
        <div className={styles.footerBottom}>
          <span>© {new Date().getFullYear()} Vyzorix · All rights reserved</span>
          <span className={styles.footerBottomMeta}>
            <span>For personal use. Not advised for production; no security guarantee for exposed apps.</span>
            <span aria-hidden="true">·</span>
            <AppVersion />
          </span>
        </div>
      </Container>
    </footer>
  );
}

function frameClass(tone: Tone) {
  switch (tone) {
    case 'blue':
      return styles.featureFrame_blue;
    case 'green':
      return styles.featureFrame_green;
    case 'amber':
      return styles.featureFrame_amber;
    case 'primary':
      return styles.featureFrame_primary;
    default:
      return styles.featureFrame_purple;
  }
}

const styles = {
  topbar: css({ background: T.color.white, borderBottom: `1px solid ${T.color.borderSoft}` }),
  topbarInner: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    height: T.topbarHeight,
    fontSize: 11,
    color: T.color.gray600,
    '@media (max-width: 720px)': { display: 'none' },
  }),
  topbarNote: css({ letterSpacing: '0.02em' }),
  topbarNav: css({
    display: 'flex',
    alignItems: 'center',
    gap: 18,
    '& a': { color: T.color.gray600, textDecoration: 'none', '&:hover': { color: T.color.black } },
  }),

  navbar: css({
    position: 'sticky',
    top: 0,
    zIndex: 50,
    background: 'rgba(255,255,255,.92)',
    backdropFilter: 'blur(10px)',
    borderBottom: `1px solid ${T.color.borderSoft}`,
  }),
  navbarInner: css({ display: 'flex', alignItems: 'center', gap: 24, height: 60 }),
  brand: css({ display: 'flex', alignItems: 'center', gap: 8, textDecoration: 'none', flexShrink: 0 }),
  brandText: css({
    fontFamily: T.fontHeading,
    fontSize: 20,
    fontWeight: 600,
    letterSpacing: '-0.02em',
    color: '#171717',
  }),
  navLinks: css({
    display: 'flex',
    alignItems: 'center',
    gap: 4,
    flex: 1,
    '@media (max-width: 1080px)': { display: 'none' },
  }),
  navLink: css({
    padding: '0 12px',
    height: 60,
    display: 'inline-flex',
    alignItems: 'center',
    fontSize: 13,
    fontWeight: 500,
    letterSpacing: '-0.13px',
    color: T.color.gray600,
    textDecoration: 'none',
    transition: 'color .15s',
    '&:hover': { color: T.color.black },
  }),
  navActions: css({ display: 'flex', alignItems: 'center', gap: 12, marginLeft: 'auto' }),
  navGithub: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 6,
    fontSize: 13,
    fontWeight: 500,
    color: T.color.gray700,
    textDecoration: 'none',
    '@media (max-width: 1080px)': { display: 'none' },
    '&:hover': { color: T.color.black },
  }),
  navSignIn: css({
    fontSize: 13,
    fontWeight: 500,
    color: T.color.gray700,
    textDecoration: 'none',
    padding: '0 8px',
    '&:hover': { color: T.color.black },
    '@media (max-width: 720px)': { display: 'none' },
  }),
  navMenuBtn: css({
    display: 'none',
    alignItems: 'center',
    justifyContent: 'center',
    width: 36,
    height: 36,
    border: `1px solid ${T.color.border}`,
    borderRadius: T.radius.md,
    background: T.color.white,
    color: T.color.gray700,
    cursor: 'pointer',
    '@media (max-width: 1080px)': { display: 'inline-flex' },
  }),
  mobileMenu: css({
    borderTop: `1px solid ${T.color.borderSoft}`,
    background: T.color.white,
    animationName: menuFade,
    animationDuration: '.2s',
    animationTimingFunction: 'ease-out',
    animationFillMode: 'both',
    [reduceMotion]: { animation: 'none' },
  }),
  mobileMenuInner: css({ display: 'flex', flexDirection: 'column', gap: 4, paddingTop: 12, paddingBottom: 16 }),
  mobileLink: css({
    padding: '10px 0',
    fontSize: 15,
    fontWeight: 500,
    color: T.color.gray800,
    textDecoration: 'none',
    borderBottom: `1px solid ${T.color.borderSoft}`,
  }),

  heroWrap: css({ background: pastelRainbow }),
  hero: css({ padding: '48px 0 0', overflow: 'hidden' }),
  heroInner: css({ maxWidth: T.heroMax, margin: '0 auto', textAlign: 'center' }),
  heroFade: css({
    animationName: fadeUp,
    animationDuration: '.7s',
    animationTimingFunction: 'cubic-bezier(.22,.61,.36,1)',
    animationFillMode: 'both',
    [reduceMotion]: { animation: 'none' },
  }),
  heroTitle: css({ marginTop: 12 }),
  heroLede: css({
    maxWidth: 720,
    margin: '16px auto 0',
    fontSize: 'clamp(1rem, 1.6vw, 1.25rem)',
    lineHeight: 1.6,
    color: T.color.muted,
  }),
  heroCtas: css({
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'flex-start',
    justifyContent: 'center',
    gap: 32,
    marginTop: 32,
    '@media (max-width: 640px)': { flexDirection: 'column', alignItems: 'center', gap: 20 },
  }),
  heroCtaCol: css({ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 8 }),
  heroCtaLabel: css({ fontSize: 16, fontWeight: 600, letterSpacing: '-0.01em', color: T.color.black }),
  command: css({
    display: 'flex',
    alignItems: 'center',
    gap: 12,
    width: '100%',
    maxWidth: 760,
    margin: '32px auto 0',
    padding: '12px 14px',
    background: T.color.white,
    border: '1.5px solid rgba(255,183,29,0)',
    borderRadius: T.radius.lg,
    boxShadow: '0 0 20.422px 0 rgba(255,141,54,.4)',
    transition: 'border-color .2s',
    '&:focus-within': { borderColor: 'rgba(255,183,29,.55)' },
  }),
  commandIcon: css({ color: T.color.accent, display: 'inline-flex' }),
  commandTitle: css({ fontFamily: T.fontHeading, fontSize: 18, fontWeight: 600, color: T.color.black, whiteSpace: 'nowrap' }),
  commandDivider: css({ width: 1, height: 24, background: T.color.border, flexShrink: 0 }),
  commandCode: css({
    flex: 1,
    minWidth: 0,
    fontFamily: T.fontMono,
    fontSize: 13,
    color: T.color.gray800,
    whiteSpace: 'nowrap',
    overflow: 'hidden',
    textOverflow: 'ellipsis',
  }),
  commandCopy: css({
    display: 'grid',
    placeItems: 'center',
    width: 32,
    height: 32,
    borderRadius: '50%',
    border: 'none',
    background: T.color.primarySoft,
    color: T.color.primary,
    cursor: 'pointer',
    flexShrink: 0,
    transition: 'background .2s',
    '&:hover': { background: T.color.primarySoftBorder },
  }),
  heroStrip: css({
    display: 'flex',
    alignItems: 'center',
    gap: 24,
    marginTop: 40,
    paddingTop: 20,
    paddingBottom: 20,
    borderTop: '1px solid rgba(0,0,0,.06)',
  }),
  heroStripLabel: css({ fontSize: 12, fontWeight: 600, letterSpacing: '0.08em', textTransform: 'uppercase', color: T.color.gray600, flexShrink: 0 }),
  tech: css({ fontFamily: T.fontHeading, fontSize: 16, fontWeight: 600, color: T.color.gray500, whiteSpace: 'nowrap' }),

  sectionHead: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: 14,
    maxWidth: 820,
    margin: '0 auto 40px',
    textAlign: 'center',
    '& p': { margin: 0, maxWidth: 680, fontSize: 16, lineHeight: 1.65, color: T.color.body },
  }),

  featureRows: css({ display: 'flex', flexDirection: 'column', gap: 64 }),
  featureRow: css({
    display: 'grid',
    gridTemplateColumns: '1fr 1fr',
    alignItems: 'center',
    gap: 48,
    '@media (max-width: 900px)': { gridTemplateColumns: '1fr', gap: 24 },
  }),
  featureRowReverse: css({ '& > :first-child': { order: 2 }, '@media (max-width: 900px)': { '& > :first-child': { order: 0 } } }),
  featureText: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 14,
    '& p': { margin: 0, fontSize: 16, lineHeight: 1.65, color: T.color.body },
  }),
  featureFrame: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: '100%',
    minHeight: 360,
    borderRadius: T.radius.xxl,
    border: '1px solid transparent',
    padding: 32,
    '@media (max-width: 640px)': { padding: 20, minHeight: 260 },
  }),
  featureFrame_primary: css({ background: T.color.primarySoft, borderColor: T.color.primarySoftBorder }),
  featureFrame_blue: css({ background: T.color.blue100, borderColor: T.color.blue300 }),
  featureFrame_purple: css({ background: T.color.purple100, borderColor: T.color.purple300 }),
  featureFrame_green: css({ background: T.color.green100, borderColor: T.color.green300 }),
  featureFrame_amber: css({ background: '#fff4d6', borderColor: T.color.amber200 }),
  featureShot: css({
    display: 'block',
    width: '100%',
    height: '100%',
    objectFit: 'cover',
    objectPosition: 'top left',
    borderRadius: '12px 0 0 0',
    boxShadow: '0 12px 40px rgba(16,24,40,.16)',
  }),

  orbitSection: css({ position: 'relative', overflow: 'hidden', minHeight: 640, display: 'flex', alignItems: 'center' }),
  orbitBg: css({
    position: 'absolute',
    inset: 0,
    pointerEvents: 'none',
    maskImage: 'linear-gradient(to bottom, transparent 0%, black 36%, black 64%, transparent 100%)',
    WebkitMaskImage: 'linear-gradient(to bottom, transparent 0%, black 36%, black 64%, transparent 100%)',
  }),
  orbitField: css({
    position: 'absolute',
    top: '50%',
    left: '50%',
    width: 1800,
    height: 1800,
    marginLeft: -900,
    marginTop: -900,
    '--vyz-orbit-radius': '300px',
    '@media (max-width: 900px)': { width: 1200, height: 1200, marginLeft: -600, marginTop: -600, '--vyz-orbit-radius': '200px' },
    '@media (max-width: 640px)': { width: 900, height: 900, marginLeft: -450, marginTop: -450, '--vyz-orbit-radius': '150px' },
  }),
  orbitRing: css({ position: 'absolute', borderRadius: '50%', border: '1px solid rgba(0,0,0,.06)' }),
  orbitSpin: css({
    position: 'absolute',
    top: '50%',
    left: '50%',
    width: 0,
    height: 0,
    animation: `${spin} 85s linear infinite`,
    [reduceMotion]: { animation: 'none' },
  }),
  orbitNode: css({ position: 'absolute', top: 0, left: 0, width: 0, height: 0 }),
  orbitCounter: css({ position: 'absolute', top: 0, left: 0, width: 0, height: 0 }),
  orbitAnti: css({
    position: 'absolute',
    top: 0,
    left: 0,
    width: 56,
    height: 56,
    marginLeft: -28,
    marginTop: -28,
    animation: `${spin} 85s linear infinite reverse`,
    [reduceMotion]: { animation: 'none' },
  }),
  orbitChip: css({
    display: 'grid',
    placeItems: 'center',
    width: 56,
    height: 56,
    borderRadius: '50%',
    background: T.color.white,
    border: '1px solid rgba(0,0,0,.06)',
    boxShadow: '0 1px 2px rgba(0,0,0,.08)',
    '& img': { width: 28, height: 28, objectFit: 'contain' },
    '& b': { fontSize: 12, fontWeight: 700, color: T.color.gray700 },
  }),
  orbitContent: css({
    position: 'relative',
    zIndex: 1,
    maxWidth: 720,
    textAlign: 'center',
    '& p': { margin: '14px auto 0', maxWidth: 620, fontSize: 16, lineHeight: 1.65, color: T.color.body },
  }),
  orbitClear: css({
    position: 'absolute',
    top: '50%',
    left: '50%',
    width: 980,
    height: 460,
    transform: 'translate(-50%, -50%)',
    background:
      'radial-gradient(ellipse at center, #f4f4f6 0%, #f4f4f6 55%, rgba(244,244,246,0) 78%)',
    pointerEvents: 'none',
    zIndex: 0,
    '@media (max-width: 640px)': { width: 640, height: 380 },
  }),
  orbitActions: css({ display: 'flex', flexWrap: 'wrap', justifyContent: 'center', gap: 12, marginTop: 24 }),

  screenshotFrame: css({
    overflow: 'hidden',
    borderRadius: T.radius.xl,
    border: `1px solid ${T.color.gray200}`,
    background: T.color.gray950,
    boxShadow: '0 24px 60px rgba(16,24,40,.16)',
  }),
  productShot: css({ display: 'flex', justifyContent: 'center', marginTop: 8 }),
  browserBar: css({
    display: 'flex',
    alignItems: 'center',
    gap: 8,
    padding: '10px 14px',
    background: '#1f1f22',
    borderBottom: '1px solid rgba(255,255,255,.08)',
  }),
  browserDot: css({ width: 9, height: 9, borderRadius: '50%', background: 'rgba(255,255,255,.24)' }),
  browserTitle: css({ marginLeft: 8, fontSize: 12, color: 'rgba(255,255,255,.6)' }),
  screenshot: css({ display: 'block', width: '100%', height: 'auto' }),

  productGrid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
    gap: 16,
    marginTop: 32,
    '@media (max-width: 1024px)': { gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' },
    '@media (max-width: 640px)': { gridTemplateColumns: '1fr' },
  }),
  fill: css({ height: '100%' }),
  productCard: css({
    position: 'relative',
    display: 'flex',
    flexDirection: 'column',
    gap: 10,
    height: '100%',
    padding: 24,
    border: `1px solid ${T.color.gray200}`,
    borderRadius: T.radius.xl,
    background: T.color.white,
    textDecoration: 'none',
    color: 'inherit',
    transition: 'border-color .2s, box-shadow .2s, transform .2s',
    '&:hover': { borderColor: T.color.primarySoftBorder, boxShadow: '0 10px 30px rgba(16,24,40,.08)', transform: 'translateY(-2px)' },
    '&:hover span[data-arrow]': { color: T.color.primary, transform: 'translateX(2px)' },
    '& h3': { margin: '6px 0 0', fontFamily: T.fontHeading, fontSize: 18, fontWeight: 600, color: T.color.black },
    '& p': { margin: 0, fontSize: 14, lineHeight: 1.55, color: T.color.body },
    [reduceMotion]: { transition: 'none', '&:hover': { transform: 'none' } },
  }),
  productArrow: css({
    position: 'absolute',
    top: 20,
    right: 20,
    color: T.color.gray400,
    transition: 'color .2s, transform .2s',
  }),

  telemetryRow: css({ display: 'flex', flexWrap: 'wrap', justifyContent: 'center', gap: 8, marginTop: 40 }),
  telemetryChip: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 6,
    padding: '8px 12px',
    border: `1px solid ${T.color.gray200}`,
    borderRadius: 999,
    background: T.color.gray50,
    fontSize: 13,
    color: T.color.gray700,
  }),
  trustRow: css({ display: 'flex', flexWrap: 'wrap', justifyContent: 'center', gap: 24, marginTop: 24 }),
  trustItem: css({ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13, fontWeight: 500, color: T.color.gray700, '& svg': { color: T.color.primary } }),

  demoGrid: css({
    display: 'grid',
    gridTemplateColumns: '1fr 1.1fr',
    alignItems: 'center',
    gap: 48,
    '@media (max-width: 900px)': { gridTemplateColumns: '1fr', gap: 28 },
  }),
  demoShot: css({ display: 'flex', justifyContent: 'center' }),
  demoDevice: css({ position: 'relative', display: 'inline-flex' }),
  demoText: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: 14,
    '& p': { margin: 0, fontSize: 16, lineHeight: 1.65, color: T.color.body },
    '& a': { marginTop: 6 },
  }),
  demoFrame: css({
    position: 'relative',
    overflow: 'hidden',
    borderRadius: T.radius.xxl,
    border: `1px solid ${T.color.gray200}`,
    background: T.color.gray950,
    boxShadow: '0 24px 60px rgba(16,24,40,.18)',
    '& img': { display: 'block', width: '100%', height: 'auto' },
  }),
  demoBadge: css({
    position: 'absolute',
    top: 14,
    left: 14,
    display: 'inline-flex',
    alignItems: 'center',
    gap: 6,
    padding: '5px 10px',
    borderRadius: 999,
    background: 'rgba(23,23,28,.78)',
    color: T.color.onDark,
    fontSize: 11,
    fontWeight: 600,
    letterSpacing: '0.04em',
    textTransform: 'uppercase',
    backdropFilter: 'blur(6px)',
  }),
  demoDot: css({
    width: 7,
    height: 7,
    borderRadius: '50%',
    background: T.color.green300,
    animationName: softPulse,
    animationDuration: '2s',
    animationTimingFunction: 'ease-in-out',
    animationIterationCount: 'infinite',
    [reduceMotion]: { animation: 'none' },
  }),

  carouselHead: css({ display: 'flex', alignItems: 'flex-end', justifyContent: 'space-between', gap: 24, marginBottom: 24 }),
  carouselArrows: css({
    display: 'flex',
    gap: 8,
    '& button': {
      display: 'grid',
      placeItems: 'center',
      width: 40,
      height: 40,
      borderRadius: '50%',
      border: `1px solid ${T.color.gray300}`,
      background: T.color.white,
      color: T.color.gray700,
      cursor: 'pointer',
      transition: 'border-color .2s, color .2s',
      '&:hover': { borderColor: T.color.primary, color: T.color.primary },
    },
  }),
  carouselTrack: css({
    display: 'flex',
    gap: 16,
    overflowX: 'auto',
    scrollSnapType: 'x mandatory',
    padding: '8px 24px 24px',
    scrollbarWidth: 'none',
    '&::-webkit-scrollbar': { display: 'none' },
    '@media (min-width: 1328px)': {
      paddingLeft: 'calc((100vw - 1280px) / 2 + 24px)',
      paddingRight: 'calc((100vw - 1280px) / 2 + 24px)',
    },
  }),
  insightCard: css({
    display: 'flex',
    flexDirection: 'column',
    minWidth: 340,
    maxWidth: 340,
    scrollSnapAlign: 'start',
    border: `1px solid ${T.color.gray200}`,
    borderRadius: T.radius.xl,
    overflow: 'hidden',
    background: T.color.white,
    textDecoration: 'none',
    color: 'inherit',
    transition: 'box-shadow .2s, transform .2s',
    '&:hover': { boxShadow: '0 12px 30px rgba(16,24,40,.1)', transform: 'translateY(-2px)' },
    '& > img': { display: 'block', width: '100%', height: 180, objectFit: 'cover', objectPosition: 'top left' },
    '@media (max-width: 520px)': { minWidth: 280, maxWidth: 280 },
    [reduceMotion]: { transition: 'none', '&:hover': { transform: 'none' } },
  }),
  insightBody: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 8,
    padding: 20,
    '& h3': { margin: 0, fontFamily: T.fontHeading, fontSize: 18, fontWeight: 600, lineHeight: 1.3, color: T.color.black },
    '& p': { margin: 0, fontSize: 14, lineHeight: 1.55, color: T.color.body },
  }),
  insightShot: css({
    display: 'flex',
    justifyContent: 'center',
    padding: '16px 16px 0',
    background: T.color.gray50,
  }),
  insightTag: css({ fontSize: 11, fontWeight: 700, letterSpacing: '0.1em', textTransform: 'uppercase', color: T.color.primary }),
  insightLink: css({ display: 'inline-flex', alignItems: 'center', gap: 6, marginTop: 4, fontSize: 14, fontWeight: 600, color: T.color.link }),

  manifesto: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: 20,
    textAlign: 'center',
    '& blockquote': {
      margin: 0,
      maxWidth: 900,
      fontFamily: T.fontHeading,
      fontSize: 'clamp(1.5rem, 3vw, 2.5rem)',
      fontWeight: 500,
      lineHeight: 1.25,
      letterSpacing: '-0.025em',
      color: T.color.black,
    },
    '& p': { margin: 0, fontSize: 12, fontWeight: 600, letterSpacing: '0.1em', textTransform: 'uppercase', color: T.color.gray600 },
  }),

  communityGrid: css({
    display: 'grid',
    gridTemplateColumns: '1fr 1fr',
    alignItems: 'center',
    gap: 56,
    '@media (max-width: 900px)': { gridTemplateColumns: '1fr', gap: 28 },
  }),
  communityShot: css({ display: 'flex', justifyContent: 'center' }),
  communityText: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: 14,
    '& p': { margin: 0, fontSize: 16, lineHeight: 1.65, color: T.color.body },
  }),
  communityActions: css({ display: 'flex', flexWrap: 'wrap', gap: 12, marginTop: 24 }),
  communityMeta: css({ display: 'flex', flexWrap: 'wrap', gap: 8, marginTop: 18, fontSize: 13, color: T.color.gray600 }),
  collage: css({
    display: 'grid',
    gridTemplateColumns: '1.15fr 1fr',
    gridTemplateRows: '1fr 1fr',
    gap: 12,
    '& img': { display: 'block', width: '100%', height: '100%', objectFit: 'cover', objectPosition: 'top left', borderRadius: T.radius.lg, border: `1px solid ${T.color.gray200}` },
    '@media (max-width: 520px)': { gridTemplateColumns: '1fr', gridTemplateRows: 'auto' },
  }),
  collageA: css({ gridRow: 'span 2', minHeight: 320, '@media (max-width: 520px)': { gridRow: 'auto' } }),
  collageB: css({ minHeight: 150 }),
  collageC: css({ minHeight: 150 }),

  preFooter: css({
    position: 'relative',
    overflow: 'hidden',
    background: T.color.gray950,
    color: T.color.onDark,
    padding: '80px 0 0',
  }),
  preFooterGlow: css({
    position: 'absolute',
    inset: 0,
    background: 'radial-gradient(60% 60% at 50% 0%, rgba(139,30,63,.55) 0%, rgba(23,23,28,0) 70%)',
    pointerEvents: 'none',
  }),
  preFooterTitle: css({
    position: 'relative',
    color: T.color.white,
    textAlign: 'center',
    '&&': { color: T.color.white },
  }),
  preFooterLede: css({
    position: 'relative',
    maxWidth: 680,
    margin: '16px auto 0',
    textAlign: 'center',
    fontSize: 16,
    lineHeight: 1.65,
    color: T.color.onDarkMuted,
  }),
  preFooterActions: css({ position: 'relative', display: 'flex', flexWrap: 'wrap', justifyContent: 'center', gap: 12, marginTop: 28 }),
  preFooterSecondary: css({
    background: 'transparent',
    color: T.color.onDark,
    border: '1px solid rgba(255,255,255,.24)',
    '&:hover': { background: 'rgba(255,255,255,.08)', borderColor: 'rgba(255,255,255,.4)' },
  }),
  preFooterShot: css({
    position: 'relative',
    display: 'flex',
    justifyContent: 'center',
    maxWidth: 1080,
    margin: '48px auto 0',
  }),

  newsletterGrid: css({
    display: 'grid',
    gridTemplateColumns: '1fr 1fr',
    gap: 16,
    '@media (max-width: 820px)': { gridTemplateColumns: '1fr' },
  }),
  newsletterCard: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 12,
    padding: 32,
    border: `1px solid ${T.color.gray200}`,
    borderRadius: T.radius.xxl,
    background: T.color.gray50,
    '& p': { margin: 0, fontSize: 15, lineHeight: 1.6, color: T.color.body },
  }),
  newsletterActions: css({ display: 'flex', flexWrap: 'wrap', gap: 20, marginTop: 4 }),
  newsletterForm: css({
    display: 'flex',
    gap: 8,
    marginTop: 4,
    '& input': {
      flex: 1,
      minWidth: 0,
      height: 44,
      padding: '0 14px',
      border: `1px solid ${T.color.gray300}`,
      borderRadius: T.radius.md,
      background: T.color.white,
      fontFamily: T.fontSans,
      fontSize: 14,
      color: T.color.black,
      outline: 'none',
      '&:focus': { borderColor: T.color.primary, boxShadow: '0 0 0 3px rgba(139,30,63,.12)' },
    },
  }),
  newsletterDone: css({ display: 'inline-flex', alignItems: 'center', gap: 8, color: '#097347', fontWeight: 600 }),
  newsletterNote: css({ fontSize: 12, color: T.color.gray600 }),

  footer: css({ background: T.color.white, borderTop: `1px solid ${T.color.gray200}`, padding: '56px 0 24px' }),
  footerTop: css({
    display: 'grid',
    gridTemplateColumns: '260px 1fr',
    gap: 48,
    '@media (max-width: 1024px)': { gridTemplateColumns: '1fr' },
  }),
  footerBrand: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 12,
    '& p': { margin: 0, fontSize: 14, lineHeight: 1.6, color: T.color.gray600, maxWidth: 260 },
  }),
  footerBrandName: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 8,
    fontFamily: T.fontHeading,
    fontSize: 20,
    fontWeight: 600,
    letterSpacing: '-0.02em',
    color: '#171717',
  }),
  footerSocial: css({
    display: 'flex',
    gap: 10,
    '& a': {
      display: 'grid',
      placeItems: 'center',
      width: 34,
      height: 34,
      borderRadius: T.radius.md,
      border: `1px solid ${T.color.gray200}`,
      color: T.color.gray700,
      transition: 'border-color .2s, color .2s',
      '&:hover': { borderColor: T.color.primary, color: T.color.primary },
    },
  }),
  footerFollow: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 8,
    marginTop: 2,
    fontSize: 13,
    fontWeight: 600,
    color: T.color.gray700,
    textDecoration: 'none',
    '&:hover': { color: T.color.primary, textDecoration: 'underline' },
  }),
  footerCols: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(6, minmax(0, 1fr))',
    gap: 24,
    '@media (max-width: 1024px)': { gridTemplateColumns: 'repeat(3, minmax(0, 1fr))' },
    '@media (max-width: 560px)': { gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' },
  }),
  footerCol: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 10,
    '& h4': { margin: 0, fontSize: 12, fontWeight: 700, letterSpacing: '0.06em', textTransform: 'uppercase', color: T.color.black },
    '& ul': { listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 8 },
    '& a': { fontSize: 13, color: T.color.gray600, textDecoration: 'none', '&:hover': { color: T.color.black } },
  }),
  footerCompliance: css({
    margin: '32px 0 0',
    paddingTop: 16,
    borderTop: `1px solid ${T.color.gray200}`,
    fontSize: 13,
    lineHeight: 1.6,
    color: T.color.gray600,
    maxWidth: 760,
  }),
  footerBottom: css({
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
    marginTop: 48,
    paddingTop: 20,
    borderTop: `1px solid ${T.color.gray200}`,
    fontSize: 12,
    color: T.color.gray600,
  }),
  footerBottomMeta: css({
    display: 'inline-flex',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: 8,
  }),
};
