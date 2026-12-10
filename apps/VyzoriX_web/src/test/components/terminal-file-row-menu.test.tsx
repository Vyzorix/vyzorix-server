import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import type { FsEntry } from '@/hooks/files/use-files';
import { FileRowMenu } from '@/ui/pages/terminal/files/file-row-menu';

const file: FsEntry = { name: 'notes.txt', type: 'file', size: 120, mode: '-rw-r--r--', mtime: 0, secret: false };
const folder: FsEntry = { name: 'sdcard', type: 'dir', size: 0, mode: 'drwxr-xr-x', mtime: 0, secret: false };
const archive: FsEntry = { name: 'logs.zip', type: 'file', size: 2048, mode: '-rw-r--r--', mtime: 0, secret: false };

function renderMenu(
  entry: FsEntry,
  access: { read: boolean; write: boolean; delete: boolean },
  onExtract?: (entry: FsEntry) => void,
) {
  return render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <FileRowMenu
        entry={entry}
        access={access}
        onOpen={vi.fn()}
        onDownload={vi.fn()}
        onRename={vi.fn()}
        onDelete={vi.fn()}
        onCopy={vi.fn()}
        onOpenTerminal={vi.fn()}
        onExtract={onExtract}
      />
    </ThemeContext.Provider>,
  );
}

async function openMenu(name: string) {
  fireEvent.click(screen.getByLabelText(`Actions for ${name}`));
  await screen.findByRole('menu');
}

async function labels(): Promise<string[]> {
  return (await screen.findAllByRole('menuitem')).map((item) => item.textContent ?? '');
}

describe('FileRowMenu', () => {
  it('offers every command the server flags allow for a file', async () => {
    renderMenu(file, { read: true, write: true, delete: true });
    await openMenu(file.name);
    expect(await labels()).toEqual(['Open', 'Download', 'Copy', 'Rename', 'Delete']);
  });

  it('hides rename and delete when the server withholds write and delete', async () => {
    renderMenu(file, { read: true, write: false, delete: false });
    await openMenu(file.name);
    expect(await labels()).toEqual(['Open', 'Download']);
  });

  it('shows only rename when the server grants write but not read or delete', async () => {
    renderMenu(file, { read: false, write: true, delete: false });
    await openMenu(file.name);
    expect(await labels()).toEqual(['Copy', 'Rename']);
  });

  it('shows only delete when the server grants delete alone', async () => {
    renderMenu(file, { read: false, write: false, delete: true });
    await openMenu(file.name);
    expect(await labels()).toEqual(['Delete']);
  });

  it('does not offer download for a directory', async () => {
    renderMenu(folder, { read: true, write: false, delete: false });
    await openMenu(folder.name);
    expect(await labels()).toEqual(['Open', 'Open in terminal']);
  });

  it('renders no trigger when the server grants nothing', () => {
    renderMenu(file, { read: false, write: false, delete: false });
    expect(screen.queryByLabelText(`Actions for ${file.name}`)).not.toBeInTheDocument();
  });

  it('offers Extract for an archive when write is granted', async () => {
    renderMenu(archive, { read: true, write: true, delete: false }, vi.fn());
    await openMenu(archive.name);
    expect(await labels()).toEqual(['Open', 'Download', 'Copy', 'Extract', 'Rename']);
  });

  it('does not offer Extract without the handler or write access', async () => {
    renderMenu(archive, { read: true, write: false, delete: false });
    await openMenu(archive.name);
    expect(await labels()).toEqual(['Open', 'Download']);
  });

  it('closes the menu after a command runs', async () => {
    renderMenu(file, { read: true, write: false, delete: false });
    await openMenu(file.name);
    const item = await screen.findByRole('menuitem', { name: /open/i });
    fireEvent.click(item);
    await waitFor(() => expect(screen.queryByRole('menuitem')).not.toBeInTheDocument());
  });
});
