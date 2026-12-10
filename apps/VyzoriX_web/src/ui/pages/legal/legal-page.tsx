import { css } from '@emotion/css';
import { Alert, BrandLogo, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { describeError } from '@/lib/error';
import { formatEffectiveDate } from '@/lib/legal/format';
import { usePublicLegalDocuments } from '@/hooks/legal';
import { InstanceAdminLine } from '@/ui/components/legal/instance-admin-line';

export function LegalPage() {
  const styles = useStyles2(getStyles);
  const query = usePublicLegalDocuments();
  const documents = query.data?.documents ?? [];

  return (
    <div className={styles.page}>
      <main className={styles.card}>
        <header className={styles.header}>
          <BrandLogo source="login" size="lg" />
          <h1 className={styles.title}>Terms and privacy</h1>
          <p className={styles.subtitle}>
            The documents published for this deployment.
          </p>
          <InstanceAdminLine admin={query.data?.instance_admin} />
        </header>

        {query.isLoading ? <LoadingPlaceholder text="Reading the published documents…" /> : null}

        {query.isError ? (
          <Alert severity="error" title="Could not read the documents">
            {describeError(query.error)}
          </Alert>
        ) : null}

        {!query.isLoading && !query.isError && documents.length === 0 ? (
          <Alert severity="info" title="No documents published yet">
            The instance admin has not published terms or a privacy policy for this deployment.
          </Alert>
        ) : null}

        <div className={styles.documents}>
          {documents.map((doc) => (
            <section key={doc.kind} id={doc.kind} className={styles.document}>
              <header className={styles.documentHead}>
                <h2 className={styles.documentTitle}>{doc.title}</h2>
                <span className={styles.version}>
                  Version {doc.version} · effective {formatEffectiveDate(doc.effective_at)}
                </span>
              </header>
              <pre className={styles.body}>{doc.body_md}</pre>
            </section>
          ))}
        </div>

        <footer className={styles.footer}>
          <a href="/login">Back to sign in</a>
        </footer>
      </main>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({
    display: 'flex',
    alignItems: 'flex-start',
    justifyContent: 'center',
    minHeight: '100vh',
    padding: theme.spacing(2),
    background: theme.colors.background.canvas,
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2.5),
    width: '100%',
    maxWidth: 760,
    padding: theme.spacing(3),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.lg,
    boxShadow: theme.shadows.z2,
  }),
  header: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(1),
    textAlign: 'center',
  }),
  title: css({
    margin: 0,
    fontSize: theme.typography.h4.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  subtitle: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  documents: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  document: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(2),
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  documentHead: css({
    display: 'flex',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  documentTitle: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  version: css({ color: theme.colors.text.secondary, fontSize: theme.typography.size.xs }),
  body: css({
    margin: 0,
    whiteSpace: 'pre-wrap',
    overflowWrap: 'anywhere',
    fontFamily: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
  }),
  footer: css({ display: 'flex', justifyContent: 'center', fontSize: theme.typography.sm.fontSize }),
});
