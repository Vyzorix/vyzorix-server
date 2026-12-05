import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { BrandWordmark, Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useAuthStore } from '@/stores';

const GITHUB_URL = 'https://github.com/vyzorix/vyzorix';
const DOCS_URL = 'https://vyzorix.github.io/documentation/';

const FEATURES = [
  {
    icon: 'smartphone' as const,
    title: 'Estate enrolment',
    body: 'Approve a phone from an inbox, name it, tag it, and keep its settings and thresholds in one place.',
  },
  {
    icon: 'terminal' as const,
    title: 'Signed commands',
    body: 'Every command is HMAC-signed per device. High-risk actions need confirmation, MFA or a fresh step-up proof.',
  },
  {
    icon: 'activity' as const,
    title: 'Telemetry, logs and alerts',
    body: 'CPU, memory, battery, thermal, network and storage samples feed dashboards, logs and org-scoped alert rules.',
  },
  {
    icon: 'box' as const,
    title: 'A real deploy pipeline',
    body: 'Declare an app in vyzorix.toml. The CLI builds and publishes ARM64 artifacts, then the server rolls them out.',
  },
  {
    icon: 'users' as const,
    title: 'Share with people you trust',
    body: 'Invite a member, give them only the permissions they need on one device or the whole estate, and audit every action.',
  },
  {
    icon: 'shield' as const,
    title: 'Self-hosted',
    body: 'Run the server and console yourself with SQLite or Turso. Self-host from this repository while it is public; it becomes closed source after launch.',
  },
];

const STEPS = [
  { label: 'vyzorix.toml', detail: 'Declare the app, runtime and assets.' },
  { label: 'vyzorix CLI', detail: 'Login, build, deploy, read logs.' },
  { label: 'ARM64 builder', detail: 'Cross-compile and publish an OCI artifact.' },
  { label: 'Vyzorix server', detail: 'Signs commands and tracks state.' },
  { label: 'Android devices', detail: 'Run the agent and the app container.' },
];

export function LandingPage() {
  const styles = useStyles2(getStyles);
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const consoleTo = '/app/devices' as const;

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div className={styles.headerInner}>
          <Link to="/" className={styles.brand} aria-label="Vyzorix home">
            <BrandWordmark height={26} />
          </Link>
          <nav className={styles.headerNav} aria-label="Primary">
            <a href="#features">Features</a>
            <a href="#architecture">Architecture</a>
            <a href={DOCS_URL}>Docs</a>
            <a href={GITHUB_URL}>GitHub</a>
          </nav>
          <div className={styles.headerActions}>
            {isAuthenticated ? (
              <Link to={consoleTo} className={styles.primaryLink}>
                Open console
              </Link>
            ) : (
              <Link to="/login" className={styles.primaryLink}>
                Sign in
              </Link>
            )}
          </div>
        </div>
      </header>

      <main>
        <section className={styles.hero}>
          <div className={styles.heroCopy}>
            <span className={styles.eyebrow}>Self-hosted Android estate console</span>
            <h1 className={styles.heroTitle}>Turn an old Android phone into your own server.</h1>
            <p className={styles.heroBody}>
              Vyzorix is an open-source control plane for the one to five Android phones you already
              own. Enrol a phone, get a Linux terminal and app runtime on it, run signed commands, watch
              telemetry, and share access with people you trust — on a server you run. It is a personal
              lab or home server, not production infrastructure.
            </p>
            <div className={styles.heroActions}>
              {isAuthenticated ? (
                <Link to={consoleTo} className={styles.ctaPrimary}>
                  Open the console
                </Link>
              ) : (
                <Link to="/login" className={styles.ctaPrimary}>
                  Sign in to the console
                </Link>
              )}
              <a href={GITHUB_URL} className={styles.ctaSecondary}>
                <Icon name="code" size="sm" /> View on GitHub
              </a>
            </div>
            <p className={styles.launchNote}>
              The web console launches in <strong>January 2027</strong>. The server, CLI, ARM64 builder
              and Android agent are already in the repository.
            </p>
          </div>

          <div className={styles.heroPanel} aria-hidden="true">
            <div className={styles.panelBar}>
              <span className={styles.dot} />
              <span className={styles.dot} />
              <span className={styles.dot} />
              <span className={styles.panelTitle}>vyzorix — estate</span>
            </div>
            <div className={styles.panelBody}>
              <div className={styles.panelRow}>
                <span>old-pixel-4</span>
                <span className={styles.ok}>online</span>
              </div>
              <div className={styles.panelRow}>
                <span>spare-oneplus</span>
                <span className={styles.ok}>online</span>
              </div>
              <div className={styles.panelRow}>
                <span>drawer-samsung</span>
                <span className={styles.warn}>offline · 6m</span>
              </div>
              <div className={styles.panelDivider} />
              <pre className={styles.panelCommand}>
{`$ vyzorix deploy --env lab
  manifest   vyzorix.toml
  builder    arm64 · glibc 2.31
  artifact   oci://…@sha256:9f2c…
  rollout    3 devices · 3 acknowledged`}
              </pre>
            </div>
          </div>
        </section>

        <section className={styles.stackStrip} aria-label="Built with">
          <span>Go</span>
          <span>Android</span>
          <span>ARM64</span>
          <span>SQLite / Turso</span>
          <span>Docker</span>
          <span>OpenAPI</span>
        </section>

        <section id="features" className={styles.section}>
          <div className={styles.sectionHead}>
            <h2>One console for the whole device lifecycle</h2>
            <p>From a phone in a drawer to an estate-wide rollout, without stitching five tools together.</p>
          </div>
          <div className={styles.grid}>
            {FEATURES.map((feature) => (
              <article key={feature.title} className={styles.card}>
                <span className={styles.cardIcon}>
                  <Icon name={feature.icon} size="md" />
                </span>
                <h3>{feature.title}</h3>
                <p>{feature.body}</p>
              </article>
            ))}
          </div>
        </section>

        <section id="architecture" className={styles.section}>
          <div className={styles.sectionHead}>
            <h2>How it fits together</h2>
            <p>Five pieces, one contract. The manifest is the source of truth; the server is the referee.</p>
          </div>
          <ol className={styles.steps}>
            {STEPS.map((step, index) => (
              <li key={step.label} className={styles.step}>
                <span className={styles.stepIndex}>{index + 1}</span>
                <span className={styles.stepLabel}>{step.label}</span>
                <span className={styles.stepDetail}>{step.detail}</span>
              </li>
            ))}
          </ol>
        </section>

        <section className={styles.ctaBand}>
          <div>
            <h2>Bring your own server.</h2>
            <p>
              Vyzorix runs on a single Go binary with SQLite, or on Turso when you need a managed
              database. Self-host it today: the server repository becomes private after launch.
            </p>
          </div>
          <div className={styles.ctaBandActions}>
            <Link to="/login" className={styles.ctaPrimary}>
              Sign in
            </Link>
            <a href={GITHUB_URL} className={styles.ctaSecondary}>
              Read the source
            </a>
          </div>
        </section>
      </main>

      <footer className={styles.footer}>
        <div className={styles.footerInner}>
          <span>© {new Date().getFullYear()} Vyzorix · GPL-3.0</span>
          <nav aria-label="Footer">
            <a href={GITHUB_URL}>GitHub</a>
            <a href={DOCS_URL}>Documentation</a>
            <Link to="/login">Sign in</Link>
          </nav>
        </div>
      </footer>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({
    minHeight: '100vh',
    background: theme.colors.background.canvas,
    color: theme.colors.text.primary,
    display: 'flex',
    flexDirection: 'column',
  }),
  header: css({
    position: 'sticky',
    top: 0,
    zIndex: 20,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    backdropFilter: 'blur(12px)',
  }),
  headerInner: css({
    maxWidth: 1120,
    margin: '0 auto',
    padding: `${theme.spacing(2)} ${theme.spacing(3)}`,
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(3),
  }),
  brand: css({ display: 'flex', alignItems: 'center', textDecoration: 'none' }),
  headerNav: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(2.5),
    marginLeft: 'auto',
    '& a': {
      color: theme.colors.text.secondary,
      textDecoration: 'none',
      fontSize: theme.typography.sm.fontSize,
      '&:hover': { color: theme.colors.text.primary },
    },
    '@media (max-width: 760px)': { display: 'none' },
  }),
  headerActions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  primaryLink: css({
    display: 'inline-flex',
    alignItems: 'center',
    padding: `${theme.spacing(0.75)} ${theme.spacing(1.75)}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.accent.main,
    color: theme.colors.accent.contrastText,
    textDecoration: 'none',
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  hero: css({
    maxWidth: 1120,
    margin: '0 auto',
    padding: `${theme.spacing(8)} ${theme.spacing(3)} ${theme.spacing(6)}`,
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1.05fr) minmax(0, 0.95fr)',
    gap: theme.spacing(6),
    alignItems: 'center',
    '@media (max-width: 920px)': { gridTemplateColumns: '1fr', paddingTop: theme.spacing(5) },
  }),
  heroCopy: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  eyebrow: css({
    color: theme.colors.accent.text,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    letterSpacing: '0.04em',
    textTransform: 'uppercase',
  }),
  heroTitle: css({
    margin: 0,
    fontSize: 'clamp(2.2rem, 5vw, 3.6rem)',
    lineHeight: 1.05,
    letterSpacing: '-0.03em',
  }),
  heroBody: css({
    margin: 0,
    maxWidth: 620,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.65,
  }),
  heroActions: css({ display: 'flex', gap: theme.spacing(1.5), flexWrap: 'wrap', marginTop: theme.spacing(1) }),
  ctaPrimary: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    padding: `${theme.spacing(1.25)} ${theme.spacing(2.25)}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.accent.main,
    color: theme.colors.accent.contrastText,
    textDecoration: 'none',
    fontWeight: theme.typography.fontWeightMedium,
    '&:hover': { background: theme.colors.accent.main, filter: 'brightness(1.08)' },
  }),
  ctaSecondary: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    padding: `${theme.spacing(1.25)} ${theme.spacing(2.25)}`,
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    color: theme.colors.text.primary,
    textDecoration: 'none',
    fontWeight: theme.typography.fontWeightMedium,
    '&:hover': { borderColor: theme.colors.border.strong, background: theme.colors.action.hover },
  }),
  launchNote: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
  }),
  heroPanel: css({
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    overflow: 'hidden',
    boxShadow: '0 24px 60px rgba(0,0,0,0.28)',
  }),
  panelBar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    padding: `${theme.spacing(1.25)} ${theme.spacing(1.75)}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.secondary,
  }),
  dot: css({ width: 9, height: 9, borderRadius: '50%', background: theme.colors.border.strong }),
  panelTitle: css({
    marginLeft: theme.spacing(1),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  panelBody: css({ padding: theme.spacing(2) }),
  panelRow: css({
    display: 'flex',
    justifyContent: 'space-between',
    padding: `${theme.spacing(0.75)} 0`,
    fontSize: theme.typography.sm.fontSize,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
  }),
  ok: css({ color: theme.colors.success.text }),
  warn: css({ color: theme.colors.warning.text }),
  panelDivider: css({ height: theme.spacing(2) }),
  panelCommand: css({
    margin: 0,
    padding: theme.spacing(1.75),
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.canvas,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    overflowX: 'auto',
  }),
  stackStrip: css({
    borderTop: `1px solid ${theme.colors.border.weak}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    display: 'flex',
    justifyContent: 'center',
    flexWrap: 'wrap',
    gap: theme.spacing(4),
    padding: `${theme.spacing(2)} ${theme.spacing(3)}`,
    color: theme.colors.text.disabled,
    fontSize: theme.typography.sm.fontSize,
    letterSpacing: '0.04em',
  }),
  section: css({
    maxWidth: 1120,
    margin: '0 auto',
    padding: `${theme.spacing(7)} ${theme.spacing(3)}`,
  }),
  sectionHead: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    marginBottom: theme.spacing(4),
    '& h2': { margin: 0, fontSize: theme.typography.h2.fontSize, letterSpacing: '-0.02em' },
    '& p': { margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.base.fontSize },
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
    gap: theme.spacing(2),
    '@media (max-width: 920px)': { gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' },
    '@media (max-width: 620px)': { gridTemplateColumns: '1fr' },
  }),
  card: css({
    padding: theme.spacing(2.5),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    '& h3': { margin: `${theme.spacing(1.5)} 0 ${theme.spacing(0.75)}`, fontSize: theme.typography.h5.fontSize },
    '& p': { margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.6 },
  }),
  cardIcon: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 40,
    height: 40,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.accent.subtleBackground,
    color: theme.colors.accent.text,
  }),
  steps: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'grid',
    gridTemplateColumns: 'repeat(5, minmax(0, 1fr))',
    gap: theme.spacing(1.5),
    '@media (max-width: 920px)': { gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' },
    '@media (max-width: 520px)': { gridTemplateColumns: '1fr' },
  }),
  step: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    padding: theme.spacing(2),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  stepIndex: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 26,
    height: 26,
    borderRadius: '50%',
    background: theme.colors.accent.main,
    color: theme.colors.accent.contrastText,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  stepLabel: css({ fontWeight: theme.typography.fontWeightMedium }),
  stepDetail: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.5 }),
  ctaBand: css({
    maxWidth: 1120,
    margin: `0 auto ${theme.spacing(6)}`,
    padding: theme.spacing(4),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(3),
    flexWrap: 'wrap',
    '& h2': { margin: 0, fontSize: theme.typography.h3.fontSize },
    '& p': { margin: `${theme.spacing(0.75)} 0 0`, color: theme.colors.text.secondary },
  }),
  ctaBandActions: css({ display: 'flex', gap: theme.spacing(1.5), flexWrap: 'wrap' }),
  footer: css({ borderTop: `1px solid ${theme.colors.border.weak}`, marginTop: 'auto' }),
  footerInner: css({
    maxWidth: 1120,
    margin: '0 auto',
    padding: theme.spacing(3),
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    '& nav': { display: 'flex', gap: theme.spacing(2) },
    '& a': { color: theme.colors.text.secondary, textDecoration: 'none', '&:hover': { color: theme.colors.text.primary } },
  }),
});
