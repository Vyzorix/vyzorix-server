import { createFileRoute } from '@tanstack/react-router';
import { AboutPage } from '@/ui/pages/landing/about-page';

export const Route = createFileRoute('/about')({
  component: AboutPage,
});
