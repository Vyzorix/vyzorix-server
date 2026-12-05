import { useEffect, useState } from 'react';
import { Button, Field, Input } from '@vyzorix/ui';
import type { UserThresholds } from '@/hooks/device';
import { useUpdateDeviceThresholds } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { DeviceCard } from '../overview/device-card';
import { DeviceMetaRow } from '../overview/device-meta-row';

export interface DeviceThresholdsFormProps {
  imei: string;
  thresholds?: UserThresholds;
}

type ThresholdKey = keyof UserThresholds;

const FIELDS: { key: ThresholdKey; label: string }[] = [
  { key: 'riskWarn', label: 'Risk warning' },
  { key: 'riskCrit', label: 'Risk critical' },
  { key: 'thermalWarn', label: 'Thermal warning (°C)' },
  { key: 'thermalCrit', label: 'Thermal critical (°C)' },
  { key: 'bufferWarn', label: 'Buffer warning (%)' },
  { key: 'bufferCrit', label: 'Buffer critical (%)' },
];

export function DeviceThresholdsForm({ imei, thresholds }: DeviceThresholdsFormProps) {
  const update = useUpdateDeviceThresholds();
  const [editing, setEditing] = useState(false);
  const [values, setValues] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const next: Record<string, string> = {};
    for (const field of FIELDS) {
      const value = thresholds?.[field.key];
      next[field.key] = value === undefined ? '' : String(value);
    }
    setValues(next);
  }, [thresholds]);

  const cancel = () => {
    const next: Record<string, string> = {};
    for (const field of FIELDS) {
      const value = thresholds?.[field.key];
      next[field.key] = value === undefined ? '' : String(value);
    }
    setValues(next);
    setError(null);
    setEditing(false);
  };

  const submit = async () => {
    setError(null);
    const data: UserThresholds = {};
    for (const field of FIELDS) {
      const raw = values[field.key];
      if (raw === undefined || raw.trim() === '') continue;
      const number = Number(raw);
      if (!Number.isFinite(number)) {
        setError(`${field.label} must be a number.`);
        return;
      }
      data[field.key] = number;
    }

    try {
      await update.mutateAsync({ imei, data });
      notifySuccess('Thresholds saved');
      setEditing(false);
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not save thresholds', message);
    }
  };

  return (
    <DeviceCard title="Alert thresholds">
      {!editing ? (
        <>
          {FIELDS.map((field) => (
            <DeviceMetaRow
              key={field.key}
              label={field.label}
              value={thresholds?.[field.key] ?? '—'}
            />
          ))}
          <DeviceSurfaceAction surface="settings" level="write">
            <div>
              <Button variant="secondary" size="sm" onClick={() => setEditing(true)}>
                Edit
              </Button>
            </div>
          </DeviceSurfaceAction>
        </>
      ) : (
        <>
          {FIELDS.map((field) => (
            <Field key={field.key} label={field.label}>
              <Input
                type="number"
                value={values[field.key] ?? ''}
                onChange={(event) =>
                  setValues((current) => ({ ...current, [field.key]: event.target.value }))
                }
              />
            </Field>
          ))}
          {error ? <p role="alert" style={{ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)' }}>{error}</p> : null}
          <div style={{ display: 'flex', gap: 8 }}>
            <DeviceSurfaceAction surface="settings" level="write">
              <Button variant="primary" size="sm" loading={update.isPending} onClick={() => void submit()}>
                Save
              </Button>
            </DeviceSurfaceAction>
            <Button variant="secondary" size="sm" onClick={cancel}>
              Cancel
            </Button>
          </div>
        </>
      )}
    </DeviceCard>
  );
}
