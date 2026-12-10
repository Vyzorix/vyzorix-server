import { useState } from 'react';
import {
  Alert,
  Button,
  Checkbox,
  Combobox,
  Field,
  Input,
  Modal,
  type ComboboxOption,
} from '@vyzorix/ui';

export interface SessionOptions {
  record: boolean;
  ttlMinutes: number;
}

export interface SessionOptionsDialogProps {
  isOpen: boolean;
  title: string;
  confirmText: string;
  initial: SessionOptions;
  maxMinutes: number;
  onCancel: () => void;
  onSubmit: (options: SessionOptions) => void;
}

const PRESETS = [15, 30, 60, 120, 240, 480, 1440];

export function SessionOptionsDialog({
  isOpen,
  title,
  confirmText,
  initial,
  maxMinutes,
  onCancel,
  onSubmit,
}: SessionOptionsDialogProps) {
  const [record, setRecord] = useState(initial.record);
  const [minutes, setMinutes] = useState(String(initial.ttlMinutes));

  const parsed = Number.parseInt(minutes, 10);
  const invalid = Number.isNaN(parsed) || parsed < 1 || parsed > maxMinutes;

  const options: ComboboxOption<string>[] = PRESETS.filter((value) => value <= maxMinutes).map((value) => ({
    value: String(value),
    label: value >= 60 ? `${value / 60} hour${value === 60 ? '' : 's'}` : `${value} minutes`,
  }));

  return (
    <Modal title={title} isOpen={isOpen} onDismiss={onCancel} width={460}>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
        <Alert severity="info" title="Session lifetime">
          A terminal session ends at the expiry you pick, even if it stays busy. The server caps a
          session at {maxMinutes} minutes (24 hours); the idle timeout still applies.
        </Alert>
        <Field label="Preset">
          <Combobox
            options={options}
            value={String(parsed)}
            onChange={(value) => {
              if (value) setMinutes(value);
            }}
            aria-label="Session expiry preset"
          />
        </Field>
        <Field
          label="Minutes"
          description={`1 to ${maxMinutes} minutes.`}
          error={invalid ? `Enter a whole number from 1 to ${maxMinutes}.` : undefined}
        >
          <Input
            type="number"
            min={1}
            max={maxMinutes}
            value={minutes}
            aria-label="Session expiry in minutes"
            onChange={(event) => setMinutes(event.target.value)}
          />
        </Field>
        <Checkbox
          label="Record this session"
          checked={record}
          onChange={(event) => setRecord(event.target.checked)}
        />
        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
          <Button type="button" variant="secondary" fill="text" onClick={onCancel}>
            Cancel
          </Button>
          <Button
            type="button"
            variant="primary"
            disabled={invalid}
            onClick={() => onSubmit({ record, ttlMinutes: parsed })}
          >
            {confirmText}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
