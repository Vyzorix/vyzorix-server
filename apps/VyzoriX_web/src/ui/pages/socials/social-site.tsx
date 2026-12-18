import { css } from '@emotion/css';
import { useEffect, type ReactNode } from 'react';
import { Footer, Navbar, TopBar } from '../landing/landing-sections';
import { ButtonLink, Container, Heading } from '../landing/landing-ui';
import { T } from '../landing/landing-theme';
import { hasMetaVisited, hasSocialsVisited, markMetaVisited, markSocialsVisited } from '@/lib/socials-flow';

const CONSOLE_FACEBOOK = '/app/marketing/meta/facebook';
const SUPPORT_MAILTO = 'mailto:hello@mail.api-vyzorix.de5.net';
const META_DEV = 'https://developers.facebook.com/';
const META_BUSINESS = 'https://business.facebook.com/';
const FACEBOOK = 'https://www.facebook.com/';

function SocialShell({ children }: { children: ReactNode }) {
  return (
    <div className={styles.root}>
      <TopBar />
      <Navbar />
      <main>{children}</main>
      <Footer />
    </div>
  );
}

function SocialBreadcrumb({ items }: { items: Array<{ label: string; href?: string }> }) {
  return (
    <nav className={styles.breadcrumb} aria-label="Breadcrumb">
      {items.map((item, index) => (
        <span key={item.label} className={styles.crumb}>
          {index > 0 ? <span className={styles.crumbSep}>/</span> : null}
          {item.href ? <a href={item.href}>{item.label}</a> : <span aria-current="page">{item.label}</span>}
        </span>
      ))}
    </nav>
  );
}

function SocialHeader({
  breadcrumb,
  title,
  subtitle,
}: {
  breadcrumb: Array<{ label: string; href?: string }>;
  title: string;
  subtitle?: string;
}) {
  return (
    <div className={styles.headerBand}>
      <Container>
        <SocialBreadcrumb items={breadcrumb} />
        <div className={styles.headerCenter}>
          <span className={styles.brandLabel}>Vyzorix Socials</span>
          <span className={styles.rule} aria-hidden="true" />
          <Heading as="h1" size="xl" className={styles.title}>
            {title}
          </Heading>
          {subtitle ? <p className={styles.subtitle}>{subtitle}</p> : null}
        </div>
      </Container>
    </div>
  );
}

function Section({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section id={id} className={styles.section}>
      <h2 className={styles.sectionTitle}>{title}</h2>
      {children}
    </section>
  );
}

function Toc({ items }: { items: Array<{ id: string; title: string }> }) {
  return (
    <aside className={styles.aside} aria-label="On this page">
      <div className={styles.toc}>
        <h2 className={styles.tocTitle}>On this page</h2>
        <ul className={styles.tocList}>
          {items.map((item) => (
            <li key={item.id}>
              <a href={`#${item.id}`}>{item.title}</a>
            </li>
          ))}
        </ul>
      </div>
    </aside>
  );
}

function FeatureCard({ art, title, children }: { art: string; title: string; children: ReactNode }) {
  return (
    <div className={styles.featureCard}>
      <img className={styles.featureArt} src={art} alt="" aria-hidden="true" />
      <div className={styles.featureBody}>
        <h3 className={styles.featureTitle}>{title}</h3>
        <p className={styles.featureText}>{children}</p>
      </div>
    </div>
  );
}

function ApiRow({ title, method, path, children }: { title: string; method: string; path: string; children: ReactNode }) {
  return (
    <div className={styles.apiRow}>
      <div className={styles.apiHead}>
        <strong>{title}</strong>
        <code className={styles.apiPath}>
          <span className={styles.method}>{method}</span> {path}
        </code>
      </div>
      <p className={styles.apiText}>{children}</p>
    </div>
  );
}

function LinkRow({ href, title, children }: { href: string; title: string; children: ReactNode }) {
  return (
    <div className={styles.linkRow}>
      <a href={href} target="_blank" rel="noreferrer">
        {title}
      </a>
      <span>{children}</span>
    </div>
  );
}

export function SocialsIndexPage() {
  useEffect(() => {
    markSocialsVisited();
  }, []);

  return (
    <SocialShell>
      <SocialHeader
        breadcrumb={[{ label: 'Socials' }]}
        title="Publish from the console you already run"
        subtitle="Vyzorix Socials connects the Pages you own to the same console that runs your Android estate."
      />
      <section className={styles.bodySection}>
        <Container>
          <div className={styles.layout}>
            <div className={styles.content}>
              <Section id="what" title="What it is">
                <div className={styles.introGrid}>
                  <div className={styles.introText}>
                    <p className={styles.lede}>
                      Socials is the console&apos;s publishing surface for the accounts you own. You connect a Page,
                      compose in the console, and Vyzorix publishes through the platform&apos;s official API.
                    </p>
                    <p className={styles.prose}>
                      It is not an ads platform and it does not read your audience&apos;s private data. Your
                      credentials stay on your server, and every action is tied to the account you connected.
                    </p>
                  </div>
                  <img className={styles.introArt} src="/socials/support.svg" alt="" aria-hidden="true" />
                </div>
              </Section>

              <Section id="do" title="What you can do">
                <div className={styles.featureGrid}>
                  <FeatureCard art="/socials/connect.svg" title="Connect a Page">
                    Bring a Facebook Page in with a Page access token. Each person connects their own account.
                  </FeatureCard>
                  <FeatureCard art="/socials/publish.svg" title="Compose and publish">
                    Write a post, attach a photo, and publish to the Page feed. Edit or delete it from the same card.
                  </FeatureCard>
                  <FeatureCard art="/socials/feed.svg" title="Read the feed">
                    The Page&apos;s posts, photos and comments in one timeline, so replies stay in context.
                  </FeatureCard>
                  <FeatureCard art="/socials/stats.svg" title="See what works">
                    Page overview and post engagement, without leaving the console.
                  </FeatureCard>
                </div>
              </Section>

              <Section id="platforms" title="Supported today">
                <a href="/marketing/socials/meta" className={styles.platformCard}>
                  <img className={styles.platformLogo} src="/socials/meta.svg" alt="Meta" />
                  <div className={styles.platformBody}>
                    <span className={styles.platformName}>Meta · Facebook Pages</span>
                    <span className={styles.platformMeta}>Facebook Pages through the Meta Graph API</span>
                    <span className={styles.platformLink}>Explore the Meta integration →</span>
                  </div>
                </a>
                <p className={styles.note}>
                  Instagram, Messenger, WhatsApp Business and the Meta Ads APIs are not part of Vyzorix today. If you
                  need one of them, tell us.
                </p>
              </Section>

              <Section id="how" title="How it works">
                <ol className={styles.steps}>
                  <li>
                    <span className={styles.stepNum}>1</span>
                    <div>
                      <strong>Create a Meta app</strong>
                      <span>Use Meta for Developers and add the Facebook Login and Pages products.</span>
                    </div>
                  </li>
                  <li>
                    <span className={styles.stepNum}>2</span>
                    <div>
                      <strong>Generate a Page token</strong>
                      <span>
                        Grant <code>pages_show_list</code>, <code>pages_read_engagement</code>,{' '}
                        <code>pages_manage_posts</code> and <code>pages_manage_metadata</code>.
                      </span>
                    </div>
                  </li>
                  <li>
                    <span className={styles.stepNum}>3</span>
                    <div>
                      <strong>Connect and publish</strong>
                      <span>Paste the token in Credentials, then write or schedule from Post.</span>
                    </div>
                  </li>
                </ol>
              </Section>

              <Section id="support" title="Need a hand?">
                <div className={styles.supportCard}>
                  <img className={styles.supportArt} src="/socials/schedule.svg" alt="" aria-hidden="true" />
                  <div>
                    <p className={styles.supportText}>
                      Setting up the Meta app, the Page asset and the token scopes is the fiddly part. Tell us what
                      you are trying to publish and we will walk you through it.
                    </p>
                    <div className={styles.ctaRow}>
                      <ButtonLink href={SUPPORT_MAILTO} variant="primary" icon="arrow-right">
                        Contact Vyzorix support
                      </ButtonLink>
                      <ButtonLink href="/marketing/socials/meta" variant="secondary">
                        Read the Meta guide
                      </ButtonLink>
                    </div>
                  </div>
                </div>
              </Section>

              <div className={styles.ctaRow}>
                <ButtonLink href={CONSOLE_FACEBOOK} variant="primary" size="lg" icon="arrow-right">
                  Open the console
                </ButtonLink>
                <ButtonLink href={SUPPORT_MAILTO} variant="secondary" size="lg">
                  Talk to us
                </ButtonLink>
              </div>
            </div>

            <Toc
              items={[
                { id: 'what', title: 'What it is' },
                { id: 'do', title: 'What you can do' },
                { id: 'platforms', title: 'Supported today' },
                { id: 'how', title: 'How it works' },
                { id: 'support', title: 'Need a hand?' },
              ]}
            />
          </div>
        </Container>
      </section>
    </SocialShell>
  );
}

export function SocialsMetaPage() {
  useEffect(() => {
    if (!hasSocialsVisited()) {
      window.location.replace('/app/marketing/socials');
      return;
    }
    markMetaVisited();
  }, []);

  return (
    <SocialShell>
      <SocialHeader
        breadcrumb={[{ label: 'Socials', href: '/marketing/socials' }, { label: 'Meta' }]}
        title="Meta"
        subtitle="Facebook Pages through the Meta Graph API."
      />
      <section className={styles.bodySection}>
        <Container>
          <div className={styles.layout}>
            <div className={styles.content}>
              <Section id="offers" title="What Meta offers">
                <div className={styles.introGrid}>
                  <div className={styles.introText}>
                    <p className={styles.lede}>
                      Meta gives Pages an official Graph API: the Page profile, its feed, publishing, photos, stories,
                      comments and Page insights.
                    </p>
                    <p className={styles.prose}>
                      That is the surface Vyzorix uses. We do not proxy the whole Meta platform — only the Page APIs
                      below, through a Page access token you control.
                    </p>
                  </div>
                  <img className={styles.introArt} src="/socials/publish.svg" alt="" aria-hidden="true" />
                </div>
              </Section>

              <Section id="supports" title="What Vyzorix supports">
                <div className={styles.apiList}>
                  <ApiRow title="Page profile and overview" method="GET" path="/{page-id}">
                    Page name, followers, fan count and the engagement summary shown in Stats.
                  </ApiRow>
                  <ApiRow title="Page feed" method="GET" path="/{page-id}/feed">
                    Posts, photos and paging for the Feed tab.
                  </ApiRow>
                  <ApiRow title="Publish text or link posts" method="POST" path="/{page-id}/feed">
                    Message, link and scheduling fields for a Page post.
                  </ApiRow>
                  <ApiRow title="Publish photos" method="POST" path="/{page-id}/photos">
                    Multipart photo upload with a caption.
                  </ApiRow>
                  <ApiRow title="Edit or delete a post" method="POST" path="/{post-id} · DELETE /{post-id}">
                    Change the message or remove a post you published.
                  </ApiRow>
                  <ApiRow title="Stories" method="GET" path="/{page-id}/stories · POST /{page-id}/stories">
                    List the Page&apos;s stories and publish a new one.
                  </ApiRow>
                  <ApiRow title="Comments" method="GET" path="/{post-id}/comments · POST · DELETE · likes">
                    Read comments, reply, delete and like from the feed card.
                  </ApiRow>
                  <ApiRow title="Page overview" method="GET" path="/{page-id}">
                    Followers, fan count and engagement totals for the Stats tab.
                  </ApiRow>
                </div>
              </Section>

              <Section id="scopes" title="Scopes we ask for">
                <p className={styles.prose}>A Page token needs these four Page scopes:</p>
                <div className={styles.chipRow}>
                  <code className={styles.scope}>pages_show_list</code>
                  <code className={styles.scope}>pages_read_engagement</code>
                  <code className={styles.scope}>pages_manage_posts</code>
                  <code className={styles.scope}>pages_manage_metadata</code>
                </div>
                <p className={styles.note}>
                  Vyzorix does not request Instagram, Messenger, WhatsApp or Ads permissions. If you need one of those
                  APIs, contact us first — we do not pretend to support it.
                </p>
              </Section>

              <Section id="links" title="Official links">
                <div className={styles.linkList}>
                  <LinkRow href={META_DEV} title="Meta for Developers">
                    Apps, products, tokens and the Graph API explorer.
                  </LinkRow>
                  <LinkRow href={META_BUSINESS} title="Meta Business Suite">
                    The Page, its assets and business settings.
                  </LinkRow>
                  <LinkRow href={FACEBOOK} title="Facebook">
                    The Page itself and what your audience sees.
                  </LinkRow>
                </div>
              </Section>

              <Section id="facebook" title="Facebook Pages">
                <a href="/marketing/socials/meta/facebook" className={styles.platformCard}>
                  <img className={styles.platformLogo} src="/socials/facebook.svg" alt="Facebook" />
                  <div className={styles.platformBody}>
                    <span className={styles.platformName}>Facebook Pages</span>
                    <span className={styles.platformMeta}>Connect, publish and reply from the console.</span>
                    <span className={styles.platformLink}>Open the Facebook guide →</span>
                  </div>
                </a>
              </Section>

              <Section id="support" title="Support">
                <div className={styles.supportCard}>
                  <img className={styles.supportArt} src="/socials/connect.svg" alt="" aria-hidden="true" />
                  <div>
                    <p className={styles.supportText}>
                      We can help with the Meta app, the Page asset, system-user tokens and the four scopes. If
                      publishing fails, send us the error and the Page you are using.
                    </p>
                    <div className={styles.ctaRow}>
                      <ButtonLink href={CONSOLE_FACEBOOK} variant="primary" icon="arrow-right">
                        Open the Facebook integration
                      </ButtonLink>
                      <ButtonLink href={SUPPORT_MAILTO} variant="secondary">
                        Get support
                      </ButtonLink>
                    </div>
                  </div>
                </div>
              </Section>
            </div>

            <Toc
              items={[
                { id: 'offers', title: 'What Meta offers' },
                { id: 'supports', title: 'What Vyzorix supports' },
                { id: 'scopes', title: 'Scopes we ask for' },
                { id: 'links', title: 'Official links' },
                { id: 'facebook', title: 'Facebook Pages' },
                { id: 'support', title: 'Support' },
              ]}
            />
          </div>
        </Container>
      </section>
    </SocialShell>
  );
}

export function SocialsFacebookPage() {
  useEffect(() => {
    if (!hasMetaVisited()) {
      window.location.replace('/marketing/socials/meta');
    }
  }, []);

  return (
    <SocialShell>
      <SocialHeader
        breadcrumb={[
          { label: 'Socials', href: '/marketing/socials' },
          { label: 'Meta', href: '/marketing/socials/meta' },
          { label: 'Facebook' },
        ]}
        title="Facebook Pages"
        subtitle="Connect a Page, publish, and reply from the console."
      />
      <section className={styles.bodySection}>
        <Container>
          <div className={styles.layout}>
            <div className={styles.content}>
              <Section id="connect" title="Connect a Page">
                <ol className={styles.steps}>
                  <li>
                    <span className={styles.stepNum}>1</span>
                    <div>
                      <strong>Create the Meta app</strong>
                      <span>Add Facebook Login and the Pages product in Meta for Developers.</span>
                    </div>
                  </li>
                  <li>
                    <span className={styles.stepNum}>2</span>
                    <div>
                      <strong>Get a Page token</strong>
                      <span>Use a system user or a Page admin token with the four Page scopes. Copy it once.</span>
                    </div>
                  </li>
                  <li>
                    <span className={styles.stepNum}>3</span>
                    <div>
                      <strong>Paste it in Credentials</strong>
                      <span>Open Marketing → Meta in the console, connect the Page, then publish from Post.</span>
                    </div>
                  </li>
                </ol>
              </Section>

              <Section id="do" title="What you can do">
                <div className={styles.featureGrid}>
                  <FeatureCard art="/socials/feed.svg" title="Feed">
                    The Page&apos;s posts, photos and comments with paging.
                  </FeatureCard>
                  <FeatureCard art="/socials/publish.svg" title="Publish">
                    Text or link posts and photo posts, with edit and delete.
                  </FeatureCard>
                  <FeatureCard art="/socials/stats.svg" title="Stats">
                    Followers, fan count and engagement totals.
                  </FeatureCard>
                  <FeatureCard art="/socials/connect.svg" title="Stories and comments">
                    Page stories, comments, replies and likes from the same card.
                  </FeatureCard>
                </div>
              </Section>

              <Section id="credentials" title="Credentials and permissions">
                <p className={styles.prose}>
                  The Page token is stored on your server and used only for the Page you connect. It needs:
                </p>
                <div className={styles.chipRow}>
                  <code className={styles.scope}>pages_show_list</code>
                  <code className={styles.scope}>pages_read_engagement</code>
                  <code className={styles.scope}>pages_manage_posts</code>
                  <code className={styles.scope}>pages_manage_metadata</code>
                </div>
                <p className={styles.note}>
                  Your Facebook account must be an admin of the Page. Tokens can expire; reconnect if publishing
                  starts failing.
                </p>
              </Section>

              <Section id="notes" title="Limits and notes">
                <ul className={styles.bullets}>
                  <li>Only Facebook Pages are supported. Personal profiles and Groups are not.</li>
                  <li>No private messages, ad accounts or audience data are read.</li>
                  <li>Meta&apos;s own rate limits and review requirements still apply to your app.</li>
                </ul>
              </Section>

              <Section id="support" title="Support">
                <div className={styles.supportCard}>
                  <img className={styles.supportArt} src="/socials/support.svg" alt="" aria-hidden="true" />
                  <div>
                    <p className={styles.supportText}>
                      If the Page does not appear, a scope is missing, or a publish fails, send us the Page and the
                      error. We will help you get it connected.
                    </p>
                    <div className={styles.ctaRow}>
                      <ButtonLink href={CONSOLE_FACEBOOK} variant="primary" icon="arrow-right">
                        Open Facebook in the console
                      </ButtonLink>
                      <ButtonLink href="/marketing/socials/meta" variant="secondary">
                        Back to Meta
                      </ButtonLink>
                    </div>
                  </div>
                </div>
              </Section>
            </div>

            <Toc
              items={[
                { id: 'connect', title: 'Connect a Page' },
                { id: 'do', title: 'What you can do' },
                { id: 'credentials', title: 'Credentials and permissions' },
                { id: 'notes', title: 'Limits and notes' },
                { id: 'support', title: 'Support' },
              ]}
            />
          </div>
        </Container>
      </section>
    </SocialShell>
  );
}

const styles = {
  root: css({
    minHeight: '100vh',
    background: T.color.white,
    color: T.color.black,
    fontFamily: T.fontSans,
    overflowX: 'hidden',
    '& *, & *::before, & *::after': { boxSizing: 'border-box' },
  }),
  headerBand: css({
    background: 'linear-gradient(180deg, rgba(139,30,63,.10) 0%, rgba(244,244,246,0) 100%)',
    borderBottom: `1px solid ${T.color.borderSoft}`,
    padding: '24px 0 40px',
  }),
  breadcrumb: css({
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 6,
    marginBottom: 24,
    fontSize: 13,
    color: T.color.muted,
  }),
  crumb: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 6,
    '& a': { color: T.color.muted, textDecoration: 'none', '&:hover': { color: T.color.black } },
  }),
  crumbSep: css({ color: T.color.gray400 }),
  headerCenter: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: 10,
    maxWidth: 820,
    margin: '0 auto',
    textAlign: 'center',
  }),
  brandLabel: css({
    fontFamily: T.fontHeading,
    fontSize: 16,
    fontWeight: 600,
    letterSpacing: '0.01em',
    color: T.color.primary,
    textTransform: 'uppercase',
  }),
  rule: css({ width: 44, height: 2, borderRadius: 2, background: T.color.primary }),
  title: css({ margin: 0 }),
  subtitle: css({ margin: 0, maxWidth: 640, fontSize: 16, lineHeight: 1.65, color: T.color.body }),
  bodySection: css({ padding: '56px 0 80px' }),
  layout: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1fr) 260px',
    gap: 48,
    alignItems: 'start',
    '@media (max-width: 980px)': { gridTemplateColumns: '1fr' },
  }),
  content: css({ display: 'flex', flexDirection: 'column', gap: 42, minWidth: 0 }),
  section: css({ display: 'flex', flexDirection: 'column', gap: 16, scrollMarginTop: 96 }),
  sectionTitle: css({
    margin: 0,
    fontFamily: T.fontHeading,
    fontSize: 26,
    fontWeight: 600,
    letterSpacing: '-0.02em',
    color: T.color.black,
  }),
  lede: css({ margin: 0, fontSize: 18, lineHeight: 1.7, color: T.color.body }),
  prose: css({ margin: 0, fontSize: 15, lineHeight: 1.75, color: T.color.body }),
  introGrid: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1fr) 220px',
    gap: 32,
    alignItems: 'center',
    '@media (max-width: 720px)': { gridTemplateColumns: '1fr' },
  }),
  introArt: css({ width: '100%', maxWidth: 220, height: 'auto', justifySelf: 'center' }),
  introText: css({ display: 'flex', flexDirection: 'column', gap: 10 }),
  featureGrid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: 16,
    '@media (max-width: 720px)': { gridTemplateColumns: '1fr' },
  }),
  featureCard: css({
    display: 'flex',
    gap: 16,
    padding: 20,
    border: `1px solid ${T.color.gray200}`,
    borderRadius: T.radius.xl,
    background: T.color.gray50,
  }),
  featureArt: css({ width: 84, height: 84, flexShrink: 0, objectFit: 'contain' }),
  featureBody: css({ display: 'flex', flexDirection: 'column', gap: 6 }),
  featureTitle: css({ margin: 0, fontFamily: T.fontHeading, fontSize: 17, fontWeight: 600, color: T.color.black }),
  featureText: css({ margin: 0, fontSize: 14, lineHeight: 1.6, color: T.color.body }),
  platformCard: css({
    display: 'flex',
    alignItems: 'center',
    gap: 20,
    padding: 24,
    border: `1px solid ${T.color.blue300}`,
    borderRadius: T.radius.xl,
    background: T.color.blue100,
    textDecoration: 'none',
    '&:hover': { borderColor: T.color.blue600 },
  }),
  platformLogo: css({ width: 46, height: 46, flexShrink: 0 }),
  platformBody: css({ display: 'flex', flexDirection: 'column', gap: 3 }),
  platformName: css({ fontFamily: T.fontHeading, fontSize: 19, fontWeight: 600, color: T.color.black }),
  platformMeta: css({ fontSize: 14, color: T.color.body }),
  platformLink: css({ marginTop: 6, fontSize: 14, fontWeight: 600, color: T.color.blue600 }),
  note: css({ margin: 0, fontSize: 13, lineHeight: 1.6, color: T.color.muted }),
  steps: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'grid',
    gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
    gap: 16,
    '@media (max-width: 820px)': { gridTemplateColumns: '1fr' },
    '& li': {
      display: 'flex',
      gap: 12,
      padding: 18,
      border: `1px solid ${T.color.gray200}`,
      borderRadius: T.radius.lg,
      background: T.color.white,
    },
    '& strong': { display: 'block', marginBottom: 4, fontSize: 15, fontWeight: 600, color: T.color.black },
    '& span:last-child': { display: 'block', fontSize: 13, lineHeight: 1.6, color: T.color.body },
    '& code': { fontFamily: T.fontMono, fontSize: 12 },
  }),
  stepNum: css({
    display: 'grid',
    placeItems: 'center',
    width: 26,
    height: 26,
    flexShrink: 0,
    borderRadius: '50%',
    background: T.color.primary,
    color: '#fff',
    fontSize: 12,
    fontWeight: 600,
  }),
  supportCard: css({
    display: 'flex',
    gap: 20,
    alignItems: 'center',
    padding: 24,
    border: `1px solid ${T.color.primarySoftBorder}`,
    borderRadius: T.radius.xl,
    background: T.color.primarySoft,
    '@media (max-width: 640px)': { flexDirection: 'column', alignItems: 'flex-start' },
  }),
  supportArt: css({ width: 90, height: 90, flexShrink: 0, objectFit: 'contain' }),
  supportText: css({ margin: '0 0 16px', fontSize: 15, lineHeight: 1.7, color: T.color.body }),
  ctaRow: css({ display: 'flex', flexWrap: 'wrap', gap: 12, alignItems: 'center' }),
  aside: css({
    position: 'sticky',
    top: 96,
    alignSelf: 'start',
    '@media (max-width: 980px)': { position: 'static' },
  }),
  toc: css({
    padding: 20,
    border: `1px solid ${T.color.gray200}`,
    borderRadius: T.radius.lg,
    background: T.color.gray50,
  }),
  tocTitle: css({
    margin: '0 0 12px',
    fontSize: 12,
    fontWeight: 600,
    letterSpacing: '0.08em',
    textTransform: 'uppercase',
    color: T.color.muted,
  }),
  tocList: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: 10,
    '& a': { fontSize: 14, color: T.color.body, textDecoration: 'none', '&:hover': { color: T.color.primary } },
  }),
  apiList: css({ display: 'flex', flexDirection: 'column', gap: 14 }),
  apiRow: css({
    padding: 18,
    border: `1px solid ${T.color.gray200}`,
    borderRadius: T.radius.lg,
    background: T.color.white,
  }),
  apiHead: css({
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: 8,
    marginBottom: 6,
    '& strong': { fontSize: 15, fontWeight: 600, color: T.color.black },
  }),
  apiPath: css({ fontFamily: T.fontMono, fontSize: 12, color: T.color.body }),
  method: css({
    display: 'inline-block',
    padding: '1px 6px',
    marginRight: 4,
    borderRadius: T.radius.sm,
    background: T.color.primarySoft,
    color: T.color.primary,
    fontWeight: 600,
  }),
  apiText: css({ margin: 0, fontSize: 13, lineHeight: 1.6, color: T.color.body }),
  linkList: css({ display: 'flex', flexDirection: 'column' }),
  linkRow: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: '14px 0',
    borderBottom: `1px solid ${T.color.borderSoft}`,
    '& a': {
      fontSize: 15,
      fontWeight: 600,
      color: T.color.primary,
      textDecoration: 'none',
      '&:hover': { textDecoration: 'underline' },
    },
    '& span': { fontSize: 13, lineHeight: 1.6, color: T.color.body },
  }),
  chipRow: css({ display: 'flex', flexWrap: 'wrap', gap: 8 }),
  scope: css({
    padding: '4px 10px',
    borderRadius: 999,
    border: `1px solid ${T.color.primarySoftBorder}`,
    background: T.color.primarySoft,
    fontFamily: T.fontMono,
    fontSize: 12,
    color: T.color.primary,
  }),
  bullets: css({
    margin: 0,
    paddingLeft: 18,
    display: 'flex',
    flexDirection: 'column',
    gap: 8,
    fontSize: 14,
    lineHeight: 1.6,
    color: T.color.body,
  }),
};
