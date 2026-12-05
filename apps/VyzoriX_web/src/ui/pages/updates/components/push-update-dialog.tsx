import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  Field,
  Modal,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useEffect, useMemo, useState } from 'react';
import { usePushUpdate, useVersions, type InstallType } from '@/hooks/updates';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { DevicePicker } from './device-picker';
import { INSTALL_TYPE_OPTIONS } from '../format';

export interface PushUpdateDialogProps {
  isOpen: boolean;
  onClose: () => void;
  defaultVersion?: string;
  onPushed?: () => void;
}

export function PushUpdateDialog({ isOpen, onClose, defaultVersion, onPushed }: PushUpdateDialogProps) {
  const styles = useStyles2(getStyles);
  const versions = useVersions({ limit: 50 });
  const push = usePushUpdate();
  const [version, setVersion] = useState('');
  const [installType, setInstallType] = useState<InstallType>('immediate');
  const [scheduledAt, setScheduledAt] = useState('');
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [error, setError] = useState<string | null>(null);

  const versionOptions = useMemo(
    () =>
      (versions.data?.versions ?? []).map((item) => ({
        value: item.version,
        label: `${item.version}${item.isLatest ? ' (latest)' : ''}`,
      })),
    [versions.data?.versions],
  );

  useEffect(() => {
    if (!isOpen) return;
    setVersion(defaultVersion || versionOptions[0]?.value || '');
    setInstallType('immediate');
    setScheduledAt('');
    setSelected(new Set());
    setError(null);
  }, [isOpen, defaultVersion, versionOptions]);

  const toggle = (deviceId: string) =>
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(deviceId)) next.delete(deviceId);
      else next.add(deviceId);
      return next;
    });

  const selectMany = (deviceIds: string[]) =>
    setSelected((current) => {
      const next = new Set(current);
      for (const id of deviceIds) next.add(id);
      return next;
    });

  const submit = async () => {
    setError(null);
    if (!version) {
      setError('Choose a version to push.');
      return;
    }
    if (selected.size === 0) {
      setError('Select at least one device.');
      return;
    }
    if (installType === 'scheduled' && !scheduledAt) {
      setError('Choose a schedule time.');
      return;
    }

    try {
      await push.mutateAsync({
        version,
        installType,
        deviceIds: [...selected],
        scheduledAt:
          installType === 'scheduled' && scheduledAt
            ? new Date(scheduledAt).getTime()
            : undefined,
      });
      notifySuccess('Update pushed', `${version} · ${selected.size} device(s)`);
      onPushed?.();
      onClose();
    } catch (err) {
      setError(describeError(err));
      notifyError('Could not push the update', describeError(err));
    }
  };

  return (
    <Modal title="Push update" isOpen={isOpen} onDismiss={onClose} width={640}>
      <div className={styles.stack}>
        <Field label="Version">
          <Combobox
            options={versionOptions}
            value={version}
            onChange={(next) => setVersion(next ?? '')}
            aria-label="Version"
          />
        </Field>

        <Field label="Install type">
          <Combobox
            options={INSTALL_TYPE_OPTIONS}
            value={installType}
            onChange={(next) => setInstallType((next as InstallType) ?? 'immediate')}
            aria-label="Install type"
          />
        </Field>

        {installType === 'scheduled' ? (
          <Field label="Scheduled at" description="The device installs the update at this time.">
            <input
              className={styles.input}
              type="datetime-local"
              value={scheduledAt}
              onChange={(event) => setScheduledAt(event.target.value)}
            />
          </Field>
        ) : null}

        <div>
          <span className={styles.sectionTitle}>Devices</span>
          <DevicePicker
            selected={selected}
            onToggle={toggle}
            onSelectMany={selectMany}
            onClear={() => setSelected(new Set())}
          />
        </div>

        {error ? <p className={styles.error}>{error}</p> : null}

        <div className={styles.actions}>
          <Button variant="secondary" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" size="sm" loading={push.isPending} onClick={() => void submit()}>
            Push update
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  input: css({
    padding: '8px 10px',
    borderRadius: 6,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
  }),
  sectionTitle: css({
    display: 'block',
    marginBottom: theme.spacing(1),
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
