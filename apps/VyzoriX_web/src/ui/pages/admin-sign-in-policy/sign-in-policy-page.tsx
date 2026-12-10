import { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import { useBlocker, useRouter } from '@tanstack/react-router';
import {
  Alert,
  Button,
  Combobox,
  ConfirmModal,
  Field,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Modal,
  Switch,
  TextArea,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { useCapabilities } from '@/hooks/_shared';
import { useAuthMethods } from '@/hooks/auth';
import { useGetAuthMfaStatus } from '@/generated-rq/mfa/mfa-management';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import {
  useInstanceAuth,
  useInstanceAuthUsage,
  useUpdateInstanceAuth,
  type RegistrationMode,
} from '@/hooks/authentication';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { UsageSection } from './usage-section';
import { LegalDocumentsSection } from './legal-documents-section';
import {
  PASSWORD_DISABLE_PHRASE,
  fromPolicy,
  samePolicyForm,
  toPolicyInput,
  validatePolicy,
  type PolicyForm,
} from './policy-form';

const MODE_OPTIONS: ComboboxOption<RegistrationMode>[] = [
  { value: 'open', label: 'Open — anyone can create an account' },
  { value: 'invite_only', label: 'Invite only — a pending invitation is required' },
  { value: 'closed', label: 'Closed — no new accounts' },
];

function statusOf(error: unknown): number | undefined {
  if (error == null || typeof error !== 'object') return undefined;
  const record = error as { status?: unknown; statusCode?: unknown };
  if (typeof record.status === 'number') return record.status;
  if (typeof record.statusCode === 'number') return record.statusCode;

  return undefined;
}

export function SignInPolicyPage() {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const query = useInstanceAuth();
  const usage = useInstanceAuthUsage();
  const update = useUpdateInstanceAuth();
  const methods = useAuthMethods();
  const mfa = useGetAuthMfaStatus({
    query: { staleTime: 0, refetchOnMount: 'always', refetchOnReconnect: true },
  });

  const [form, setForm] = useState<PolicyForm | null>(null);
  const [baseline, setBaseline] = useState<PolicyForm | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [typed, setTyped] = useState('');
  const [conflict, setConflict] = useState(false);

  const dirty = Boolean(form && baseline && !samePolicyForm(form, baseline));
  const dirtyRef = useRef(dirty);
  dirtyRef.current = dirty;

  useEffect(() => {
    if (!query.data) return;
    if (dirtyRef.current) return;

    const next = fromPolicy(query.data);
    setForm(next);
    setBaseline(next);
  }, [query.data]);

  if (query.isLoading || (!query.data && !query.isError)) {
    return (
      <Page title="Sign-in policy" subTitle="How people sign in to this deployment">
        <LoadingPlaceholder text="Loading the authentication policy…" />
      </Page>
    );
  }

  if (query.isError) {
    return (
      <Page title="Sign-in policy" subTitle="How people sign in to this deployment">
        <ApiErrorSurface
          title="Could not load the authentication policy"
          error={query.error}
          onRetry={() => void query.refetch()}
          mfaScope="instance"
        />
      </Page>
    );
  }

  if (!form || !baseline) {
    return (
      <Page title="Sign-in policy" subTitle="How people sign in to this deployment">
        <LoadingPlaceholder text="Preparing the policy…" />
      </Page>
    );
  }

  const canWrite = capabilities.can('instance.write', 'instance:*');
  const mfaRequired = Boolean(mfa.data?.required_for_instance_admin);
  const mfaWriteBlocked = mfaRequired && !mfa.data?.mfa_enabled;
  const mfaUnknown = canWrite && (mfa.isLoading || mfa.isError);
  const readOnly = !canWrite || mfaWriteBlocked || mfaUnknown;

  const errors = validatePolicy(form);
  const hasErrors = Boolean(errors.domains || errors.googleHd || errors.githubOrgs);

  const remoteChanged = Boolean(query.data && query.data.updated_at !== baseline.updatedAt);
  const showConflict = conflict || (dirty && remoteChanged);

  const passwordDisable = baseline.passwordSignIn && !form.passwordSignIn;
  const registrationRestricted = baseline.mode === 'open' && form.mode !== 'open';
  const needsConfirmation = passwordDisable || registrationRestricted;

  const passwordOnly = usage.data?.password_only_accounts ?? 0;
  const passkeyAccounts = usage.data?.methods?.find((method) => method.id === 'passkey')?.accounts ?? 0;
  const providerConfigured = (id: string): boolean =>
    usage.data?.providers?.find((provider) => provider.id === id)?.configured ??
    (id === 'google' ? methods.data?.google : methods.data?.github) ??
    false;
  const providersLoading = usage.isLoading || methods.isLoading;
  const googleConfigured = providerConfigured('google');
  const githubConfigured = providerConfigured('github');

  const discard = () => {
    if (!query.data) return;
    const next = fromPolicy(query.data);
    setForm(next);
    setBaseline(next);
    setConflict(false);
    setConfirming(false);
    setTyped('');
  };

  const commit = () => {
    if (!form || readOnly || hasErrors) return;
    setConflict(false);
    update.mutate(toPolicyInput(form), {
      onSuccess: (data) => {
        const next = fromPolicy(data);
        setForm(next);
        setBaseline(next);
        setConfirming(false);
        notifySuccess('Authentication policy saved', 'The new rules apply at the next sign-in.');
      },
      onError: (error) => {
        setConfirming(false);
        if (statusOf(error) === 409) setConflict(true);
        notifyError('Could not save the policy', describeError(error));
      },
    });
  };

  const save = () => {
    if (readOnly || hasErrors || !dirty) return;
    if (needsConfirmation) {
      setTyped('');
      setConfirming(true);
      return;
    }
    commit();
  };

  return (
    <Page
      title="Sign-in policy"
      subTitle="How people sign in to this deployment"
      actions={
        <div className={styles.pageActions}>
          {dirty ? (
            <Button variant="secondary" size="sm" onClick={discard} disabled={update.isPending}>
              Discard
            </Button>
          ) : null}
          <Button
            variant="primary"
            size="sm"
            onClick={save}
            loading={update.isPending}
            disabled={readOnly || hasErrors || !dirty || showConflict}
          >
            Save changes
          </Button>
        </div>
      }
    >
      <NavigationGuard dirty={dirty} />

      <div className={styles.stack}>
        <InfoBox title="Three scopes, three places" icon="shield">
          <ul className={styles.scopeList}>
            <li>
              <strong>Your own methods</strong> — passwords, passkeys and connected accounts live on
              the Authentication page under Account. They follow you across organisations.
            </li>
            <li>
              <strong>Organisation requirements</strong> — for example requiring two-factor
              authentication — live in Settings → Membership, and bind only that organisation.
            </li>
            <li>
              <strong>Deployment policy</strong> — registration, providers, domains and legal
              documents — is this page, and applies to every organisation.
            </li>
          </ul>
        </InfoBox>

        {showConflict ? (
          <Alert severity="error" title="The policy changed while you were editing">
            <div className={styles.readOnlyBody}>
              <span>Another administrator saved a change. Reload it and reapply your edits.</span>
              <Button variant="secondary" size="sm" onClick={discard}>
                Reload the policy
              </Button>
            </div>
          </Alert>
        ) : null}

        {dirty && !showConflict ? (
          <InfoBox title="Unsaved changes" icon="alert-circle">
            Nothing is applied until you save. Leaving this page will discard the edits.
          </InfoBox>
        ) : null}

        {readOnly ? (
          <InfoBox title="Read only" icon="lock">
            <div className={styles.readOnlyBody}>
              <span>
                {!canWrite
                  ? 'You can read this policy but not change it on this session.'
                  : mfaWriteBlocked
                    ? 'Instance administration requires two-factor authentication before changes can be saved.'
                    : mfa.isError
                      ? 'Could not verify your two-factor status, so changes are disabled.'
                      : 'Checking your two-factor status…'}
              </span>
              {mfaWriteBlocked ? (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => window.location.assign('/app/profile/security/mfa/setup')}
                >
                  Set up two-factor authentication
                </Button>
              ) : null}
              {canWrite && mfa.isError ? (
                <Button variant="secondary" size="sm" onClick={() => void mfa.refetch()}>
                  Try again
                </Button>
              ) : null}
            </div>
          </InfoBox>
        ) : null}

        <Section
          title="Registration"
          description="Who may create an account on this deployment."
        >
          <Row label="Registration mode" description="Organisation invitations still work in every mode.">
            <Combobox
              options={MODE_OPTIONS}
              value={form.mode}
              onChange={(value) => value && setForm({ ...form, mode: value })}
              disabled={readOnly}
              aria-label="Registration mode"
            />
            {form.mode === 'invite_only' ? (
              <span className={styles.hint}>
                An account can be created only for an address that holds a pending organisation
                invitation.
              </span>
            ) : null}
          </Row>
          <Row
            label="Allowed email domains"
            description="One per line. Empty allows any domain; a listed domain also covers its subdomains."
          >
            <div className={styles.rowControl}>
              <TextArea
                rows={4}
                value={form.domains}
                onChange={(event) => setForm({ ...form, domains: event.target.value })}
                disabled={readOnly}
                placeholder="example.com"
                aria-label="Allowed email domains"
                aria-invalid={Boolean(errors.domains)}
              />
              {errors.domains ? (
                <span className={styles.fieldError} role="alert">
                  {errors.domains}
                </span>
              ) : null}
            </div>
          </Row>
        </Section>

        <Section
          title="Google"
          description="Restrict Google sign-in to a Google Workspace domain."
          notice={
            googleConfigured || providersLoading ? null : (
              <InfoBox title="Google is not configured on this server" icon="info">
                No Google client is configured, so nobody can use this provider yet. The list below
                is still saved and is enforced once Google is enabled.
              </InfoBox>
            )
          }
        >
          <Row
            label="Allowed hosted domains"
            description="One per line. Empty allows any Google account; a configured list requires a Workspace account in one of these domains."
          >
            <div className={styles.rowControl}>
              <TextArea
                rows={3}
                value={form.googleHd}
                onChange={(event) => setForm({ ...form, googleHd: event.target.value })}
                disabled={readOnly}
                placeholder="example.com"
                aria-label="Allowed Google hosted domains"
                aria-invalid={Boolean(errors.googleHd)}
              />
              {errors.googleHd ? (
                <span className={styles.fieldError} role="alert">
                  {errors.googleHd}
                </span>
              ) : null}
            </div>
          </Row>
        </Section>

        <Section
          title="GitHub"
          description="Restrict GitHub sign-in to members of an organisation."
          notice={
            githubConfigured || providersLoading ? null : (
              <InfoBox title="GitHub is not configured on this server" icon="info">
                No GitHub client is configured, so nobody can use this provider yet. The list below
                is still saved and is enforced once GitHub is enabled.
              </InfoBox>
            )
          }
        >
          <Row
            label="Allowed organisations"
            description="One per line. Empty allows any GitHub account. Members are checked with the read:org scope at sign-in."
          >
            <div className={styles.rowControl}>
              <TextArea
                rows={3}
                value={form.githubOrgs}
                onChange={(event) => setForm({ ...form, githubOrgs: event.target.value })}
                disabled={readOnly}
                placeholder="acme"
                aria-label="Allowed GitHub organisations"
                aria-invalid={Boolean(errors.githubOrgs)}
              />
              {errors.githubOrgs ? (
                <span className={styles.fieldError} role="alert">
                  {errors.githubOrgs}
                </span>
              ) : null}
            </div>
          </Row>
        </Section>

        <Section
          title="Password sign-in"
          description="Whether email and password may be used at all."
        >
          <Row
            label="Allow password sign-in"
            description="Turn this off only when every account has another method."
          >
            <Switch
              checked={form.passwordSignIn}
              onChange={(event) => setForm({ ...form, passwordSignIn: event.target.checked })}
              disabled={readOnly}
              aria-label="Allow password sign-in"
            />
          </Row>
          {passwordOnly > 0 ? (
            <InfoBox title="Accounts that rely on a password" icon="alert-triangle">
              {passwordOnly.toLocaleString()} active account{passwordOnly === 1 ? '' : 's'} have no
              passkey and no linked provider. Turning passwords off locks them out until they can
              link another method, which they cannot do while passwords are off.
              {passkeyAccounts > 0
                ? ` ${passkeyAccounts.toLocaleString()} account${passkeyAccounts === 1 ? '' : 's'} already use a passkey.`
                : ''}
            </InfoBox>
          ) : null}
        </Section>

        <LegalDocumentsSection readOnly={readOnly} />

        <UsageSection
          usage={usage.data}
          isLoading={usage.isLoading}
          isError={usage.isError}
          error={usage.error}
          onRetry={() => void usage.refetch()}
        />

        <span className={styles.lastSaved}>
          {baseline.updatedAt > 0
            ? `Last saved ${formatDateTime(baseline.updatedAt)}`
            : 'This policy has never been saved; the defaults are in effect.'}
        </span>
      </div>

      <PolicyChangeModal
        isOpen={confirming}
        passwordDisable={passwordDisable}
        registrationRestricted={registrationRestricted}
        nextMode={form.mode}
        passwordOnly={passwordOnly}
        passkeyAccounts={passkeyAccounts}
        googleConfigured={googleConfigured}
        githubConfigured={githubConfigured}
        typed={typed}
        onTyped={setTyped}
        isSaving={update.isPending}
        onCancel={() => setConfirming(false)}
        onConfirm={commit}
      />
    </Page>
  );
}

function PolicyChangeModal({
  isOpen,
  passwordDisable,
  registrationRestricted,
  nextMode,
  passwordOnly,
  passkeyAccounts,
  googleConfigured,
  githubConfigured,
  typed,
  onTyped,
  isSaving,
  onCancel,
  onConfirm,
}: {
  isOpen: boolean;
  passwordDisable: boolean;
  registrationRestricted: boolean;
  nextMode: RegistrationMode;
  passwordOnly: number;
  passkeyAccounts: number;
  googleConfigured: boolean;
  githubConfigured: boolean;
  typed: string;
  onTyped: (value: string) => void;
  isSaving: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const styles = useStyles2(getStyles);
  const providers = [googleConfigured ? 'Google' : null, githubConfigured ? 'GitHub' : null].filter(
    Boolean,
  );

  return (
    <Modal
      title="Confirm sign-in policy changes"
      isOpen={isOpen}
      onDismiss={onCancel}
      width={520}
      hideCloseButton
    >
      <div className={styles.modalBody}>
        {passwordDisable ? (
          <>
            <Alert severity="warning" title="Password sign-in will be turned off">
              Accounts without a passkey or a linked provider will not be able to sign in.
            </Alert>
            <ul className={styles.confirmList}>
              <li>{passwordOnly.toLocaleString()} password-only account(s).</li>
              <li>{passkeyAccounts.toLocaleString()} account(s) already use a passkey.</li>
              <li>
                {providers.length > 0
                  ? `Configured providers: ${providers.join(' and ')}.`
                  : 'No external provider is configured.'}
              </li>
            </ul>
            <Field label={`Type "${PASSWORD_DISABLE_PHRASE}" to confirm`}>
              <Input
                value={typed}
                onChange={(event) => onTyped(event.target.value)}
                autoFocus
                autoComplete="off"
                aria-label="Type the confirmation phrase"
              />
            </Field>
          </>
        ) : null}

        {registrationRestricted ? (
          <Alert severity="warning" title="New sign-ups will be restricted">
            {nextMode === 'invite_only'
              ? 'New accounts will be created only for addresses with a pending organisation invitation.'
              : 'No new accounts can be created on this deployment.'}
          </Alert>
        ) : null}

        <div className={styles.modalActions}>
          <Button variant="secondary" fill="text" onClick={onCancel}>
            Cancel
          </Button>
          <Button
            variant={passwordDisable ? 'destructive' : 'primary'}
            loading={isSaving}
            disabled={passwordDisable && typed.trim() !== PASSWORD_DISABLE_PHRASE}
            onClick={onConfirm}
          >
            Save changes
          </Button>
        </div>
      </div>
    </Modal>
  );
}

function NavigationGuard({ dirty }: { dirty: boolean }) {
  const router = useRouter({ warn: false });
  if (!router) return null;

  return <BlockingGuard dirty={dirty} />;
}

function BlockingGuard({ dirty }: { dirty: boolean }) {
  const blocker = useBlocker({
    shouldBlockFn: () => dirty,
    withResolver: true,
    enableBeforeUnload: () => dirty,
  });

  return (
    <ConfirmModal
      isOpen={blocker.status === 'blocked'}
      title="Discard unsaved changes?"
      body="The sign-in policy has edits that have not been saved."
      confirmText="Discard changes"
      destructive
      onConfirm={() => blocker.proceed?.()}
      onDismiss={() => blocker.reset?.()}
    />
  );
}

function Section({
  title,
  description,
  notice,
  children,
}: {
  title: string;
  description: string;
  notice?: React.ReactNode;
  children: React.ReactNode;
}) {
  const styles = useStyles2(getStyles);

  return (
    <section className={styles.card}>
      <header className={styles.header}>
        <h3 className={styles.title}>{title}</h3>
        <p className={styles.description}>{description}</p>
      </header>
      {notice}
      <div className={styles.rows}>{children}</div>
    </section>
  );
}

function Row({
  label,
  description,
  children,
}: {
  label: string;
  description?: string;
  children: React.ReactNode;
}) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.row}>
      <div className={styles.rowText}>
        <span className={styles.rowLabel}>{label}</span>
        {description ? <span className={styles.rowDescription}>{description}</span> : null}
      </div>
      <div className={styles.rowControl}>{children}</div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2), maxWidth: 980 }),
  pageActions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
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
  rows: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  scopeList: css({
    margin: 0,
    paddingLeft: theme.spacing(2),
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.75),
  }),
  readOnlyBody: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: theme.spacing(1),
  }),
  row: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(180px, 260px) minmax(0, 1fr)',
    gap: theme.spacing(2),
    alignItems: 'start',
    [theme.breakpoints.down('md')]: { gridTemplateColumns: '1fr' },
  }),
  rowText: css({ display: 'flex', flexDirection: 'column', gap: 2 }),
  rowLabel: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  rowDescription: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  rowControl: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1), minWidth: 0 }),
  hint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  fieldError: css({ color: theme.colors.error.text, fontSize: theme.typography.sm.fontSize }),
  lastSaved: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  modalBody: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  modalActions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  confirmList: css({
    margin: 0,
    paddingLeft: theme.spacing(2),
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
});
