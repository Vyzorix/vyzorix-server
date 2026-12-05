import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Combobox, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { usePostDevicesCommands } from '@/generated-rq/commands/device-commands';
import { describeError } from '@/lib/error';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';

interface BulkPreset {
  value: string;
  label: string;
  args?: Record<string, unknown>;
}

const PRESETS: BulkPreset[] = [
  { value: 'WAKE_UP_UPDATER', label: 'Wake updater' },
  { value: 'CHECK_UPDATE', label: 'Check for updates' },
  {
    value: 'SHELL_EXEC',
    label: 'Status check',
    args: { cmd: 'uname -a; uptime; getprop ro.build.version.release; getprop ro.product.model' },
  },
];

interface BulkResult {
  imei?: string;
  dispatch_id?: string;
  status?: string;
  error?: string;
}

export interface DeviceBulkBarProps {
  selected: string[];
  onClear: () => void;
}

export function DeviceBulkBar({ selected, onClear }: DeviceBulkBarProps) {
  const styles = useStyles2(getStyles);
  const [command, setCommand] = useState(PRESETS[0]?.value ?? 'WAKE_UP_UPDATER');
  const [results, setResults] = useState<BulkResult[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const mutation = usePostDevicesCommands();

  const send = async () => {
    setError(null);
    const preset = PRESETS.find((candidate) => candidate.value === command);
    try {
      const response = await mutation.mutateAsync({
        data: {
          device_ids: selected,
          command,
          args: preset?.args,
        },
      });
      setResults((response.results ?? []) as BulkResult[]);
    } catch (err) {
      setError(describeError(err));
    }
  };

  return (
    <DeviceSurfaceAction surface="commands" level="write">
      <div className={styles.bar}>
        <span className={styles.count}>{selected.length} selected</span>
        <Combobox
          options={PRESETS}
          value={command}
          onChange={(next) => setCommand(next ?? PRESETS[0]?.value ?? command)}
          aria-label="Bulk command"
        />
        <Button
          variant="primary"
          size="sm"
          loading={mutation.isPending}
          disabled={selected.length === 0}
          onClick={() => void send()}
        >
          Send command
        </Button>
        <Button variant="secondary" size="sm" onClick={onClear}>
          Clear
        </Button>
      </div>

      {error ? (
        <p role="alert" className={styles.error}>
          {error}
        </p>
      ) : null}

      {results && results.length > 0 ? (
        <ul className={styles.results}>
          {results.map((result) => (
            <li key={result.imei} className={styles.result}>
              <span>{result.imei}</span>
              <span className={result.error ? styles.failed : styles.ok}>
                {result.error ?? result.status ?? 'queued'}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
    </DeviceSurfaceAction>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  bar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
    padding: theme.spacing(1.5),
    marginBottom: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: 8,
    background: theme.colors.background.secondary,
  }),
  count: css({ fontSize: theme.typography.sm.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  results: css({
    listStyle: 'none',
    margin: `${theme.spacing(1)} 0 0`,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
  }),
  result: css({
    display: 'flex',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    fontSize: theme.typography.sm.fontSize,
  }),
  ok: css({ color: theme.colors.text.secondary }),
  failed: css({ color: 'var(--vyzorix-color-error, #e5484d)' }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
