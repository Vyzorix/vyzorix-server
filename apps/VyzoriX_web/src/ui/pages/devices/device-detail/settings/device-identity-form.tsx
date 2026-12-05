import { useEffect, useState } from 'react';
import { Button, Field, Input, TextArea } from '@vyzorix/ui';
import type { DeviceSettingsResult } from '@/hooks/device';
import { useUpdateDeviceSettings } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { DeviceCard } from '../overview/device-card';
import { DeviceMetaRow } from '../overview/device-meta-row';

export interface DeviceIdentityFormProps {
  imei: string;
  settings?: DeviceSettingsResult;
}

export function DeviceIdentityForm({ imei, settings }: DeviceIdentityFormProps) {
  const update = useUpdateDeviceSettings();
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState('');
  const [metadata, setMetadata] = useState('{}');
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setName(settings?.customName ?? '');
    setMetadata(JSON.stringify(settings?.metadata ?? {}, null, 2));
  }, [settings]);

  const metadataSummary =
    Object.entries(settings?.metadata ?? {})
      .map(([key, value]) => `${key}: ${value}`)
      .join(', ') || '—';

  const cancel = () => {
    setName(settings?.customName ?? '');
    setMetadata(JSON.stringify(settings?.metadata ?? {}, null, 2));
    setError(null);
    setEditing(false);
  };

  const submit = async () => {
    setError(null);
    let parsed: Record<string, string> = {};
    try {
      const raw = JSON.parse(metadata || '{}') as Record<string, unknown>;
      parsed = Object.fromEntries(
        Object.entries(raw).map(([key, value]) => [key, String(value)]),
      );
    } catch {
      setError('Metadata must be a JSON object.');
      return;
    }

    try {
      await update.mutateAsync({
        imei,
        data: { customName: name.trim(), metadata: parsed },
      });
      notifySuccess('Device identity saved');
      setEditing(false);
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not save device identity', message);
    }
  };

  return (
    <DeviceCard title="Identity">
      {!editing ? (
        <>
          <DeviceMetaRow label="Custom name" value={settings?.customName || '—'} />
          <DeviceMetaRow label="Metadata" value={metadataSummary} />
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
          <Field label="Custom name">
            <Input value={name} onChange={(event) => setName(event.target.value)} placeholder={imei} />
          </Field>
          <Field label="Metadata" description="A JSON object of extra key/value labels.">
            <TextArea value={metadata} onChange={(event) => setMetadata(event.target.value)} rows={4} />
          </Field>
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
