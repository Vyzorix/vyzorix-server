import { createFileRoute } from '@tanstack/react-router';
import { AuthenticationPage } from '@/ui/pages/authentication/authentication-page';

interface AuthenticationSearch {
  linked?: string;
  link_error?: string;
  provider?: string;
}

function AuthenticationRoute() {
  const { linked, link_error, provider } = Route.useSearch();

  return <AuthenticationPage linked={linked} linkError={link_error} provider={provider} />;
}

export const Route = createFileRoute('/app/authentication/')({
  validateSearch: (search: Record<string, unknown>): AuthenticationSearch => ({
    linked: typeof search.linked === 'string' ? search.linked : undefined,
    link_error: typeof search.link_error === 'string' ? search.link_error : undefined,
    provider: typeof search.provider === 'string' ? search.provider : undefined,
  }),
  component: AuthenticationRoute,
});
