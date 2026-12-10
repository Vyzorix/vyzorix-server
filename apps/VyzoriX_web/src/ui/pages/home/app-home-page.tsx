import { useState } from 'react';
import { css } from '@emotion/css';
import { Link, useNavigate } from '@tanstack/react-router';
import {
  Button,
  LoadingPlaceholder,
  Spinner,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities, useCurrentUser } from '@/hooks/_shared';
import { useOrganizations } from '@/hooks/organization';
import { useSelectOrganization } from '@/hooks/auth';
import { useVyzorTranslation } from '@/hooks/i18n';
import { roleLabelKey } from '@/hooks/permissions';
import { useAuthStore } from '@/stores';
import { Page } from '@/ui/components/layout';
import { AppAppearance } from './app-appearance';
import { OrgOnboarding } from './org-onboarding';

interface OrgCard {
  id: string;
  name: string;
  role?: string;
  description?: string;
}

export function AppHomePage() {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const user = useCurrentUser();
  const capabilities = useCapabilities();
  const organizations = useOrganizations();
  const selectOrganization = useSelectOrganization();
  const { t } = useVyzorTranslation();
  const organizationId = useAuthStore((s) => s.organizationId);

  const roles = useAuthStore((s) => s.user?.organizations);
  const roleFor = (id: string) => roles?.find((org) => org.id === id)?.role;
  const [opening, setOpening] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const orgs: OrgCard[] = (organizations.data?.organizations ?? [])
    .filter((org): org is OrgCard & { id: string } => Boolean(org.id))
    .map((org) => ({
      id: org.id,
      name: org.name ?? org.id,
      role: org.role ?? roleFor(org.id),
      description: org.description,
    }));

  const firstName = user.name?.trim().split(/\s+/)[0] ?? null;
  const title = firstName ? `Welcome, ${firstName}.` : 'Welcome.';

  if (capabilities.isLoading) {
    return (
      <Page title={title} subTitle="One moment.">
        <LoadingPlaceholder text="Reading your account…" />
      </Page>
    );
  }

  if (!capabilities.hasOrganization && orgs.length === 0) {
    return (
      <Page title={title} subTitle="Your account is ready. One step before the console opens.">
        <OrgOnboarding />
      </Page>
    );
  }

  const open = async (org: OrgCard) => {
    setError(null);
    setOpening(org.id);

    try {
      await selectOrganization.mutateAsync({ data: { organization_id: org.id } });
      await navigate({ to: '/app/overview' });
    } catch {
      setError(`Could not open ${org.name}. Try again.`);
      setOpening(null);
    }
  };

  const openingOrg = orgs.find((org) => org.id === opening);

  return (
    <Page
      title={title}
      subTitle="Choose an organisation to continue, or create a new one."
      actions={
        <Link to="/app/organizations/new" className={styles.plainLink}>
          <Button variant="secondary" size="sm" icon="plus">
            New organisation
          </Button>
        </Link>
      }
    >
      {error ? <p className={styles.error}>{error}</p> : null}

      <ul className={styles.grid} aria-label="Your organisations">
        {orgs.map((org) => {
          const isCurrent = org.id === organizationId;
          const isOpening = opening === org.id;

          return (
            <li key={org.id}>
              <button
                type="button"
                className={styles.card}
                onClick={() => void open(org)}
                disabled={opening !== null}
                aria-busy={isOpening}
              >
                <span className={styles.cardTop}>
                  <span className={styles.cardName}>{org.name}</span>
                  {org.role ? (
                    <Tag
                      name={t(roleLabelKey(org.role), {
                        defaultValue: org.role.replace('_', ' '),
                      })}
                    />
                  ) : null}
                </span>
                {org.description ? <span className={styles.cardDetail}>{org.description}</span> : null}
                <span className={styles.cardFoot}>
                  {isOpening ? (
                    <span className={styles.opening}>
                      <Spinner size="sm" />
                      Opening…
                    </span>
                  ) : (
                    <span className={styles.open}>
                      {isCurrent ? 'Continue where you left off' : 'Open'}
                      <span aria-hidden>→</span>
                    </span>
                  )}
                </span>
              </button>
            </li>
          );
        })}
      </ul>

      <AppAppearance />

      {openingOrg ? (
        <div className={styles.overlay} role="status" aria-live="polite">
          <div className={styles.overlayCard}>
            <Spinner size="lg" />
            <p className={styles.overlayText}>Opening {openingOrg.name}…</p>
          </div>
        </div>
      ) : null}
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  grid: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'grid',
    gap: theme.spacing(1.5),
    gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))',
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: theme.spacing(1),
    width: '100%',
    height: '100%',
    padding: theme.spacing(2),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: 'inherit',
    font: 'inherit',
    textAlign: 'left',
    cursor: 'pointer',
    '&:hover:not(:disabled)': {
      borderColor: theme.colors.border.strong,
      background: theme.colors.background.secondary,
    },
    '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: 2 },
    '&:disabled': { cursor: 'progress' },
  }),
  cardTop: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  cardName: css({
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  cardDetail: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  cardFoot: css({ marginTop: 'auto', paddingTop: theme.spacing(1) }),
  open: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.link,
  }),
  opening: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  overlay: css({
    position: 'fixed',
    inset: 0,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    background: 'rgba(0,0,0,.35)',
    zIndex: theme.zIndex.modal,
  }),
  overlayCard: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(3),
    borderRadius: theme.shape.radius.lg,
    background: theme.colors.background.elevated,
    border: `1px solid ${theme.colors.border.medium}`,
    boxShadow: theme.shadows.z2,
  }),
  overlayText: css({ margin: 0, fontSize: theme.typography.base.fontSize, color: theme.colors.text.primary }),
  error: css({ margin: `0 0 ${theme.spacing(1.5)}`, color: theme.colors.error.text, fontSize: theme.typography.sm.fontSize }),
  plainLink: css({ display: 'inline-flex', textDecoration: 'none' }),
});
