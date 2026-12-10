import { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Card,
  InfoBox,
  LoadingPlaceholder,
  Select,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useAppSettings } from '@/hooks/apps';

export interface AppSettingsPanelProps {
  imei: string;
  name: string;
  canWrite: boolean;
  busy: boolean;
  onSave: (name: string, patch: { envApplyMode?: string; envStepUpMode?: string }) => void;
}

export function AppSettingsPanel({
  imei,
  name,
  canWrite,
  busy,
  onSave,
}: AppSettingsPanelProps) {
  const styles = useStyles2(getStyles);
  const settings = useAppSettings(imei, name, true);
  const [applyMode, setApplyMode] = useState('restart');
  const [stepUpMode, setStepUpMode] = useState('deploy_policy');
  const initializedFor = useRef<string | null>(null);

  useEffect(() => {
    if (!settings.data || initializedFor.current === name) return;
    initializedFor.current = name;
    setApplyMode(settings.data.envApplyMode || 'restart');
    setStepUpMode(settings.data.envStepUpMode || 'deploy_policy');
  }, [settings.data, name]);

  const dirty =
    applyMode !== (settings.data?.envApplyMode ?? 'restart') ||
    stepUpMode !== (settings.data?.envStepUpMode ?? 'deploy_policy');

  return (
    <Card heading="Settings">
      <div className={styles.stack}>
        <InfoBox title="How this app's environment changes are applied">
          <strong>Apply mode</strong> decides whether saving the environment restarts the app.
          <strong> Step-up</strong> decides whether an environment write needs a fresh proof of
          identity, or follows the deploy policy.
        </InfoBox>

        {settings.isLoading ? <LoadingPlaceholder text="Reading app settings…" /> : null}
        {settings.isError ? (
          <InfoBox title="Could not read app settings">
            The server did not return this app's settings.
          </InfoBox>
        ) : null}

        <label className={styles.field}>
          <span className={styles.label}>Environment apply mode</span>
          <Select
            value={applyMode}
            disabled={!canWrite || settings.data?.canEdit === false}
            onChange={(event) => setApplyMode(event.target.value)}
          >
            <option value="restart">Restart the app</option>
            <option value="save_only">Save only (apply on next start)</option>
          </Select>
          <span className={styles.hint}>
            Default: {settings.data?.defaults?.envApplyMode ?? 'restart'}
          </span>
        </label>

        <label className={styles.field}>
          <span className={styles.label}>Environment step-up</span>
          <Select
            value={stepUpMode}
            disabled={!canWrite || settings.data?.canEdit === false}
            onChange={(event) => setStepUpMode(event.target.value)}
          >
            <option value="deploy_policy">Follow the deploy policy</option>
            <option value="always">Always require a step-up</option>
          </Select>
          <span className={styles.hint}>
            Default: {settings.data?.defaults?.envStepUpMode ?? 'deploy_policy'}
          </span>
        </label>

        <div>
          <Button
            variant="primary"
            size="sm"
            loading={busy}
            disabled={!canWrite || !dirty || settings.data?.canEdit === false}
            onClick={() =>
              onSave(name, { envApplyMode: applyMode, envStepUpMode: stepUpMode })
            }
          >
            Save settings
          </Button>
        </div>
      </div>
    </Card>
  );
}

function getStyles(theme: VyzorixTheme) {
  return {
    stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    field: css({ display: 'flex', flexDirection: 'column', gap: 4 }),
    label: css({ fontWeight: 600, fontSize: theme.typography.sm.fontSize }),
    hint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  };
}
