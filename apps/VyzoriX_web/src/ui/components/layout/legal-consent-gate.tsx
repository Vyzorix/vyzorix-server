import { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import {
  Alert,
  BrandLogo,
  Button,
  Checkbox,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useAuthStore } from '@/stores';
import { describeError } from '@/lib/error';
import { subscribeConsentRequired } from '@/lib/legal/consent-signal';
import { formatEffectiveDate } from '@/lib/legal/format';
import { useLogout } from '@/hooks/auth';
import { useAcceptConsent, usePendingConsents, type LegalDocument, type LegalInstanceAdmin } from '@/hooks/legal';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { InstanceAdminLine } from '@/ui/components/legal/instance-admin-line';

export function LegalConsentGate({ children }: { children: React.ReactNode }) {
  const styles = useStyles2(getStyles);
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated);
  const query = usePendingConsents(isAuthenticated);

  const refetchRef = useRef(query.refetch);
  refetchRef.current = query.refetch;
  const lastSignalRef = useRef(0);
  useEffect(
    () =>
      subscribeConsentRequired(() => {
        const now = Date.now();
        if (now - lastSignalRef.current < 500) return;
        lastSignalRef.current = now;
        void refetchRef.current();
      }),
    [],
  );

  if (!isAuthenticated) {
    return <>{children}</>;
  }

  if (query.isLoading) {
    return (
      <div className={styles.page}>
        <LoadingPlaceholder text="Checking your agreements…" />
      </div>
    );
  }

  if (query.isError) {
    return (
      <div className={styles.page}>
        <main className={styles.card}>
          <ApiErrorSurface
            title="Could not check your agreements"
            error={query.error}
            onRetry={() => void query.refetch()}
            onLogin={() => window.location.assign('/login')}
          />
        </main>
      </div>
    );
  }

  const pending = query.data?.documents ?? [];
  if (pending.length === 0) {
    return <>{children}</>;
  }

  return <ConsentPage documents={pending} admin={query.data?.instance_admin} />;
}

function ConsentPage({ documents, admin }: { documents: LegalDocument[]; admin?: LegalInstanceAdmin }) {
  const styles = useStyles2(getStyles);
  const accept = useAcceptConsent();
  const logout = useLogout();
  const [error, setError] = useState<string | null>(null);
  const [checked, setChecked] = useState<Record<string, boolean>>({});
  const key = (doc: LegalDocument) => `${doc.kind}@${doc.version}`;
  const allChecked = documents.every((doc) => checked[key(doc)] === true);

  const acceptAll = async () => {
    if (!allChecked) return;
    setError(null);
    try {
      for (const doc of documents) {
        await accept.mutateAsync({ kind: doc.kind, version: doc.version });
      }
    } catch (err) {
      setError(describeError(err));
    }
  };

  const signOut = () => {
    logout.mutate(
      {},
      {
        onSettled: () => {
          window.location.assign('/login');
        },
      },
    );
  };

  return (
    <div className={styles.page}>
      <main className={styles.card}>
        <div className={styles.brand}>
          <BrandLogo source="login" size="lg" />
          <h1 className={styles.title}>Legal documents</h1>
          <p className={styles.subtitle}>
            Review and accept the current documents to continue to the console.
          </p>
          <InstanceAdminLine admin={admin} />
        </div>

        {error ? (
          <Alert severity="error" title="Could not record your acceptance">
            {error}
          </Alert>
        ) : null}

        <div className={styles.documents}>
          {documents.map((doc) => (
            <section key={doc.kind} className={styles.document}>
              <header className={styles.documentHead}>
                <h2 className={styles.documentTitle}>{doc.title}</h2>
                <span className={styles.version}>
                  Version {doc.version} · effective {formatEffectiveDate(doc.effective_at)}
                </span>
              </header>

              {doc.body_html ? (
                <div className={styles.bodyHtml} dangerouslySetInnerHTML={{ __html: doc.body_html }} />
              ) : (
                <pre className={styles.body}>{doc.body_md}</pre>
              )}
              <Checkbox
                label={`I have read and agree to ${doc.title} (version ${doc.version})`}
                checked={checked[key(doc)] === true}
                onChange={(event) =>
                  setChecked((current) => ({ ...current, [key(doc)]: event.target.checked }))
                }
              />
            </section>
          ))}
        </div>

        <div className={styles.actions}>
          <Button
            variant="primary"
            fullWidth
            loading={accept.isPending}
            disabled={!allChecked}
            onClick={() => void acceptAll()}
          >
            Accept and continue
          </Button>
          <Button
            variant="secondary"
            fill="text"
            fullWidth
            loading={logout.isPending}
            onClick={signOut}
          >
            Sign out
          </Button>
        </div>
      </main>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({
    display: 'flex',
    alignItems: 'center',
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
    maxWidth: 720,
    maxHeight: 'calc(100vh - 32px)',
    padding: theme.spacing(3),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.lg,
    boxShadow: theme.shadows.z2,
  }),
  brand: css({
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
  subtitle: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  documents: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    overflowY: 'auto',
    minHeight: 0,
  }),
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
  actions: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  body: css({
    margin: 0,
    whiteSpace: 'pre-wrap',
    overflowWrap: 'anywhere',
    fontFamily: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
  }),
  bodyHtml: css({
    maxHeight: 320,
    overflow: 'auto',
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.7,
    '& h2': {
      margin: '14px 0 6px',
      fontSize: theme.typography.base.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    },
    '& h3': {
      margin: '12px 0 6px',
      fontSize: theme.typography.sm.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    },
    '& p': { margin: '0 0 10px' },
    '& ul, & ol': { margin: '0 0 10px', paddingLeft: 20 },
    '& li': { marginBottom: 4 },
    '& a': { color: theme.colors.text.link },
    '& table': { width: '100%', borderCollapse: 'collapse', marginBottom: 10 },
    '& th, & td': {
      border: `1px solid ${theme.colors.border.weak}`,
      padding: '4px 6px',
      textAlign: 'left',
    },
  }),
});
