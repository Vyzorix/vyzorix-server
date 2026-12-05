import { createFileRoute } from '@tanstack/react-router';
import { AdminUsersPage } from '@/ui/pages/admin-users/admin-users-page';

export const Route = createFileRoute('/app/admin/users/')({
  component: AdminUsersPage,
});
