import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { DeleteFileDialog } from '@/ui/pages/terminal/files/file-dialogs';

function renderDelete(isDirectory: boolean) {
  return render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <DeleteFileDialog
        isOpen
        name="logs"
        isDirectory={isDirectory}
        onCancel={vi.fn()}
        onConfirm={vi.fn()}
      />
    </ThemeContext.Provider>,
  );
}

describe('DeleteFileDialog', () => {
  it('shows a strong warning and blocks folder deletion until the name is typed', () => {
    renderDelete(true);

    expect(screen.getByText(/deletes the folder and everything inside it/i)).toBeInTheDocument();
    expect(screen.getByText(/no trash and no undo/i)).toBeInTheDocument();

    const confirm = screen.getByRole('button', { name: 'Delete' });
    expect(confirm).toBeDisabled();

    fireEvent.change(screen.getByLabelText('Type the folder name to confirm'), { target: { value: 'logs' } });
    expect(confirm).not.toBeDisabled();
  });

  it('allows deleting a file after the warning', () => {
    renderDelete(false);
    expect(screen.getByText(/deletes the file/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).not.toBeDisabled();
  });
});
