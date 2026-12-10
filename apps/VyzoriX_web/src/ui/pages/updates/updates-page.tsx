import { Page } from '@/ui/components/layout';
import { AssetsReleases } from './assets/assets-releases';

export function UpdatesPage() {
  return (
    <Page
      title="Assets"
      subTitle="Every piece your estate can run, with the checksum each device verifies."
    >
      <AssetsReleases />
    </Page>
  );
}
