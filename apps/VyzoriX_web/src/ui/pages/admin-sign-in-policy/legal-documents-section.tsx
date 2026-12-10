import { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import {
  Alert,
  Button,
  ConfirmModal,
  Field,
  InfoBox,
  Input,
  LoadingPlaceholder,
  TextArea,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import {
  useAdminLegalDocuments,
  usePublishLegalDocument,
  useUpdateLegalInstanceAdmin,
  type LegalDocument,
  type LegalInstanceAdmin,
  type LegalKind,
} from '@/hooks/legal';
import { formatDateTime } from '@/ui/pages/profile/profile-page';

const KINDS: { kind: LegalKind; defaultTitle: string }[] = [
  { kind: 'terms', defaultTitle: 'Terms of service' },
  { kind: 'privacy', defaultTitle: 'Privacy policy' },
  { kind: 'cookies', defaultTitle: 'Cookie policy' },
  { kind: 'security', defaultTitle: 'Security overview' },
];

const TEMPLATES: Record<LegalKind, string> = {
  terms: `<h2 id="agreement">Agreement to these terms</h2>
<p>These terms govern use of this deployment of the Vyzorix console, administered by &lt;instance admin name&gt; ("we", "us"). Contact &lt;contact email&gt;. Governing law: &lt;jurisdiction&gt;.</p>

<h2 id="accounts">Accounts and security</h2>
<p>You are responsible for your account, its credentials and every action taken through it.</p>

<h2 id="device-access">Authorized device access</h2>
<p>You may use the console only with devices you own or are authorized to manage. You confirm that you have the device owner's permission to open shells, run commands, read files and receive telemetry.</p>

<h2 id="monitoring">Monitoring and recordings</h2>
<p>Commands, terminal sessions, file operations and local-mode audit events may be recorded and retained for security and support.</p>

<h2 id="acceptable-use">Acceptable use</h2>
<p>Do not use the service to access devices without permission, to break the law, or to interfere with the service or other users.</p>

<h2 id="availability">Availability and warranty</h2>
<p>The service is provided as available. &lt;Describe any warranty position and support commitment.&gt;</p>

<h2 id="liability">Liability</h2>
<p>&lt;Describe the liability position permitted by your jurisdiction.&gt;</p>

<h2 id="termination">Termination and changes</h2>
<p>We may suspend or end access for a breach of these terms. We will publish a new version before changing these terms, and you will be asked to accept it.</p>

<h2 id="contact">Contact</h2>
<p>Questions about these terms: &lt;contact email&gt;.</p>`,
  privacy: `<h2 id="controller">Controller</h2>
<p>&lt;instance admin name&gt; is the controller of the personal data processed by this deployment. Contact &lt;contact email&gt;. Jurisdiction: &lt;jurisdiction&gt;.</p>

<h2 id="data-we-process">Data we process</h2>
<ul>
  <li>Account details: name, email address, sign-in methods.</li>
  <li>Device data: device identifiers such as IMEI, model, status and telemetry.</li>
  <li>Operations: commands, terminal sessions, file operations, alerts and audit events.</li>
  <li>Technical data: IP address and user agent recorded with security events and consent.</li>
</ul>

<h2 id="why">Why we process it</h2>
<p>To operate the service, authenticate you, run commands on your devices, keep the deployment secure, support you, and meet legal obligations.</p>

<h2 id="retention">Retention</h2>
<p>&lt;State how long each category is kept and what triggers deletion.&gt;</p>

<h2 id="subprocessors">Subprocessors</h2>
<p>&lt;Name hosting, email, OAuth, push and analytics providers, or state that none are used.&gt;</p>

<h2 id="rights">Your rights</h2>
<p>You may request access, correction or deletion of your personal data, subject to legal obligations. Contact &lt;contact email&gt;.</p>

<h2 id="security">Security</h2>
<p>Access is authenticated and authorized. Terminal sessions, local-mode operations and policy changes are audited.</p>

<h2 id="changes">Changes</h2>
<p>We will publish a new version before changing this policy, and you will be asked to accept it.</p>`,
  cookies: `<h2 id="what">What cookies are</h2>
<p>Cookies are small text files stored by your browser. This deployment also uses local storage for preferences.</p>

<h2 id="categories">Cookies we use</h2>
<ul>
  <li><strong>Essential:</strong> sign-in session and CSRF protection.</li>
  <li><strong>Preferences:</strong> theme, density, reduced motion and language.</li>
  <li><strong>Analytics:</strong> optional, consent-based measurement.</li>
</ul>

<h2 id="managing">Managing cookies</h2>
<p>You can accept or decline optional analytics from the consent banner, and block or delete cookies in your browser settings. Blocking essential cookies prevents sign-in.</p>

<h2 id="contact">Contact</h2>
<p>Questions: &lt;contact email&gt;.</p>`,
  security: `<h2 id="overview">Overview</h2>
<p>This deployment is designed around signed commands, least-privilege access and a complete audit trail.</p>

<h2 id="controls">Controls</h2>
<ul>
  <li>Commands are signed per device.</li>
  <li>High-risk actions can require multi-factor authentication or a step-up proof.</li>
  <li>Permissions are scoped to a device or the estate.</li>
  <li>Sessions have idle and absolute limits and can be revoked.</li>
  <li>Device, terminal and policy actions are audited.</li>
</ul>

<h2 id="responsibilities">Your responsibilities</h2>
<p>Use strong, unique credentials, enable multi-factor authentication, keep devices updated, and review access regularly.</p>

<h2 id="reporting">Reporting a vulnerability</h2>
<p>Contact &lt;security contact&gt; with enough detail to reproduce the issue. Please do not access data that is not yours or disclose the issue publicly before it has been fixed.</p>`,
};

function toLocalInput(ms: number): string {
  const date = new Date(ms);
  const pad = (value: number) => String(value).padStart(2, '0');

  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function fromLocalInput(value: string): number {
  const parsed = new Date(value).getTime();

  return Number.isFinite(parsed) ? parsed : Date.now();
}

export function LegalDocumentsSection({ readOnly }: { readOnly: boolean }) {
  const styles = useStyles2(getStyles);
  const query = useAdminLegalDocuments(true);

  return (
    <section className={styles.card}>
      <header className={styles.header}>
        <h3 className={styles.title}>Legal documents</h3>
        <p className={styles.description}>
          Publish the terms, privacy, cookie and security documents every account must accept.
          Upload HTML per kind; a new version is prompted at the next request, and accepted
          versions are recorded per account.
        </p>
      </header>

      <InfoBox title="Versions are immutable" icon="shield">
        The text of a published version never changes. Publishing new wording means publishing a new
        version, so the record of what each account accepted always matches what it saw. A future
        effective date schedules the version without asking anyone yet.
      </InfoBox>

      <InfoBox title="Templates are a starting point, not legal advice" icon="info">
        The editor can insert a template with the sections this product usually needs, including
        authorized device access and terminal recording. Replace every placeholder and have counsel
        review the published text.
      </InfoBox>

      {query.isLoading ? <LoadingPlaceholder text="Reading the current documents…" /> : null}
      {query.isError ? (
        <ApiErrorSurface
          title="Could not read the legal documents"
          error={query.error}
          onRetry={() => void query.refetch()}
          mfaScope="instance"
        />
      ) : null}

      {query.data ? (
        <InstanceAdminDetails admin={query.data.instance_admin} readOnly={readOnly} />
      ) : null}

      {query.data ? (
        <div className={styles.editors}>
          {KINDS.map((entry) => (
            <DocumentEditor
              key={entry.kind}
              kind={entry.kind}
              defaultTitle={entry.defaultTitle}
              current={(query.data.documents ?? []).find((doc) => doc.kind === entry.kind)}
              history={(query.data.history ?? []).filter((doc) => doc.kind === entry.kind)}
              readOnly={readOnly}
            />
          ))}
        </div>
      ) : null}
    </section>
  );
}

interface InstanceAdminForm {
  name: string;
  contactEmail: string;
  jurisdiction: string;
  dpaLink: string;
}

function instanceAdminForm(admin?: LegalInstanceAdmin): InstanceAdminForm {
  return {
    name: admin?.name ?? '',
    contactEmail: admin?.contact_email ?? '',
    jurisdiction: admin?.jurisdiction ?? '',
    dpaLink: admin?.dpa_link ?? '',
  };
}

function InstanceAdminDetails({
  admin,
  readOnly,
}: {
  admin?: LegalInstanceAdmin;
  readOnly: boolean;
}) {
  const styles = useStyles2(getStyles);
  const update = useUpdateLegalInstanceAdmin();
  const [form, setForm] = useState<InstanceAdminForm>(() => instanceAdminForm(admin));
  const [baseline, setBaseline] = useState<InstanceAdminForm>(() => instanceAdminForm(admin));
  const dirty = JSON.stringify(form) !== JSON.stringify(baseline);
  const dirtyRef = useRef(dirty);
  dirtyRef.current = dirty;

  useEffect(() => {
    if (dirtyRef.current) return;
    const next = instanceAdminForm(admin);
    setForm(next);
    setBaseline(next);
  }, [admin]);

  const email = form.contactEmail.trim();
  const emailInvalid = email !== '' && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email);
  const link = form.dpaLink.trim();
  const linkInvalid = link !== '' && !/^https?:\/\/\S+$/i.test(link);

  const save = () => {
    update.mutate(
      {
        name: form.name.trim(),
        contact_email: email,
        jurisdiction: form.jurisdiction.trim(),
        dpa_link: link,
      },
      {
        onSuccess: (data) => {
          const next = instanceAdminForm(data ?? undefined);
          setForm(next);
          setBaseline(next);
          notifySuccess('Instance admin details saved', 'The public legal page now shows them.');
        },
        onError: (error) =>
          notifyError('Could not save the instance admin details', describeError(error)),
      },
    );
  };

  return (
    <section className={styles.editor}>
      <header className={styles.header}>
        <h3 className={styles.title}>Instance admin details</h3>
        <p className={styles.description}>
          Who administers this deployment. These details appear on the public legal page and the
          consent screen.
        </p>
      </header>

      <div className={styles.fields}>
        <Field label="Instance admin name">
          <Input
            value={form.name}
            onChange={(event) => setForm({ ...form, name: event.target.value })}
            disabled={readOnly}
            placeholder="Acme Devices Ltd"
          />
        </Field>
        <Field
          label="Contact email"
          error={emailInvalid ? 'Enter a valid email address.' : undefined}
        >
          <Input
            type="email"
            value={form.contactEmail}
            onChange={(event) => setForm({ ...form, contactEmail: event.target.value })}
            disabled={readOnly}
            invalid={emailInvalid}
            placeholder="legal@example.com"
          />
        </Field>
        <Field label="Jurisdiction">
          <Input
            value={form.jurisdiction}
            onChange={(event) => setForm({ ...form, jurisdiction: event.target.value })}
            disabled={readOnly}
            placeholder="England and Wales"
          />
        </Field>
        <Field
          label="DPA link"
          description="Optional http(s) link to the data processing addendum."
          error={linkInvalid ? 'Use an http or https URL.' : undefined}
        >
          <Input
            type="url"
            value={form.dpaLink}
            onChange={(event) => setForm({ ...form, dpaLink: event.target.value })}
            disabled={readOnly}
            invalid={linkInvalid}
            placeholder="https://example.com/dpa"
          />
        </Field>
      </div>

      <div className={styles.actions}>
        <Button
          variant="primary"
          size="sm"
          onClick={save}
          loading={update.isPending}
          disabled={readOnly || !dirty || emailInvalid || linkInvalid}
        >
          Save instance admin details
        </Button>
      </div>
    </section>
  );
}

function DocumentEditor({
  kind,
  defaultTitle,
  current,
  history,
  readOnly,
}: {
  kind: LegalKind;
  defaultTitle: string;
  current: LegalDocument | undefined;
  history: LegalDocument[];
  readOnly: boolean;
}) {
  const styles = useStyles2(getStyles);
  const publish = usePublishLegalDocument();
  const [version, setVersion] = useState(current?.version ?? '1');
  const [title, setTitle] = useState(current?.title ?? defaultTitle);
  const [body, setBody] = useState(current?.body_html || current?.body_md || '');
  const [effectiveAt, setEffectiveAt] = useState(toLocalInput(Date.now()));
  const [preview, setPreview] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [confirmingTemplate, setConfirmingTemplate] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const dirtyRef = useRef(false);

  const currentBody = current?.body_html || current?.body_md || '';
  const baseline = {
    version: current?.version ?? '1',
    title: current?.title ?? defaultTitle,
    body: currentBody,
  };
  dirtyRef.current =
    version.trim() !== baseline.version ||
    title.trim() !== baseline.title ||
    body.trim() !== baseline.body;

  useEffect(() => {
    if (!current) return;
    if (dirtyRef.current) return;

    setVersion(current.version);
    setTitle(current.title);
    setBody(current.body_html || current.body_md);
    setEffectiveAt(toLocalInput(current.effective_at));
  }, [current]);

  const nextEffective = fromLocalInput(effectiveAt);
  const scheduled = nextEffective > Date.now() + 60_000;
  const effectiveChanged = current !== undefined && effectiveAt !== toLocalInput(current.effective_at);
  const sameVersion =
    current !== undefined &&
    version.trim() === current.version &&
    (title.trim() !== current.title || body.trim() !== currentBody || effectiveChanged);
  const unchanged =
    current !== undefined &&
    version.trim() === current.version &&
    title.trim() === current.title &&
    body.trim() === currentBody &&
    !effectiveChanged;

  const uploadHtml = (file: File | undefined) => {
    if (!file) return;
    void file.text().then((text) => setBody(text)).catch(() => undefined);
  };

  const submit = () => {
    setError(null);
    publish.mutate(
      {
        kind,
        version: version.trim(),
        title: title.trim(),
        body_html: body.trim(),
        effective_at: nextEffective,
      },
      {
        onSuccess: (data) => {
          setConfirming(false);
          setPreview(false);
          setVersion(data.version);
          setTitle(data.title);
          setBody(data.body_html || data.body_md);
          setEffectiveAt(toLocalInput(data.effective_at));
          notifySuccess(
            `${data.title} published`,
            data.effective_at > Date.now()
              ? `Version ${data.version} takes effect on ${formatDateTime(data.effective_at)}.`
              : `Version ${data.version} is now current.`,
          );
        },
        onError: (err) => {
          setConfirming(false);
          const message = describeError(err);
          setError(message);
          notifyError('Could not publish the document', message);
        },
      },
    );
  };

  const requestPublish = () => {
    setError(null);
    if (sameVersion) {
      setError('Publish a new version to change the text or the effective date.');
      return;
    }
    setConfirming(true);
  };

  const insertTemplate = () => {
    setBody(TEMPLATES[kind]);
    setConfirmingTemplate(false);
  };

  const requestTemplate = () => {
    if (body.trim()) {
      setConfirmingTemplate(true);
      return;
    }
    insertTemplate();
  };

  return (
    <section className={styles.editor}>
      <header className={styles.editorHead}>
        <h4 className={styles.editorTitle}>{defaultTitle}</h4>
        <span className={styles.current}>
          {current ? `Current version ${current.version}` : 'Not published yet'}
        </span>
      </header>

      {error ? (
        <Alert severity="error" title="Could not publish">
          {error}
        </Alert>
      ) : null}

      {sameVersion ? (
        <Alert severity="warning" title="Version already published">
          Version {version.trim()} exists with different text. Publish a new version so accounts are
          asked to accept the new wording.
        </Alert>
      ) : null}

      <div className={styles.fields}>
        <Field
          label="Version"
          description="Immutable. Use a new value when the text changes."
        >
          <Input
            value={version}
            onChange={(event) => setVersion(event.target.value)}
            disabled={readOnly}
            placeholder="2027-01"
          />
        </Field>
        <Field label="Title">
          <Input
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            disabled={readOnly}
          />
        </Field>
        <Field
          label="Effective date"
          description="When accounts start being asked to accept this version."
        >
          <Input
            type="datetime-local"
            value={effectiveAt}
            onChange={(event) => setEffectiveAt(event.target.value)}
            disabled={readOnly}
          />
        </Field>
      </div>

      <Field
        label="HTML document"
        description="Paste the HTML, or choose a .html file to load it. The server sanitises the markup before publishing."
      >
        <TextArea
          rows={14}
          value={body}
          onChange={(event) => setBody(event.target.value)}
          disabled={readOnly}
          placeholder="<h2>Section</h2><p>…</p>"
        />
      </Field>

      <Field label="Upload an HTML file">
        <input
          className={styles.fileInput}
          type="file"
          accept=".html,.htm,text/html"
          disabled={readOnly}
          onChange={(event) => uploadHtml(event.target.files?.[0])}
        />
      </Field>

      <div className={styles.previewHead}>
        <div className={styles.previewActions}>
          <Button variant="secondary" size="sm" onClick={() => setPreview((value) => !value)}>
            {preview ? 'Hide preview' : 'Preview as users see it'}
          </Button>
          <Button variant="secondary" size="sm" onClick={requestTemplate} disabled={readOnly}>
            Insert template
          </Button>
        </div>
        {scheduled ? (
          <span className={styles.scheduled}>
            Scheduled for {formatDateTime(nextEffective)}
          </span>
        ) : null}
      </div>

      {preview ? (
        <div className={styles.previewHtml} dangerouslySetInnerHTML={{ __html: body }} />
      ) : null}

      <div className={styles.actions}>
        <Button
          variant="primary"
          size="sm"
          loading={publish.isPending}
          disabled={readOnly || !version.trim() || !title.trim() || !body.trim() || sameVersion || unchanged}
          onClick={requestPublish}
        >
          Publish
        </Button>
      </div>

      {history.length > 0 ? (
        <div className={styles.history}>
          <h5 className={styles.historyTitle}>Version history</h5>
          <ul className={styles.historyList}>
            {history.map((doc) => {
              const status =
                doc.version === current?.version ? 'current' : doc.scheduled ? 'scheduled' : 'superseded';

              return (
                <li key={doc.version} className={styles.historyRow}>
                  <span className={styles.historyVersion}>v{doc.version}</span>
                  <span className={styles.historyMeta}>
                    {doc.scheduled ? 'Scheduled' : 'Effective'} {formatDateTime(doc.effective_at)}
                    {doc.published_at ? ` · published ${formatDateTime(doc.published_at)}` : ''}
                  </span>
                  <span className={styles.historyMeta}>
                    {Number(doc.accepted_accounts ?? 0).toLocaleString()} /{' '}
                    {Number(doc.total_accounts ?? 0).toLocaleString()} accepted
                  </span>
                  <span className={styles.historyStatus}>{status}</span>
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}

      <ConfirmModal
        isOpen={confirmingTemplate}
        title="Replace the current text?"
        body="Inserting the template replaces the text in the editor. Nothing is published until you choose Publish."
        confirmText="Insert template"
        destructive
        onConfirm={insertTemplate}
        onDismiss={() => setConfirmingTemplate(false)}
      />

      <ConfirmModal
        isOpen={confirming}
        title={`Publish ${defaultTitle.toLowerCase()}?`}
        body={
          scheduled
            ? `Version ${version.trim()} will take effect on ${formatDateTime(nextEffective)}. Accounts will be asked to accept it then.`
            : `Version ${version.trim()} becomes current immediately. Every account will be asked to accept it at its next request.`
        }
        confirmText="Publish version"
        destructive={!scheduled}
        isConfirming={publish.isPending}
        onConfirm={submit}
        onDismiss={() => setConfirming(false)}
      />
    </section>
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
  editors: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(360px, 1fr))',
    gap: theme.spacing(2),
  }),
  editor: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2),
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  editorHead: css({
    display: 'flex',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  editorTitle: css({
    margin: 0,
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  current: css({ color: theme.colors.text.secondary, fontSize: theme.typography.size.xs }),
  fields: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  previewHead: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  previewActions: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap' }),
  scheduled: css({ color: theme.colors.warning.text, fontSize: theme.typography.sm.fontSize }),
  preview: css({
    margin: 0,
    padding: theme.spacing(1.5),
    maxHeight: 240,
    overflow: 'auto',
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'pre-wrap',
  }),
  previewHtml: css({
    padding: theme.spacing(1.5),
    maxHeight: 320,
    overflow: 'auto',
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.7,
    '& h2': {
      margin: '16px 0 8px',
      fontSize: theme.typography.md.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    },
    '& h3': {
      margin: '14px 0 6px',
      fontSize: theme.typography.base.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    },
    '& p': { margin: '0 0 10px' },
    '& ul, & ol': { margin: '0 0 10px', paddingLeft: 20 },
    '& li': { marginBottom: 4 },
    '& a': { color: theme.colors.text.link },
  }),
  fileInput: css({
    display: 'block',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  actions: css({ display: 'flex', justifyContent: 'flex-end' }),
  history: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  historyTitle: css({
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.secondary,
  }),
  historyList: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
  }),
  historyRow: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(48px, auto) minmax(0, 1.2fr) minmax(0, 1fr) auto',
    gap: theme.spacing(1),
    alignItems: 'baseline',
    paddingBottom: theme.spacing(0.5),
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    fontSize: theme.typography.sm.fontSize,
  }),
  historyVersion: css({ fontWeight: theme.typography.fontWeightMedium }),
  historyMeta: css({ color: theme.colors.text.secondary }),
  historyStatus: css({ color: theme.colors.text.secondary, textTransform: 'capitalize' }),
});
