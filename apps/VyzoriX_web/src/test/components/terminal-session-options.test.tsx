import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { SessionOptionsDialog } from '@/ui/pages/terminal/session-options-dialog';

function renderDialog(onSubmit = vi.fn()) {
  render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <SessionOptionsDialog
        isOpen
        title="New session"
        confirmText="Open session"
        initial={{ record: false, ttlMinutes: 120 }}
        maxMinutes={1440}
        onCancel={vi.fn()}
        onSubmit={onSubmit}
      />
    </ThemeContext.Provider>,
  );
  return onSubmit;
}

describe('SessionOptionsDialog', () => {
  it('submits the default two-hour lifetime', () => {
    const onSubmit = renderDialog();
    fireEvent.click(screen.getByRole('button', { name: 'Open session' }));
    expect(onSubmit).toHaveBeenCalledWith({ record: false, ttlMinutes: 120 });
  });

  it('accepts a custom lifetime inside the server cap', () => {
    const onSubmit = renderDialog();
    fireEvent.change(screen.getByLabelText('Session expiry in minutes'), { target: { value: '45' } });
    fireEvent.click(screen.getByRole('button', { name: 'Open session' }));
    expect(onSubmit).toHaveBeenCalledWith({ record: false, ttlMinutes: 45 });
  });

  it('refuses a lifetime above the 24-hour server cap', () => {
    renderDialog();
    fireEvent.change(screen.getByLabelText('Session expiry in minutes'), { target: { value: '2000' } });
    expect(screen.getByText(/Enter a whole number from 1 to 1440/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Open session' })).toBeDisabled();
  });

  it('passes the record opt-in through', () => {
    const onSubmit = renderDialog();
    fireEvent.click(screen.getByLabelText('Record this session'));
    fireEvent.click(screen.getByRole('button', { name: 'Open session' }));
    expect(onSubmit).toHaveBeenCalledWith({ record: true, ttlMinutes: 120 });
  });
});
