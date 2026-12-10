import { css } from '@emotion/css';
import { T } from './landing-theme';
import { ButtonLink, Container, Eyebrow, Heading, Section } from './landing-ui';
import { Footer, Navbar, TopBar } from './landing-sections';
import { AppVersion } from '@/ui/components/shared/app-version';
import { useAuthStore } from '@/stores';

const DOCS_URL = 'https://vyzorix.github.io/documentation/';
const RELEASES_URL = 'https://github.com/Vyzorix/vyzorix-server/releases';
const SOURCE_URL = 'https://github.com/Vyzorix';
const ISSUES_URL = 'https://github.com/Vyzorix/vyzorix/issues';
const CONTACT_EMAIL = 'kamaukevin0033@gmail.com';

const PIECES: Array<{ name: string; role: string; stack: string }> = [
  {
    name: 'vyzorix-server',
    role: 'The control plane: REST API, web console, deploy signing and telemetry.',
    stack: 'Go · React',
  },
  {
    name: 'vyzorix-android',
    role: 'The agent on the phone: a Debian userspace under proot, reachable over a WebSocket.',
    stack: 'Kotlin · C++',
  },
  {
    name: 'vyzorix-cli',
    role: 'Login, build, deploy and secrets from a terminal.',
    stack: 'Go',
  },
  {
    name: 'vyzorix-builder',
    role: 'Cross-compiles artifacts for ARM64 and publishes them digest-pinned.',
    stack: 'C++17 · Docker',
  },
  {
    name: 'vyzorix-spec',
    role: 'The vyzorix.toml manifest contract the CLI and the server both verify.',
    stack: 'CUE · JSON Schema',
  },
];

export function AboutPage() {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const consoleHref = isAuthenticated ? '/app/devices' : '/login';

  return (
    <div className={styles.page}>
      <TopBar />
      <Navbar />

      <main className={styles.main}>
        <Section tone="white">
          <Container>
            <div className={styles.hero}>
              <Eyebrow>About</Eyebrow>
              <Heading as="h1" size="display" className={styles.heroTitle}>
                A personal server on a phone you already own.
              </Heading>
              <p className={styles.lead}>
                Vyzorix turns one to five Android phones into a small estate of Linux machines you
                can reach from anywhere: a real Debian shell, your own applications, the phone&apos;s
                APIs as commands, telemetry and alerts, and a deploy pipeline that ships signed
                artifacts to the device.
              </p>
              <div className={styles.heroActions}>
                <ButtonLink href={consoleHref} size="lg" variant="primary" icon="arrow-right">
                  {isAuthenticated ? 'Open the console' : 'Sign in'}
                </ButtonLink>
                <ButtonLink href={DOCS_URL} size="lg" variant="secondary">
                  Read the documentation
                </ButtonLink>
              </div>
            </div>
          </Container>
        </Section>

        <Section tone="canvas" ariaLabel="What Vyzorix is">
          <Container>
            <Heading as="h2" size="lg">
              What it is, and what it is not
            </Heading>
            <div className={styles.twoUp}>
              <div className={styles.prose}>
                <p>
                  It is a personal tool. You own the server, the console, the CLI and the builder;
                  there is no vendor cloud in the path. The console is one place to enrol a device,
                  run commands, watch telemetry and logs, and push updates.
                </p>
                <p>
                  Vyzorix doesn&apos;t advise on running anything for production on the container
                  and it&apos;s built specifically for your personal use purposes because Vyzorix
                  doesn&apos;t guarantee full security on your device by running exposed
                  applications.
                </p>
              </div>
              <div className={styles.notList}>
                <h3>Not built for</h3>
                <ul>
                  <li>Fleets of hundreds of devices</li>
                  <li>Compliance or MDM policy management</li>
                  <li>Multi-tenant production workloads</li>
                </ul>
              </div>
            </div>
          </Container>
        </Section>

        <Section tone="white" ariaLabel="The pieces">
          <Container>
            <Heading as="h2" size="lg">
              The pieces
            </Heading>
            <p className={styles.sectionLead}>
              Five repositories, one contract. The manifest is the seam: the CLI writes it, the
              builder consumes it, the server signs it and the device verifies it.
            </p>
            <ul className={styles.pieceGrid}>
              {PIECES.map((piece) => (
                <li key={piece.name} className={styles.piece}>
                  <code className={styles.pieceName}>{piece.name}</code>
                  <p>{piece.role}</p>
                  <span className={styles.pieceStack}>{piece.stack}</span>
                </li>
              ))}
            </ul>
          </Container>
        </Section>

        <Section tone="canvas" ariaLabel="This deployment">
          <Container>
            <div className={styles.deploy}>
              <div>
                <Heading as="h2" size="lg">
                  This deployment
                </Heading>
                <p className={styles.sectionLead}>
                  Vyzorix is owned and maintained by <strong>VinnsEdesigner</strong>, who maintains
                  all the Vyzorix repositories. The server is closed source because it is the
                  developer&apos;s property; the aim is to keep it running and available to anyone.
                  For any issue, use the umbrella repository&apos;s issues or email the developer.
                </p>
                <dl className={styles.facts}>
                  <div>
                    <dt>Console</dt>
                    <dd>
                      <AppVersion />
                    </dd>
                  </div>
                  <div>
                    <dt>Maintainer</dt>
                    <dd>VinnsEdesigner</dd>
                  </div>
                  <div>
                    <dt>Contact</dt>
                    <dd>
                      <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>
                    </dd>
                  </div>
                  <div>
                    <dt>Issues</dt>
                    <dd>
                      <a href={ISSUES_URL} rel="noreferrer">
                        Vyzorix/vyzorix issues
                      </a>
                    </dd>
                  </div>
                  <div>
                    <dt>Server</dt>
                    <dd>Closed source</dd>
                  </div>
                  <div>
                    <dt>Client licence</dt>
                    <dd>GPL-3.0</dd>
                  </div>
                  <div>
                    <dt>Releases</dt>
                    <dd>
                      <a href={RELEASES_URL} rel="noreferrer">
                        Release notes
                      </a>
                    </dd>
                  </div>
                  <div>
                    <dt>Organisation</dt>
                    <dd>
                      <a href={SOURCE_URL} rel="noreferrer">
                        github.com/Vyzorix
                      </a>
                    </dd>
                  </div>
                </dl>
              </div>
              <aside className={styles.adminNote}>
                <h3>Running an instance?</h3>
                <p>
                  Instance admins find build, runtime and agent-compatibility details under
                  <strong> Administration → System</strong> in the console, not on this page.
                </p>
                <p>
                  Legal documents: <a href="/legal/terms">Terms</a>,{' '}
                  <a href="/legal/privacy">Privacy</a>, <a href="/legal/cookies">Cookies</a> and{' '}
                  <a href="/legal/security">Security</a>.
                </p>
              </aside>
            </div>
          </Container>
        </Section>
      </main>

      <Footer />
    </div>
  );
}

const styles = {
  page: css({
    minHeight: '100vh',
    background: T.color.white,
    color: T.color.black,
    fontFamily: T.fontSans,
    display: 'flex',
    flexDirection: 'column',
    '& *, & *::before, & *::after': { boxSizing: 'border-box' },
  }),
  main: css({ display: 'block' }),
  hero: css({ display: 'flex', flexDirection: 'column', gap: 20, maxWidth: 820, padding: '24px 0 40px' }),
  heroTitle: css({
    margin: 0,
    fontFamily: T.fontHeading,
    fontSize: 'clamp(34px, 5vw, 56px)',
    lineHeight: 1.08,
    letterSpacing: '-0.03em',
    color: T.color.gray950,
  }),
  lead: css({ margin: 0, fontSize: 18, lineHeight: 1.7, color: T.color.muted, maxWidth: 720 }),
  heroActions: css({ display: 'flex', flexWrap: 'wrap', gap: 12, marginTop: 8 }),
  twoUp: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1.4fr) minmax(0, 1fr)',
    gap: 40,
    marginTop: 28,
    '@media (max-width: 860px)': { gridTemplateColumns: '1fr', gap: 24 },
  }),
  prose: css({
    '& p': { margin: '0 0 16px', fontSize: 16, lineHeight: 1.75, color: T.color.body },
  }),
  notList: css({
    border: `1px solid ${T.color.borderSoft}`,
    borderRadius: 16,
    padding: 24,
    background: T.color.white,
    '& h3': { margin: '0 0 12px', fontFamily: T.fontHeading, fontSize: 16, color: T.color.gray950 },
    '& ul': { margin: 0, paddingLeft: 18, display: 'flex', flexDirection: 'column', gap: 8 },
    '& li': { fontSize: 14, lineHeight: 1.6, color: T.color.muted },
  }),
  sectionLead: css({ margin: '12px 0 0', fontSize: 16, lineHeight: 1.7, color: T.color.muted, maxWidth: 720 }),
  pieceGrid: css({
    listStyle: 'none',
    margin: '32px 0 0',
    padding: 0,
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))',
    gap: 16,
  }),
  piece: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 10,
    padding: 22,
    border: `1px solid ${T.color.borderSoft}`,
    borderRadius: 16,
    background: T.color.white,
    '& p': { margin: 0, fontSize: 14, lineHeight: 1.65, color: T.color.muted },
  }),
  pieceName: css({
    fontFamily: T.fontMono,
    fontSize: 13,
    color: T.color.primary,
    background: T.color.primarySoft,
    border: `1px solid ${T.color.primarySoftBorder}`,
    borderRadius: 8,
    padding: '4px 8px',
    alignSelf: 'flex-start',
  }),
  pieceStack: css({ fontSize: 12, fontWeight: 600, letterSpacing: '0.04em', textTransform: 'uppercase', color: T.color.gray500 }),
  deploy: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1.3fr) minmax(0, 1fr)',
    gap: 40,
    '@media (max-width: 860px)': { gridTemplateColumns: '1fr', gap: 24 },
  }),
  facts: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))',
    gap: 16,
    margin: '24px 0 0',
    '& dt': { fontSize: 12, fontWeight: 600, letterSpacing: '0.06em', textTransform: 'uppercase', color: T.color.gray500 },
    '& dd': { margin: '6px 0 0', fontSize: 15, color: T.color.gray950 },
    '& a': { color: T.color.link, textDecoration: 'none', '&:hover': { textDecoration: 'underline' } },
  }),
  adminNote: css({
    padding: 24,
    borderRadius: 16,
    background: T.color.primarySoft,
    border: `1px solid ${T.color.primarySoftBorder}`,
    '& h3': { margin: '0 0 10px', fontFamily: T.fontHeading, fontSize: 16, color: T.color.primary },
    '& p': { margin: '0 0 10px', fontSize: 14, lineHeight: 1.7, color: T.color.body },
    '& a': { color: T.color.primary, fontWeight: 600, textDecoration: 'none', '&:hover': { textDecoration: 'underline' } },
  }),
};
