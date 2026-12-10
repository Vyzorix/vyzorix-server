import { createFileRoute } from '@tanstack/react-router';
import { LoadingPlaceholder } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { ClientOnly } from '@/ui/components/shared/client-only';
import { SignInPolicyPage } from '@/ui/pages/admin-sign-in-policy/sign-in-policy-page';

function SignInPolicyRoute() {
  return (
    <ClientOnly
      fallback={
        <Page title="Sign-in policy" subTitle="How people sign in to this deployment">
          <LoadingPlaceholder text="Loading the sign-in policy…" />
        </Page>
      }
    >
      <SignInPolicyPage />
    </ClientOnly>
  );
}

export const Route = createFileRoute('/app/admin/sign-in-policy/')({
  component: SignInPolicyRoute,
});
