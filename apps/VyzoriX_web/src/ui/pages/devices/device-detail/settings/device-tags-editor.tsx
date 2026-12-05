import { useEffect, useState } from 'react';
import { Button, Input, Tag } from '@vyzorix/ui';
import { useSetDeviceTags } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { DeviceCard } from '../overview/device-card';

export interface DeviceTagsEditorProps {
  imei: string;
  tags?: string[];
}

export function DeviceTagsEditor({ imei, tags }: DeviceTagsEditorProps) {
  const save = useSetDeviceTags();
  const [current, setCurrent] = useState<string[]>([]);
  const [text, setText] = useState('');

  useEffect(() => {
    setCurrent(tags ?? []);
  }, [tags]);

  const add = () => {
    const value = text.trim();
    if (!value || current.includes(value)) return;
    setCurrent((list) => [...list, value]);
    setText('');
  };

  const submit = async () => {
    try {
      await save.mutateAsync({ imei, data: { tags: current } });
      notifySuccess('Tags saved');
    } catch (err) {
      notifyError('Could not save tags', describeError(err));
    }
  };

  const tagList = current.length > 0 ? (
    <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
      {current.map((tag) => (
        <Tag key={tag} name={tag} />
      ))}
    </div>
  ) : (
    <span style={{ color: 'var(--vyzorix-color-text-secondary, #6b7280)', fontSize: 13 }}>
      No tags yet.
    </span>
  );

  return (
    <DeviceCard title="Tags">
      <DeviceSurfaceAction surface="settings" level="write" fallback={tagList}>
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          {current.length > 0 ? (
            current.map((tag) => (
              <button
                key={tag}
                type="button"
                onClick={() => setCurrent((list) => list.filter((item) => item !== tag))}
                title="Remove tag"
                style={{ border: 'none', background: 'transparent', padding: 0, cursor: 'pointer' }}
              >
                <Tag name={`${tag} ×`} />
              </button>
            ))
          ) : (
            <span style={{ color: 'var(--vyzorix-color-text-secondary, #6b7280)', fontSize: 13 }}>
              No tags yet.
            </span>
          )}
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <Input
            value={text}
            onChange={(event) => setText(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter') {
                event.preventDefault();
                add();
              }
            }}
            placeholder="Add a tag"
            aria-label="Add a tag"
          />
          <Button variant="secondary" size="sm" onClick={add}>
            Add
          </Button>
        </div>
        <div>
          <Button variant="primary" size="sm" loading={save.isPending} onClick={() => void submit()}>
            Save tags
          </Button>
        </div>
      </DeviceSurfaceAction>
    </DeviceCard>
  );
}
