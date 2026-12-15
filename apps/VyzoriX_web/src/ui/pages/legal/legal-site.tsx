import { css, cx } from '@emotion/css';
import type { ReactNode } from 'react';
import { usePublicLegalDocuments, type LegalDocument } from '@/hooks/legal';
import { formatEffectiveDate } from '@/lib/legal/format';
import { Footer, Navbar, TopBar } from '../landing/landing-sections';
import { Container, Heading } from '../landing/landing-ui';
import { T } from '../landing/landing-theme';

const ORDER: LegalDocument['kind'][] = ['terms', 'privacy', 'cookies', 'security'];

const DESCRIPTIONS: Record<string, string> = {
  terms: 'The agreement for using Vyzorix.',
  privacy: 'What we collect, how we use it, and your rights.',
  cookies: 'The cookies and similar technologies we use.',
  security: 'How the estate and your data are protected.',
};

function tableOfContents(html: string): Array<{ id: string; title: string }> {
  const items: Array<{ id: string; title: string }> = [];
  const pattern = /<h2\b[^>]*\bid=["']([^"']+)["'][^>]*>(.*?)<\/h2>/gi;
  let match = pattern.exec(html);
  while (match) {
    const title = (match[2] ?? '').replace(/<[^>]+>/g, '').replace(/\s+/g, ' ').trim();
    if (match[1] && title) items.push({ id: match[1], title });
    match = pattern.exec(html);
  }

  return items;
}

function LegalShell({ children }: { children: ReactNode }) {
  return (
    <div className={styles.root}>
      <TopBar />
      <Navbar />
      <main>{children}</main>
      <Footer />
    </div>
  );
}

function LegalBreadcrumb({ items }: { items: Array<{ label: string; href?: string }> }) {
  return (
    <nav className={styles.breadcrumb} aria-label="Breadcrumb">
      {items.map((item, index) => (
        <span key={item.label} className={styles.crumb}>
          {index > 0 ? <span className={styles.crumbSep}>/</span> : null}
          {item.href ? (
            <a href={item.href}>{item.label}</a>
          ) : (
            <span aria-current="page">{item.label}</span>
          )}
        </span>
      ))}
    </nav>
  );
}

function LegalHeader({
  breadcrumb,
  title,
  subtitle,
  updated,
}: {
  breadcrumb: Array<{ label: string; href?: string }>;
  title: string;
  subtitle?: string;
  updated?: number;
}) {
  return (
    <div className={styles.headerBand}>
      <Container>
        <LegalBreadcrumb items={breadcrumb} />
        <div className={styles.headerCenter}>
          <span className={styles.brandLabel}>Vyzorix</span>
          <span className={styles.rule} aria-hidden="true" />
          <Heading as="h1" size="xl" className={styles.title}>
            {title}
          </Heading>
          {subtitle ? <p className={styles.subtitle}>{subtitle}</p> : null}
          {updated ? <p className={styles.updated}>Last updated {formatEffectiveDate(updated)}</p> : null}
        </div>
      </Container>
    </div>
  );
}

function LoadingLine() {
  return <p className={styles.stateText}>Reading the document…</p>;
}

function ErrorLine({ message }: { message: string }) {
  return (
    <div className={styles.errorBox} role="alert">
      <strong>Could not read the legal documents</strong>
      <span>{message}</span>
    </div>
  );
}

export function LegalIndexPage() {
  const query = usePublicLegalDocuments();
  const documents = [...(query.data?.documents ?? [])].sort(
    (a, b) => ORDER.indexOf(a.kind) - ORDER.indexOf(b.kind),
  );

  return (
    <LegalShell>
      <LegalHeader
        breadcrumb={[{ label: 'Legal' }]}
        title="Legal and Security"
        subtitle="The terms, privacy and security documents for Vyzorix."
      />
      <section className={styles.bodySection}>
        <Container>
          {query.isLoading ? <LoadingLine /> : null}
          {query.isError ? <ErrorLine message="Please try again." /> : null}
          {!query.isLoading && !query.isError && documents.length === 0 ? (
            <p className={styles.stateText}>No legal documents have been published yet.</p>
          ) : null}
          {documents.length > 0 ? (
            <div className={styles.indexGrid}>
              <section className={styles.indexGroup}>
                <h2 className={styles.indexHeading}>Documents</h2>
                <ul className={styles.indexList}>
                  {documents.map((doc) => (
                    <li key={doc.kind}>
                      <a href={`/legal/${doc.kind}`} className={styles.indexLink}>
                        {doc.title}
                      </a>
                      <span>{DESCRIPTIONS[doc.kind] ?? 'A published legal document.'}</span>
                      <span className={styles.indexMeta}>
                        Version {doc.version} · effective {formatEffectiveDate(doc.effective_at)}
                      </span>
                    </li>
                  ))}
                </ul>
              </section>
              <section className={styles.indexGroup}>
                <h2 className={styles.indexHeading}>Security</h2>
                <ul className={styles.indexList}>
                  {documents.some((doc) => doc.kind === 'security') ? (
                    <li>
                      <a href="/legal/security" className={styles.indexLink}>
                        Security overview
                      </a>
                      <span>How the estate and your data are protected.</span>
                    </li>
                  ) : null}
                  <li>
                    <a href="mailto:hello@mail.api-vyzorix.de5.net" className={styles.indexLink}>
                      Report a vulnerability
                    </a>
                    <span>Responsible disclosure for security researchers.</span>
                  </li>
                  <li>
                    <a href="mailto:hello@mail.api-vyzorix.de5.net" className={styles.indexLink}>
                      Contact legal
                    </a>
                    <span>Questions about a document or a data request.</span>
                  </li>
                </ul>
              </section>
            </div>
          ) : null}
        </Container>
      </section>
    </LegalShell>
  );
}

export function LegalDocumentPage({ kind }: { kind: string }) {
  const query = usePublicLegalDocuments();
  const doc = (query.data?.documents ?? []).find((entry) => entry.kind === kind);
  const html = doc?.body_html ?? '';
  const toc = tableOfContents(html);

  return (
    <LegalShell>
      <LegalHeader
        breadcrumb={[{ label: 'Legal', href: '/legal' }, { label: doc?.title ?? kind }]}
        title={doc?.title ?? kind}
        subtitle={doc ? `Version ${doc.version}` : undefined}
        updated={doc?.effective_at}
      />
      <section className={styles.bodySection}>
        <Container>
          {query.isLoading ? <LoadingLine /> : null}
          {query.isError ? <ErrorLine message="Please try again." /> : null}
          {!query.isLoading && !query.isError && !doc ? (
            <div className={styles.missing}>
              <p className={styles.stateText}>This document has not been published yet.</p>
              <a href="/legal" className={styles.indexLink}>
                Back to Legal
              </a>
            </div>
          ) : null}
          {doc ? (
            <div className={cx(styles.docGrid, toc.length === 0 && styles.docGridSingle)}>
              <article className={styles.article}>
                {html ? (
                  <div className={styles.richText} dangerouslySetInnerHTML={{ __html: html }} />
                ) : (
                  <p className={styles.fallbackText}>{doc.body_md}</p>
                )}
              </article>
              {toc.length > 0 ? (
                <aside className={styles.aside} aria-label="On this page">
                  <div className={styles.toc}>
                    <h2 className={styles.tocTitle}>On this page</h2>
                    <ul>
                      {toc.map((item) => (
                        <li key={item.id}>
                          <a href={`#${item.id}`}>{item.title}</a>
                        </li>
                      ))}
                    </ul>
                  </div>
                </aside>
              ) : null}
            </div>
          ) : null}
        </Container>
      </section>
    </LegalShell>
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
    maxWidth: 780,
    margin: '0 auto',
    textAlign: 'center',
  }),
  brandLabel: css({
    fontFamily: T.fontHeading,
    fontSize: 18,
    fontWeight: 600,
    letterSpacing: '-0.01em',
    color: T.color.black,
  }),
  rule: css({ width: 44, height: 2, borderRadius: 2, background: T.color.primary }),
  title: css({ margin: 0 }),
  subtitle: css({ margin: 0, maxWidth: 620, fontSize: 16, lineHeight: 1.65, color: T.color.body }),
  updated: css({
    margin: 0,
    fontSize: 12,
    letterSpacing: '0.06em',
    textTransform: 'uppercase',
    color: T.color.muted,
  }),
  bodySection: css({ padding: '56px 0 80px' }),
  stateText: css({ margin: 0, fontSize: 16, color: T.color.body }),
  errorBox: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 4,
    padding: 20,
    border: `1px solid ${T.color.primarySoftBorder}`,
    borderRadius: T.radius.lg,
    background: T.color.primarySoft,
    color: T.color.body,
    fontSize: 14,
  }),
  missing: css({ display: 'flex', flexDirection: 'column', gap: 12, alignItems: 'flex-start' }),
  indexGrid: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1.4fr) minmax(0, 1fr)',
    gap: 24,
    '@media (max-width: 820px)': { gridTemplateColumns: '1fr' },
  }),
  indexGroup: css({
    padding: 28,
    border: `1px solid ${T.color.gray200}`,
    borderRadius: T.radius.xl,
    background: T.color.gray50,
  }),
  indexHeading: css({
    margin: '0 0 18px',
    fontFamily: T.fontHeading,
    fontSize: 20,
    fontWeight: 600,
    color: T.color.black,
  }),
  indexList: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: 18,
    '& li': { display: 'flex', flexDirection: 'column', gap: 4, fontSize: 14, lineHeight: 1.5, color: T.color.body },
  }),
  indexLink: css({
    fontFamily: T.fontHeading,
    fontSize: 16,
    fontWeight: 600,
    color: T.color.link,
    textDecoration: 'none',
    '&:hover': { color: T.color.linkHover, textDecoration: 'underline' },
  }),
  indexMeta: css({ fontSize: 12, color: T.color.muted }),
  docGrid: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 8fr) minmax(0, 4fr)',
    gap: 48,
    alignItems: 'start',
    '@media (max-width: 1024px)': { gridTemplateColumns: '1fr' },
  }),
  docGridSingle: css({
    gridTemplateColumns: 'minmax(0, 860px)',
    justifyContent: 'center',
  }),
  article: css({ minWidth: 0 }),
  richText: css({
    '& h1': { margin: '0 0 16px', fontFamily: T.fontHeading, fontSize: 'clamp(1.6rem, 2.4vw, 2rem)', fontWeight: 600, lineHeight: 1.25, color: T.color.black },
    '& h2': { margin: '32px 0 12px', fontFamily: T.fontHeading, fontSize: 'clamp(1.25rem, 2vw, 1.6rem)', fontWeight: 600, lineHeight: 1.3, color: T.color.black, scrollMarginTop: 88 },
    '& h3': { margin: '24px 0 10px', fontFamily: T.fontHeading, fontSize: '1.125rem', fontWeight: 600, lineHeight: 1.35, color: T.color.black, scrollMarginTop: 88 },
    '& p': { margin: '0 0 16px', fontSize: 16, lineHeight: 1.75, color: T.color.body },
    '& ul, & ol': { margin: '0 0 16px', paddingLeft: 22 },
    '& li': { marginBottom: 8, fontSize: 16, lineHeight: 1.65, color: T.color.body },
    '& strong': { fontWeight: 600, color: T.color.black },
    '& a': { color: T.color.link, textDecoration: 'underline', textUnderlineOffset: 2 },
    '& a:hover': { color: T.color.linkHover },
    '& blockquote': { margin: '0 0 16px', paddingLeft: 16, borderLeft: `3px solid ${T.color.gray300}`, color: T.color.muted },
    '& code': { fontFamily: T.fontMono, fontSize: '0.9em', background: T.color.gray100, padding: '1px 4px', borderRadius: 4 },
    '& pre': { margin: '0 0 16px', padding: 16, overflowX: 'auto', background: T.color.gray100, borderRadius: T.radius.md, fontFamily: T.fontMono, fontSize: 13, lineHeight: 1.6 },
    '& table': { width: '100%', borderCollapse: 'collapse', margin: '0 0 18px', fontSize: 14 },
    '& th, & td': { padding: '8px 10px', border: `1px solid ${T.color.gray200}`, textAlign: 'left', verticalAlign: 'top' },
    '& th': { background: T.color.gray50, fontWeight: 600, color: T.color.black },
    '& hr': { border: 'none', borderTop: `1px solid ${T.color.gray200}`, margin: '24px 0' },
    '& img': { maxWidth: '100%', height: 'auto', borderRadius: T.radius.md },
  }),
  fallbackText: css({ margin: 0, whiteSpace: 'pre-wrap', fontSize: 16, lineHeight: 1.75, color: T.color.body }),
  aside: css({ position: 'sticky', top: 88, '@media (max-width: 1024px)': { display: 'none' } }),
  toc: css({
    paddingLeft: 20,
    borderLeft: `2px solid ${T.color.gray200}`,
    '& ul': { listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 10 },
    '& a': { fontSize: 14, lineHeight: 1.4, color: T.color.muted, textDecoration: 'none', '&:hover': { color: T.color.primary } },
  }),
  tocTitle: css({
    margin: '0 0 14px',
    fontFamily: T.fontHeading,
    fontSize: 13,
    fontWeight: 600,
    letterSpacing: '0.08em',
    textTransform: 'uppercase',
    color: T.color.black,
  }),
};
