import { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import {
  Alert,
  Button,
  Combobox,
  ConfirmModal,
  Field,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Switch,
  TextArea,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import {
  useDeleteOrganizationOIDC,
  useOrganizationOIDC,
  useSaveOrganizationOIDC,
  useTestOrganizationOIDC,
  type OrganizationOIDCConfig,
} from '@/hooks/organization';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { DOCS_SSO } from './doc-links';

const ROLE_OPTIONS: ComboboxOption<string>[] = [
  { value: 'viewer', label: 'Viewer' },
  { value: 'operator', label: 'Operator' },
  { value: 'admin', label: 'Administrator' },
];

interface OIDCForm {
  enabled: boolean;
  issuer: string;
  clientId: string;
  clientSecret: string;
  buttonLabel: string;
  defaultRole: string;
  scopes: string;
  domains: string;
  autoProvision: boolean;
}

function formFromConfig(config?: OrganizationOIDCConfig): OIDCForm {
  return {
    enabled: config?.enabled ?? false,
    issuer: config?.issuer ?? '',
    clientId: config?.client_id ?? '',
    clientSecret: '',
    buttonLabel: config?.button_label || 'Continue with SSO',
    defaultRole: config?.default_role || 'viewer',
    scopes: (config?.scopes ?? ['openid', 'email', 'profile']).join(' '),
    domains: (config?.allowed_email_domains ?? []).join('\n'),
    autoProvision: config?.auto_provision ?? true,
  };
}

function entries(value: string): string[] {
  return value
    .split(/[\s,]+/)
    .map((entry) => entry.trim())
    .filter(Boolean);
}

function isLoopback(host: string): boolean {
  return host === 'localhost' || host === '127.0.0.1' || host === '[::1]' || host === '::1';
}

function issuerProblem(value: string): string | null {
  try {
    const parsed = new URL(value.trim());
    if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
      return 'Use an https URL (http is allowed only for loopback development).';
    }
    if (parsed.protocol === 'http:' && !isLoopback(parsed.hostname)) {
      return 'Use https.';
    }

    return null;
  } catch {
    return 'Enter a full URL such as https://id.example.com.';
  }
}

export function SsoPolicyTab() {
  const styles = useStyles2(getStyles);
  const organizationId = useCurrentOrganizationId();
  const { can, isLoading: capsLoading } = useCapabilities();
  const query = useOrganizationOIDC(organizationId);
  const save = useSaveOrganizationOIDC(organizationId ?? '');
  const remove = useDeleteOrganizationOIDC(organizationId ?? '');
  const test = useTestOrganizationOIDC(organizationId ?? '');

  const [form, setForm] = useState<OIDCForm>(() => formFromConfig());
  const [baseline, setBaseline] = useState<OIDCForm>(() => formFromConfig());
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const dirty = JSON.stringify(form) !== JSON.stringify(baseline);
  const dirtyRef = useRef(dirty);
  dirtyRef.current = dirty;

  useEffect(() => {
    if (dirtyRef.current) return;
    const next = formFromConfig(query.data);
    setForm(next);
    setBaseline(next);
  }, [query.data]);

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  if (!organizationId) return <LoadingPlaceholder text="Loading the organisation…" />;
  if (query.isLoading) return <LoadingPlaceholder text="Loading the SSO configuration…" />;
  if (query.isError) {
    return (
      <Alert severity="error" title="Could not read the SSO configuration">
        {describeError(query.error)}
      </Alert>
    );
  }

  const issuerError = form.issuer.trim()
    ? issuerProblem(form.issuer)
    : form.enabled
      ? 'An issuer URL is required.'
      : null;
  const missingClient = form.enabled && !form.clientId.trim();
  const missingSecret = form.enabled && !form.clientSecret.trim() && !query.data?.has_client_secret;
  const invalid = Boolean(issuerError || missingClient || missingSecret);

  const onSave = () => {
    setError(null);
    save.mutate(
      {
        issuer: form.issuer.trim(),
        client_id: form.clientId.trim(),
        ...(form.clientSecret.trim() ? { client_secret: form.clientSecret.trim() } : {}),
        scopes: entries(form.scopes),
        default_role: form.defaultRole,
        allowed_email_domains: entries(form.domains),
        auto_provision: form.autoProvision,
        enabled: form.enabled,
        button_label: form.buttonLabel.trim(),
      },
      {
        onSuccess: (data) => {
          const next = formFromConfig(data);
          setForm(next);
          setBaseline(next);
          notifySuccess('SSO configuration saved', 'The sign-in page can now offer this provider.');
        },
        onError: (err) => {
          const message = describeError(err);
          setError(message);
          notifyError('Could not save the SSO configuration', message);
        },
      },
    );
  };

  const onDelete = () => {
    remove.mutate(undefined, {
      onSuccess: () => {
        setConfirmDelete(false);
        const next = formFromConfig();
        setForm(next);
        setBaseline(next);
        notifySuccess('SSO removed', 'This organisation no longer offers SSO.');
      },
      onError: (err) => {
        setConfirmDelete(false);
        notifyError('Could not remove the SSO configuration', describeError(err));
      },
    });
  };

  return (
    <div className={styles.stack}>
      <DocHint
        href={DOCS_SSO}
        label="Organisation SSO documentation"
        newUser="New here? SSO lets your organization sign in with its own identity provider. The guide covers discovery, the callback URL, account matching, roles and the sign-in flow."
        returning={[
          'Welcome back. The SSO settings are below.',
          'Pick up where you left off: provider, callback URL, claim mapping.',
        ]}
        familiar={['Reference: provider, callback URL, account matching and roles.']}
      >
        Setting up an identity provider? The documentation covers discovery, the callback URL,
        account matching, roles and the sign-in flow.
      </DocHint>

      <InfoBox title="How this works" icon="shield">
        The organisation&apos;s identity provider signs people in. Accounts are matched by the
        provider&apos;s subject, then by verified email; new accounts are created only when automatic
        provisioning is on. A suspended member stays suspended.
      </InfoBox>

      {readOnly ? (
        <InfoBox title="Read only">You can see this configuration but not change it.</InfoBox>
      ) : null}

      {error ? (
        <Alert severity="error" title="Could not save">
          {error}
        </Alert>
      ) : null}

      {test.data ? (
        <Alert severity="success" title="Discovery succeeded">
          <div className={styles.endpoints}>
            <span>Issuer: {test.data.issuer}</span>
            <span>Authorization: {test.data.authorization_endpoint}</span>
            <span>Token: {test.data.token_endpoint}</span>
            <span>Keys: {test.data.jwks_uri}</span>
          </div>
        </Alert>
      ) : null}
      {test.isError ? (
        <Alert severity="error" title="Discovery failed">
          {describeError(test.error)}
        </Alert>
      ) : null}

      <section className={styles.panel}>
        <div className={styles.switches}>
          <Field label="Enabled" description="Offer this provider on the sign-in page.">
            <Switch
              checked={form.enabled}
              onChange={(event) => setForm({ ...form, enabled: event.target.checked })}
              disabled={readOnly}
              aria-label="Enable SSO"
            />
          </Field>
          <Field
            label="Automatic provisioning"
            description="Create an account for a verified email that has no account yet."
          >
            <Switch
              checked={form.autoProvision}
              onChange={(event) => setForm({ ...form, autoProvision: event.target.checked })}
              disabled={readOnly}
              aria-label="Automatic provisioning"
            />
          </Field>
        </div>

        <Field
          label="Issuer URL"
          required
          error={issuerError ?? undefined}
          description="The provider's discovery URL, for example https://id.example.com."
        >
          <Input
            type="url"
            value={form.issuer}
            onChange={(event) => setForm({ ...form, issuer: event.target.value })}
            disabled={readOnly}
            invalid={Boolean(issuerError)}
            placeholder="https://id.example.com"
          />
        </Field>

        <Field label="Client ID" required error={missingClient ? 'A client ID is required.' : undefined}>
          <Input
            value={form.clientId}
            onChange={(event) => setForm({ ...form, clientId: event.target.value })}
            disabled={readOnly}
            invalid={missingClient}
          />
        </Field>

        <Field
          label="Client secret"
          required={!query.data?.has_client_secret}
          error={missingSecret ? 'A client secret is required.' : undefined}
          description={
            query.data?.has_client_secret
              ? 'A secret is stored. Leave this blank to keep it.'
              : 'Stored encrypted. It is never shown again.'
          }
        >
          <Input
            type="password"
            value={form.clientSecret}
            onChange={(event) => setForm({ ...form, clientSecret: event.target.value })}
            disabled={readOnly}
            invalid={missingSecret}
            autoComplete="new-password"
            placeholder={query.data?.has_client_secret ? '••••••••' : ''}
          />
        </Field>

        <Field
          label="Callback URL"
          description="Register this exact URL as the redirect URI at the identity provider."
        >
          <Input value={query.data?.callback_url ?? ''} readOnly />
        </Field>

        <Field label="Sign-in button label">
          <Input
            value={form.buttonLabel}
            onChange={(event) => setForm({ ...form, buttonLabel: event.target.value })}
            disabled={readOnly}
            placeholder="Continue with SSO"
          />
        </Field>

        <div className={styles.grid}>
          <Field label="Default role" description="Used when a person is added through SSO.">
            <Combobox
              options={ROLE_OPTIONS}
              value={form.defaultRole}
              onChange={(value) => value && setForm({ ...form, defaultRole: value })}
              disabled={readOnly}
              aria-label="Default role"
            />
          </Field>
          <Field
            label="Scopes"
            description="Space or comma separated. openid is always included."
          >
            <Input
              value={form.scopes}
              onChange={(event) => setForm({ ...form, scopes: event.target.value })}
              disabled={readOnly}
            />
          </Field>
        </div>

        <Field
          label="Allowed email domains"
          description="One per line. Empty accepts every verified email the provider returns."
        >
          <TextArea
            rows={3}
            value={form.domains}
            onChange={(event) => setForm({ ...form, domains: event.target.value })}
            disabled={readOnly}
            placeholder="example.com"
          />
        </Field>

        <div className={styles.actions}>
          {query.data?.configured ? (
            <Button
              variant="secondary"
              size="sm"
              onClick={() => setConfirmDelete(true)}
              disabled={readOnly || remove.isPending}
            >
              Remove SSO
            </Button>
          ) : null}
          <Button
            variant="secondary"
            size="sm"
            onClick={() => test.mutate()}
            loading={test.isPending}
            disabled={!query.data?.configured || !form.issuer.trim()}
          >
            Test discovery
          </Button>
          <Button
            variant="primary"
            size="sm"
            onClick={onSave}
            loading={save.isPending}
            disabled={readOnly || !dirty || invalid}
          >
            Save SSO configuration
          </Button>
        </div>
      </section>

      <ConfirmModal
        isOpen={confirmDelete}
        title="Remove SSO?"
        body="People will no longer be able to sign in to this organisation through its identity provider. Existing accounts and memberships are kept."
        confirmText="Remove SSO"
        destructive
        isConfirming={remove.isPending}
        onConfirm={onDelete}
        onDismiss={() => setConfirmDelete(false)}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2), maxWidth: 880 }),
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
  }),
  switches: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))',
    gap: theme.spacing(2),
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))',
    gap: theme.spacing(2),
  }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1), flexWrap: 'wrap' }),
  endpoints: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    fontSize: theme.typography.sm.fontSize,
    overflowWrap: 'anywhere',
  }),
});
