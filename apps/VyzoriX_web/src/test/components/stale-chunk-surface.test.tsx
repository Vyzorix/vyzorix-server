import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { VyzorErrorBoundary } from '@/ui/components/error/vyzor-error-boundary';
import { VyzorErrorFallback } from '@/ui/components/error/vyzor-error-fallback';

const reload = vi.fn();

beforeEach(() => {
  window.sessionStorage.clear();
  reload.mockReset();
  const original = window.location;
  Object.defineProperty(window, 'location', { configurable: true, value: { ...original, reload } });
});

afterEach(() => {
  vi.restoreAllMocks();
});

function renderWithTheme(node: React.ReactNode) {
  return render(<ThemeContext.Provider value={getThemeById('vyzorix-dark')}>{node}</ThemeContext.Provider>);
}

describe('stale chunk surface', () => {
  it('never shows the technical import failure', () => {
    renderWithTheme(
      <VyzorErrorFallback
        classification={{ category: 'stale', recoverable: true, retryable: false }}
        message="Failed to fetch dynamically imported module: https://vyzorix.test/assets/index-BX7ugSYB.js"
      />,
    );

    expect(screen.getByRole('heading', { name: 'A new version is ready' })).toBeInTheDocument();
    expect(screen.getByText(/console was updated while this page was open/i)).toBeInTheDocument();
    expect(screen.queryByText(/dynamically imported module/i)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Go Home' })).toBeInTheDocument();
  });

  it('reloads itself once when a chunk fails inside the boundary', () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined);

    function Broken(): never {
      throw new Error('Failed to fetch dynamically imported module: /assets/index-old.js');
    }

    renderWithTheme(
      <VyzorErrorBoundary>
        <Broken />
      </VyzorErrorBoundary>,
    );

    expect(reload).toHaveBeenCalledTimes(1);
    expect(screen.getByText('Updating the console…')).toBeInTheDocument();
    expect(screen.queryByText(/dynamically imported module/i)).not.toBeInTheDocument();
    consoleError.mockRestore();
  });
});
