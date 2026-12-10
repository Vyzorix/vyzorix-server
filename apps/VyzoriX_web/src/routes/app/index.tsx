import { createFileRoute } from '@tanstack/react-router';
import { AppHomePage } from '@/ui/pages/home/app-home-page';

export const Route = createFileRoute('/app/')({
  component: AppHomePage,
});
