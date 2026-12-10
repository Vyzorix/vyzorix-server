import { css } from '@emotion/css';
import { Alert, Button, Field, Input, Modal, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useEffect, useState } from 'react';

export interface NameDialogProps {
  isOpen: boolean;
  title: string;
  label: string;
  confirmText: string;
  initialValue?: string;
  busy?: boolean;
  onCancel: () => void;
  onSubmit: (value: string) => void;
}

export function NameDialog({
  isOpen,
  title,
  label,
  confirmText,
  initialValue = '',
  busy,
  onCancel,
  onSubmit,
}: NameDialogProps) {
  const styles = useStyles2(getStyles);
  const [value, setValue] = useState(initialValue);

  useEffect(() => {
    if (isOpen) setValue(initialValue);
  }, [isOpen, initialValue]);

  const name = value.trim();
  const invalid = name === '' || name === '.' || name === '..' || name.includes('/');

  const submit = () => {
    if (!invalid) onSubmit(name);
  };

  return (
    <Modal title={title} isOpen={isOpen} onDismiss={onCancel} width={420}>
      <form
        className={styles.form}
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <Field label={label} error={name !== '' && invalid ? 'Use a name without a slash.' : undefined}>
          <Input
            value={value}
            autoFocus
            onChange={(event) => setValue(event.target.value)}
            aria-label={label}
          />
        </Field>
        <div className={styles.actions}>
          <Button type="button" variant="secondary" fill="text" onClick={onCancel}>
            Cancel
          </Button>
          <Button type="submit" variant="primary" disabled={invalid || busy} loading={busy}>
            {confirmText}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

export interface DeleteFileDialogProps {
  isOpen: boolean;
  name: string;
  isDirectory: boolean;
  busy?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export function DeleteFileDialog({ isOpen, name, isDirectory, busy, onCancel, onConfirm }: DeleteFileDialogProps) {
  const styles = useStyles2(getStyles);
  const [typed, setTyped] = useState('');

  useEffect(() => {
    if (isOpen) setTyped('');
  }, [isOpen, name]);

  const matches = typed.trim() === name;

  return (
    <Modal title={isDirectory ? 'Delete folder' : 'Delete file'} isOpen={isOpen} onDismiss={onCancel} width={460}>
      <div className={styles.form}>
        <Alert
          severity="error"
          title={isDirectory ? 'This deletes the folder and everything inside it' : 'This deletes the file'}
        >
          <strong>{name}</strong> is removed from the device container immediately. There is no trash and no undo.
        </Alert>
        {isDirectory ? (
          <Field label={`Type ${name} to confirm`} description="The folder name must match exactly.">
            <Input
              value={typed}
              autoFocus
              aria-label="Type the folder name to confirm"
              onChange={(event) => setTyped(event.target.value)}
            />
          </Field>
        ) : null}
        <div className={styles.actions}>
          <Button type="button" variant="secondary" fill="text" onClick={onCancel}>
            Cancel
          </Button>
          <Button
            type="button"
            variant="destructive"
            disabled={busy || (isDirectory && !matches)}
            loading={busy}
            onClick={onConfirm}
          >
            Delete
          </Button>
        </div>
      </div>
    </Modal>
  );
}

export interface SecretFileDialogProps {
  isOpen: boolean;
  name: string;
  action: 'read' | 'download' | 'copy' | 'upload';
  busy?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

const SECRET_COPY: Record<SecretFileDialogProps['action'], string> = {
  read: 'show its contents',
  download: 'download it',
  copy: 'copy it',
  upload: 'replace it',
};

export function SecretFileDialog({ isOpen, name, action, busy, onCancel, onConfirm }: SecretFileDialogProps) {
  const styles = useStyles2(getStyles);

  return (
    <Modal title="This file may contain secrets" isOpen={isOpen} onDismiss={onCancel} width={460}>
      <div className={styles.form}>
        <Alert severity="warning" title="Treat the contents as sensitive">
          <strong>{name}</strong> is marked secret. Choosing to {SECRET_COPY[action]} is recorded in the audit
          trail against your account.
        </Alert>
        <div className={styles.actions}>
          <Button type="button" variant="secondary" fill="text" onClick={onCancel}>
            Cancel
          </Button>
          <Button type="button" variant="primary" disabled={busy} loading={busy} onClick={onConfirm}>
            Continue
          </Button>
        </div>
      </div>
    </Modal>
  );
}

export interface BulkDeleteDialogProps {
  isOpen: boolean;
  count: number;
  busy?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export function BulkDeleteDialog({ isOpen, count, busy, onCancel, onConfirm }: BulkDeleteDialogProps) {
  const styles = useStyles2(getStyles);

  return (
    <Modal title={`Delete ${count} item${count === 1 ? '' : 's'}`} isOpen={isOpen} onDismiss={onCancel} width={440}>
      <div className={styles.form}>
        <Alert severity="error" title="This cannot be undone">
          {count} selected item{count === 1 ? '' : 's'} will be removed from the device container immediately.
        </Alert>
        <div className={styles.actions}>
          <Button type="button" variant="secondary" fill="text" onClick={onCancel}>
            Cancel
          </Button>
          <Button type="button" variant="destructive" disabled={busy} loading={busy} onClick={onConfirm}>
            Delete {count}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
});
