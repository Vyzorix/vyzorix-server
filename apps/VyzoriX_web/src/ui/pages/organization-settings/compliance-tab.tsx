import { css } from '@emotion/css';
import { useState } from 'react';
import {
  Button,
  Combobox,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Switch,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import {
  useCompliancePolicy,
  useConsentLedger,
  useDeploymentPosture,
  useDeploymentRegion,
  useDsarQueue,
  useRequestDsar,
  useResolveDsar,
} from '@/hooks/organization/use-compliance';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { PolicyLoadError } from './policy-surfaces';

const REGION_OPTIONS = [
  { value: '', label: 'Not declared' },
  { value: 'eu', label: 'European Union' },
  { value: 'uk', label: 'United Kingdom' },
  { value: 'us', label: 'United States' },
  { value: 'ca', label: 'Canada' },
  { value: 'apac', label: 'Asia-Pacific' },
  { value: 'au', label: 'Australia' },
  { value: 'jp', label: 'Japan' },
  { value: 'kr', label: 'South Korea' },
  { value: 'sg', label: 'Singapore' },
  { value: 'in', label: 'India' },
  { value: 'br', label: 'Brazil' },
  { value: 'ch', label: 'Switzerland' },
  { value: 'ae', label: 'United Arab Emirates' },
  { value: 'za', label: 'South Africa' },
  { value: 'ke', label: 'Kenya' },
];

function formatWhen(value: number | undefined): string {
  if (!value) return '—';

  return new Date(value).toLocaleString();
}

export function ComplianceTab() {
  const styles = useStyles2(getStyles);
  const consents = useConsentLedger();
  const policy = useCompliancePolicy();
  const deployment = useDeploymentRegion();
  const posture = useDeploymentPosture();
  const queue = useDsarQueue();
  const requestDsar = useRequestDsar();
  const { fulfil, reject, isResolving } = useResolveDsar();
  const [userId, setUserId] = useState('');
  const [dsarReason, setDsarReason] = useState('');
  const [resolution, setResolution] = useState('');
  const [regionsDraft, setRegionsDraft] = useState<string | null>(null);
  const [countriesDraft, setCountriesDraft] = useState<string | null>(null);

  const regionValue = policy.region;
  const regionsText = regionsDraft ?? policy.regions.join(', ');
  const countriesText = countriesDraft ?? policy.countries.join(', ');

  const saveRegion = async (value: string) => {
    try {
      await policy.saveRegion(value);
      notifySuccess('Residency saved', 'The declaration applies to this organisation.');
    } catch (error) {
      notifyError('Could not save the residency', describeError(error));
    }
  };

  const saveRegions = async () => {
    const next = regionsText
      .split(',')
      .map((value) => value.trim())
      .filter(Boolean);
    try {
      await policy.saveRegions(next);
      setRegionsDraft(null);
      notifySuccess('Compliance regions saved', 'The declaration applies to this organisation.');
    } catch (error) {
      notifyError('Could not save the regions', describeError(error));
    }
  };

  const saveCountries = async () => {
    const next = countriesText
      .split(',')
      .map((value) => value.trim().toUpperCase())
      .filter(Boolean);
    try {
      await policy.saveCountries(next);
      setCountriesDraft(null);
      notifySuccess('Allowed countries saved', 'The restriction applies to this organisation.');
    } catch (error) {
      notifyError('Could not save the countries', describeError(error));
    }
  };

  const onRequest = async () => {
    try {
      await requestDsar.request(userId.trim(), dsarReason.trim());
      setDsarReason('');
      notifySuccess('Request recorded', 'It is waiting in the queue below.');
    } catch (error) {
      notifyError('Could not record the request', describeError(error));
    }
  };

  const onFulfil = async (requestId: string | undefined) => {
    if (!requestId) return;
    try {
      await fulfil(requestId);
      notifySuccess('Bundle downloaded', 'The request is fulfilled and the read is audited.');
    } catch (error) {
      notifyError('Could not fulfil the request', describeError(error));
    }
  };

  const onReject = async (requestId: string | undefined) => {
    if (!requestId) return;
    try {
      await reject(requestId, resolution.trim());
      setResolution('');
      notifySuccess('Request rejected', 'The decision is recorded.');
    } catch (error) {
      notifyError('Could not reject the request', describeError(error));
    }
  };

  return (
    <div className={styles.stack}>
      <InfoBox title="Compliance workflow">
        The consent ledger and a member's data bundle are the two records a data-subject request
        needs. Residency and regional rules are declarations: storage placement and regional
        enforcement remain infrastructure decisions.
      </InfoBox>

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Declarations</h3>
        <div className={styles.actions}>
          <span className={styles.label}>Data residency</span>
          <Combobox
            options={REGION_OPTIONS}
            value={regionValue}
            disabled={policy.isSaving}
            onChange={(next) => void saveRegion(next ?? '')}
            aria-label="Data residency region"
          />
        </div>
        <div className={styles.actions}>
          <span className={styles.label}>Compliance regions</span>
          <Input
            value={regionsText}
            disabled={policy.isSaving}
            placeholder="eu, uk"
            onChange={(event) => setRegionsDraft(event.target.value)}
            aria-label="Compliance regions"
          />
          <Button
            variant="secondary"
            onClick={() => void saveRegions()}
            disabled={policy.isSaving || regionsDraft === null}
          >
            Save regions
          </Button>
        </div>
        <div className={styles.actions}>
          <span className={styles.label}>This deployment</span>
          <Text variant="sm" color="secondary">
            {deployment.region || posture.region || 'no region declared'}
            {posture.restricted
              ? ` · access limited to ${posture.allowedCountries.join(', ') || 'the allow-list'}`
              : ' · no country restriction configured'}
            {posture.callerCountry ? ` · you are in ${posture.callerCountry}` : ''}
            {posture.permitted ? '' : ' · your country is not permitted'}
          </Text>
        </div>
        <div className={styles.actions}>
          <span className={styles.label}>Data-subject SLA</span>
          <Input
            type="number"
            min={0}
            max={365}
            value={String(policy.slaDays)}
            disabled={policy.isSaving}
            onChange={(event) => void policy.saveSla(Number(event.target.value) || 0)}
            aria-label="Data-subject request SLA days"
          />
          <Text variant="sm" color="secondary">
            Days to answer a request. 0 sets no deadline.
          </Text>
        </div>
        <div className={styles.actions}>
          <span className={styles.label}>Keep consent proof</span>
          <Switch
            checked={policy.retainConsents}
            disabled={policy.isSaving}
            onChange={(event) => void policy.saveRetainConsents(event.target.checked)}
            aria-label="Keep consent records after erasure"
          />
          <Text variant="sm" color="secondary">
            Copy accepted legal documents to an archive before an erased account&apos;s live
            consents cascade away.
          </Text>
        </div>
        <div className={styles.actions}>
          <span className={styles.label}>Allowed countries</span>
          <Input
            value={countriesText}
            disabled={policy.isSaving}
            placeholder="DE, FR, NL (empty allows every country)"
            onChange={(event) => setCountriesDraft(event.target.value)}
            aria-label="Allowed countries"
          />
          <Button
            variant="secondary"
            onClick={() => void saveCountries()}
            disabled={policy.isSaving || countriesDraft === null}
          >
            Save countries
          </Button>
        </div>
      </section>

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Data-subject requests</h3>
        <Text variant="sm" color="secondary">
          Record a request for one member&apos;s data bundle. Fulfilling it downloads the profile,
          consents, devices, sessions, audit entries, access log and erasure requests; the read is
          audited.
        </Text>
        <div className={styles.actions}>
          <Input
            value={userId}
            onChange={(event) => setUserId(event.target.value)}
            placeholder="Member user ID"
            aria-label="DSAR user id"
          />
          <Input
            value={dsarReason}
            onChange={(event) => setDsarReason(event.target.value)}
            placeholder="Why the request was made"
            aria-label="DSAR reason"
          />
          <Button
            variant="secondary"
            onClick={() => void onRequest()}
            loading={requestDsar.isRequesting}
            disabled={requestDsar.isRequesting || userId.trim() === ''}
          >
            Record request
          </Button>
        </div>

        {queue.isLoading ? (
          <LoadingPlaceholder text="Loading requests…" />
        ) : queue.requests.length === 0 ? (
          <Text variant="sm" color="secondary">
            There are no data-subject requests.
          </Text>
        ) : (
          <div className={styles.rows}>
            {queue.requests.map((entry) => (
              <div key={entry.id} className={styles.row}>
                <div className={styles.info}>
                  <Text weight="medium">
                    {entry.status} · {entry.user_id}
                  </Text>
                  <Text variant="sm" color="secondary">
                    Requested by {entry.requested_by ?? '—'} · {formatWhen(entry.requested_at)}
                    {entry.due_at
                      ? ` · due ${formatWhen(entry.due_at)}${entry.status === 'pending' && (entry.due_at ?? 0) < Date.now() ? ' (overdue)' : ''}`
                      : ''}
                    {entry.reason ? ` · ${entry.reason}` : ''}
                    {entry.resolution ? ` · ${entry.resolution}` : ''}
                  </Text>
                </div>
                {entry.status === 'pending' ? (
                  <div className={styles.actions}>
                    <Input
                      value={resolution}
                      onChange={(event) => setResolution(event.target.value)}
                      placeholder="Rejection reason (optional)"
                      aria-label={`Resolution for ${entry.id ?? 'request'}`}
                    />
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={isResolving}
                      onClick={() => void onFulfil(entry.id)}
                    >
                      Fulfil
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={isResolving}
                      onClick={() => void onReject(entry.id)}
                    >
                      Reject
                    </Button>
                  </div>
                ) : null}
              </div>
            ))}
          </div>
        )}
      </section>

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Consent ledger</h3>
        {consents.isLoading ? (
          <LoadingPlaceholder text="Loading consents…" />
        ) : consents.isError ? (
          <PolicyLoadError
            subject="consent ledger"
            error={consents.error}
            onRetry={() => void consents.refetch()}
          />
        ) : consents.records.length === 0 ? (
          <Text variant="sm" color="secondary">
            No member has accepted a legal document yet.
          </Text>
        ) : (
          <div className={styles.rows}>
            {consents.records.map((record) => (
              <div
                key={`${record.user_id}-${record.kind}-${record.version}`}
                className={styles.row}
              >
                <div className={styles.info}>
                  <Text weight="medium">
                    {record.kind} {record.version}
                  </Text>
                  <Text variant="sm" color="secondary">
                    {record.user_id} · accepted {formatWhen(record.accepted_at)}
                  </Text>
                </div>
                {record.content_hash ? (
                  <Text variant="sm" color="secondary">
                    {record.content_hash.slice(0, 12)}
                  </Text>
                ) : null}
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    borderRadius: theme.shape.radius.lg,
  }),
  panelTitle: css({ margin: 0, fontSize: theme.typography.h6.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5), flexWrap: 'wrap' }),
  label: css({ minWidth: 160, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  rows: css({ display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5, 0),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    flexWrap: 'wrap',
  }),
  info: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 240 }),
});
