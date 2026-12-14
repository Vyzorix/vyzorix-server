import { Button } from '@vyzorix/ui';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { DOCS_MARKETING_FACEBOOK } from '@/lib/docs';
import { useVyzorTranslation } from '@/hooks/i18n';

export function MarketingHint({
  onOpenCredentials,
  onCompose,
}: {
  onOpenCredentials?: () => void;
  onCompose?: () => void;
}) {
  const { t } = useVyzorTranslation();
  const action = onCompose ? (
    <Button size="sm" variant="secondary" fill="text" onClick={onCompose}>
      {t('marketing.hint.schedule', { defaultValue: 'Schedule a post' })}
    </Button>
  ) : onOpenCredentials ? (
    <Button size="sm" variant="secondary" fill="text" onClick={onOpenCredentials}>
      {t('marketing.hint.credentials', { defaultValue: 'Open credentials' })}
    </Button>
  ) : undefined;

  return (
    <DocHint
      href={DOCS_MARKETING_FACEBOOK}
      label={t('marketing.hint.label', { defaultValue: 'Read the publishing guide' })}
      newUser={t('marketing.hint.new', {
        defaultValue:
          'New here? Connect your Meta app and Page token, then publish from the feed or schedule from the Post tab. The guide walks through the Meta app, Page asset and token scopes.',
      })}
      returning={[
        t('marketing.hint.returning1', {
          defaultValue:
            'Welcome back. Publish now from the feed, or schedule a post for later from the Post tab.',
        }),
        t('marketing.hint.returning2', {
          defaultValue: 'Tip: reactions, comments and shares are read live from Facebook.',
        }),
      ]}
      familiar={[
        t('marketing.hint.familiar1', {
          defaultValue:
            'Reference: rotate the Page token in Credentials without losing published posts.',
        }),
        t('marketing.hint.familiar2', {
          defaultValue: 'Quick refresher: the Post tab schedules; the Feed tab manages live posts.',
        }),
      ]}
      action={action}
    >
      {t('marketing.hint.fallback', {
        defaultValue: 'Connect a Page, then publish or schedule posts from here.',
      })}
    </DocHint>
  );
}
