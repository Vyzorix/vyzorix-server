import { css } from '@emotion/css';
import { LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import type { InstanceAuthUsage } from '@/hooks/authentication';

export interface UsageSectionProps {
  usage: InstanceAuthUsage | undefined;
  isLoading: boolean;
  isError: boolean;
  error: unknown;
  onRetry: () => void;
}

export function UsageSection({ usage, isLoading, isError, error, onRetry }: UsageSectionProps) {
  const styles = useStyles2(getStyles);

  return (
    <section className={styles.card}>
      <header className={styles.header}>
        <h3 className={styles.title}>Sign-in usage</h3>
        <p className={styles.description}>
          How many active accounts hold each method. Counts are aggregates and never identify a
          person.
        </p>
      </header>

      {isLoading ? <LoadingPlaceholder text="Counting sign-in methods…" /> : null}
      {isError ? (
        <ApiErrorSurface title="Could not read sign-in usage" error={error} onRetry={onRetry} mfaScope="instance" />
      ) : null}

      {usage ? (
        <>
          <div className={styles.grid}>
            <Stat label="Accounts" value={usage.total_accounts} />
            {(usage.methods ?? []).map((method) => (
              <Stat key={method.id} label={method.label} value={method.accounts} />
            ))}
            <Stat label="Two-factor" value={usage.mfa_accounts} />
            <Stat label="Password only" value={usage.password_only_accounts} />
          </div>
          {usage.providers && usage.providers.length > 0 ? (
            <div className={styles.providers}>
              {usage.providers.map((provider) => (
                <span key={provider.id} className={styles.provider}>
                  {provider.label}
                  <span className={provider.configured ? styles.configured : styles.notConfigured}>
                    {provider.configured ? 'configured' : 'not configured'}
                  </span>
                </span>
              ))}
            </div>
          ) : null}
        </>
      ) : null}
    </section>
  );
}

function Stat({ label, value }: { label: string; value?: number }) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.stat}>
      <span className={styles.statValue}>{Number(value ?? 0).toLocaleString()}</span>
      <span className={styles.statLabel}>{label}</span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
  }),
  header: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  title: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  description: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(130px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  providers: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1.5) }),
  provider: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  configured: css({ color: theme.colors.success.text }),
  notConfigured: css({ color: theme.colors.warning.text }),
  stat: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1.5),
    background: theme.colors.background.secondary,
    borderRadius: theme.shape.radius.default,
  }),
  statValue: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.h5.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  statLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
