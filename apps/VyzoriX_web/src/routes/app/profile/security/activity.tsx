import { createFileRoute } from '@tanstack/react-router';
import { SecurityActivityPage } from '@/ui/pages/profile/security-activity-page';

export const Route = createFileRoute('/app/profile/security/activity')({
  component: SecurityActivityPage,
});
