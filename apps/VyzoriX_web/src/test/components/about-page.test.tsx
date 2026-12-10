import { describe, expect, it, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { AboutPage } from '@/ui/pages/landing/about-page';
import { useAuthStore } from '@/stores';

function renderAbout() {
  return render(
    <ThemeContext.Provider value={getThemeById('dark')}>
      <AboutPage />
    </ThemeContext.Provider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: false, sessionChecked: true } as never);
});

describe('AboutPage', () => {
  it('renders the public About copy', () => {
    renderAbout();
    expect(
      screen.getByRole('heading', { level: 1, name: /a personal server on a phone you already own/i }),
    ).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: /what it is, and what it is not/i })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'The pieces' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'This deployment' })).toBeInTheDocument();
  });

  it('is reachable from the site navigation', () => {
    renderAbout();
    const links = screen.getAllByRole('link', { name: 'About' });
    expect(links.length).toBeGreaterThan(0);
    for (const link of links) expect(link).toHaveAttribute('href', '/about');
  });

  it('reports the console version and the admin pointer', () => {
    renderAbout();
    const versions = screen.getAllByTestId('app-version');
    expect(versions.length).toBeGreaterThan(0);
    for (const version of versions) expect(version).toHaveTextContent(/^console (dev|v\d)/i);
    expect(screen.getByText(/administration → system/i)).toBeInTheDocument();
    expect(screen.getByText('GPL-3.0')).toBeInTheDocument();
  });

  it('names the maintainer, the contact address and the issue tracker', () => {
    renderAbout();
    expect(screen.getAllByText('VinnsEdesigner').length).toBeGreaterThan(0);
    expect(screen.getByRole('link', { name: 'kamaukevin0033@gmail.com' })).toHaveAttribute(
      'href',
      'mailto:kamaukevin0033@gmail.com',
    );
    expect(screen.getByRole('link', { name: /vyzorix\/vyzorix issues/i })).toHaveAttribute(
      'href',
      'https://github.com/Vyzorix/vyzorix/issues',
    );
    expect(screen.getByText('Closed source')).toBeInTheDocument();
  });

  it('does not advise production use and makes no security guarantee', () => {
    renderAbout();
    expect(
      screen.getByText(/doesn't advise on running anything for production on the container/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/doesn't guarantee full security on your device/i)).toBeInTheDocument();
  });

  it('offers the console to a signed-in visitor', () => {
    useAuthStore.setState({ isAuthenticated: true, sessionChecked: true } as never);
    renderAbout();
    expect(screen.getByRole('link', { name: /open the console/i })).toHaveAttribute('href', '/app/devices');
  });
});
