import { Button } from '@vyzorix/ui';
import { ArtSurface } from '@/ui/components/shared/surface-state';
import { useVyzorTranslation } from '@/hooks/i18n';
import { MarketingHint } from './marketing-hint';

export function ConnectPrompt({
  onConnect,
  title,
  body,
}: {
  onConnect: () => void;
  title?: string;
  body?: string;
}) {
  const { t } = useVyzorTranslation();

  return (
    <ArtSurface
      topic="providers"
      title={title ?? t('marketing.connect.title', { defaultValue: 'Connect your Facebook Page' })}
      detail={
        body ??
        t('marketing.connect.body', {
          defaultValue:
            'Add your Meta app and Page credentials to publish, schedule and manage the Page feed.',
        })
      }
      actions={
        <Button variant="primary" icon="key" onClick={onConnect}>
          {t('marketing.connect.action', { defaultValue: 'Add credentials' })}
        </Button>
      }
    >
      <MarketingHint />
    </ArtSurface>
  );
}
