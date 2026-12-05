import { createFileRoute } from '@tanstack/react-router';
import { InstanceAdminsPage } from '@/ui/pages/instance-admins/instance-admins-page';

export const Route = createFileRoute('/app/admin/instance-admins/')({
  component: InstanceAdminsPage,
});
