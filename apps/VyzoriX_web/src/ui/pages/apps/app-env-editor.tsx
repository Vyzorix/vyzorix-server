import { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Card,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Switch,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useAppEnv } from '@/hooks/apps';
import {
  envRowsFromVars,
  envVarsFromRows,
  validateEnvRows,
  type EnvDraftError,
} from '@/lib/apps/domain';
import type { AppEnvDraftRow } from '@/lib/apps/types';

export interface AppEnvEditorProps {
  imei: string;
  name: string;
  canWrite: boolean;
  busy: boolean;
  onSave: (name: string, rows: { key: string; value: string }[], restart: boolean) => void;
  onRemove: (name: string, key: string) => void;
}

export function AppEnvEditor({ imei, name, canWrite, busy, onSave, onRemove }: AppEnvEditorProps) {
  const styles = useStyles2(getStyles);
  const env = useAppEnv(imei, name, true);
  const [rows, setRows] = useState<AppEnvDraftRow[]>([]);
  const [restart, setRestart] = useState(true);
  const [errors, setErrors] = useState<EnvDraftError[]>([]);
  const initializedFor = useRef<string | null>(null);

  useEffect(() => {
    if (!env.data || initializedFor.current === name) return;
    initializedFor.current = name;
    setRows(envRowsFromVars(env.data.vars));
    setErrors([]);
  }, [env.data, name]);

  const secretVars = (env.data?.vars ?? []).filter((variable) => variable.secret);

  const updateRow = (index: number, field: 'key' | 'value', value: string) => {
    setRows((current) =>
      current.map((row, i) => (i === index ? { ...row, [field]: value } : row)),
    );
  };

  const addRow = () => setRows((current) => [...current, { key: '', value: '' }]);

  const removeRow = (index: number) => {
    const row = rows[index];
    if (row?.originalKey) onRemove(name, row.originalKey);
    setRows((current) => current.filter((_row, i) => i !== index));
  };

  const save = () => {
    const found = validateEnvRows(rows);
    setErrors(found);
    if (found.length > 0) return;
    onSave(name, envVarsFromRows(rows), restart);
  };

  const errorFor = (index: number, field: 'key' | 'value') =>
    errors.find((error) => error.index === index && error.field === field)?.message;

  return (
    <Card heading="Environment">
      <div className={styles.stack}>
        <InfoBox title="How environment changes persist">
          Values saved here are applied to the running app and folded into the signed config, so
          they survive the next apply. Secrets are set through the deploy secret channel and are
          shown read-only.
        </InfoBox>

        {env.isLoading ? <LoadingPlaceholder text="Reading the app environment…" /> : null}
        {env.isError ? (
          <InfoBox title="Could not read the environment">
            The device did not return its environment. It may be offline.
          </InfoBox>
        ) : null}

        {secretVars.length > 0 ? (
          <div className={styles.secrets}>
            <span className={styles.secretsLabel}>Secrets</span>
            <ul className={styles.secretList}>
              {secretVars.map((variable) => (
                <li key={variable.key} className={styles.secretRow}>
                  <code>{variable.key}</code>
                  <span className={styles.muted}>read-only</span>
                </li>
              ))}
            </ul>
          </div>
        ) : null}

        <div className={styles.rows}>
          {rows.map((row, index) => (
            <div key={`${row.originalKey ?? 'new'}-${index}`} className={styles.row}>
              <div className={styles.field}>
                <Input
                  value={row.key}
                  placeholder="KEY"
                  aria-label="Environment variable name"
                  invalid={Boolean(errorFor(index, 'key'))}
                  disabled={!canWrite}
                  onChange={(event) => updateRow(index, 'key', event.target.value)}
                />
                {errorFor(index, 'key') ? (
                  <span className={styles.error}>{errorFor(index, 'key')}</span>
                ) : null}
              </div>
              <div className={styles.field}>
                <Input
                  value={row.value}
                  placeholder="value"
                  aria-label="Environment variable value"
                  invalid={Boolean(errorFor(index, 'value'))}
                  disabled={!canWrite}
                  onChange={(event) => updateRow(index, 'value', event.target.value)}
                />
                {errorFor(index, 'value') ? (
                  <span className={styles.error}>{errorFor(index, 'value')}</span>
                ) : null}
              </div>
              <Button
                variant="secondary"
                size="sm"
                fill="text"
                disabled={!canWrite || busy}
                onClick={() => removeRow(index)}
              >
                Remove
              </Button>
            </div>
          ))}
          {rows.length === 0 && !env.isLoading ? (
            <span className={styles.muted}>No plain environment variables.</span>
          ) : null}
        </div>

        <div className={styles.footer}>
          <Button variant="secondary" size="sm" disabled={!canWrite} onClick={addRow}>
            Add variable
          </Button>
          <Switch
            label="Restart the app after saving"
            checked={restart}
            disabled={!canWrite}
            onChange={(event) => setRestart(event.target.checked)}
          />
          <Button
            variant="primary"
            size="sm"
            loading={busy}
            disabled={!canWrite}
            onClick={save}
          >
            Save environment
          </Button>
        </div>

        {env.data?.redacted ? (
          <span className={styles.muted}>
            {env.data.redactions ?? 0} value(s) were redacted by the supervisor.
          </span>
        ) : null}
      </div>
    </Card>
  );
}

function getStyles(theme: VyzorixTheme) {
  return {
    stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
    rows: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
    row: css({ display: 'grid', gridTemplateColumns: '1fr 1.4fr auto', gap: theme.spacing(1), alignItems: 'start' }),
    field: css({ display: 'flex', flexDirection: 'column', gap: 4, minWidth: 0 }),
    error: css({ color: theme.colors.error.text, fontSize: theme.typography.sm.fontSize }),
    footer: css({ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: theme.spacing(1.5) }),
    muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    secrets: css({ display: 'flex', flexDirection: 'column', gap: 4 }),
    secretsLabel: css({ fontWeight: 600, fontSize: theme.typography.sm.fontSize }),
    secretList: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 4 }),
    secretRow: css({ display: 'flex', gap: theme.spacing(1), alignItems: 'center' }),
  };
}
