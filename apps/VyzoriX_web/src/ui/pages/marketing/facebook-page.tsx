import { Button, LoadingPlaceholder, Tabs, useStyles2, type TabItem } from '@vyzorix/ui';
import { useState } from 'react';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { Page } from '@/ui/components/layout';
import { useVyzorTranslation } from '@/hooks/i18n';
import { useFacebookConnection, useFacebookOverview } from '@/hooks/marketing/use-marketing';
import { PageCover } from './page-cover';
import { FeedTab } from './feed-tab';
import { PostTab } from './post-tab';
import { CredentialsTab } from './credentials-tab';
import { StatsTab } from './stats-tab';
import { marketingStyles } from './styles';

type MarketingTab = 'feed' | 'post' | 'credentials' | 'stats';

function readTab(): MarketingTab {
  if (typeof window === 'undefined') return 'feed';
  const value = new URLSearchParams(window.location.search).get('tab');
  return value === 'post' || value === 'credentials' || value === 'stats' ? value : 'feed';
}

function writeTab(tab: MarketingTab): void {
  if (typeof window === 'undefined') return;
  const url = new URL(window.location.href);
  url.searchParams.set('tab', tab);
  window.history.replaceState({}, '', url);
}

export function FacebookMarketingPage() {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const connection = useFacebookConnection();
  const overview = useFacebookOverview();
  const [tab, setTab] = useState<MarketingTab>(readTab);
  const tabs: Array<TabItem<MarketingTab>> = [
    { label: t('marketing.tab.feed', { defaultValue: 'Feed' }), value: 'feed', icon: 'globe' },
    { label: t('marketing.tab.post', { defaultValue: 'Post' }), value: 'post', icon: 'pencil' },
    {
      label: t('marketing.tab.credentials', { defaultValue: 'Credentials' }),
      value: 'credentials',
      icon: 'key',
    },
    { label: t('marketing.tab.stats', { defaultValue: 'Stats' }), value: 'stats', icon: 'activity' },
  ];

  const changeTab = (next: MarketingTab) => {
    setTab(next);
    writeTab(next);
  };

  if (connection.isLoading) {
    return (
      <LoadingPlaceholder
        text={t('marketing.loading.connection', { defaultValue: 'Loading the Facebook connection…' })}
      />
    );
  }
  if (connection.isError) {
    return (
      <ApiErrorSurface
        title={t('marketing.error.connection', {
          defaultValue: 'Could not load the Facebook connection',
        })}
        error={connection.error}
        onRetry={() => void connection.refetch()}
      />
    );
  }

  const connected = Boolean(connection.data?.connected);
  const pageName = overview.data?.name || connection.data?.page_name || 'your Page';

  return (
    <Page
      title={t('marketing.title', { defaultValue: 'Facebook' })}
      subTitle={
        connected
          ? t('marketing.subtitle.manage', { page: pageName, defaultValue: 'Manage {{page}}' })
          : t('marketing.subtitle.connect', {
              defaultValue: 'Connect a Facebook Page you manage',
            })
      }
      actions={
        <>
          <Button
            variant="secondary"
            size="sm"
            icon="book-open"
            onClick={() => window.location.assign('/app/marketing/socials')}
          >
            {t('marketing.guide', { defaultValue: 'Socials guide' })}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            icon="refresh-cw"
            onClick={() => {
              void connection.refetch();
              void overview.refetch();
            }}
          >
            {t('marketing.refresh', { defaultValue: 'Refresh' })}
          </Button>
        </>
      }
    >
      <div className={styles.stack}>
        <PageCover
          connection={connection.data}
          overview={overview.data}
          onConnect={() => changeTab('credentials')}
        />
        <div className={styles.tabsBar}>
          <Tabs tabs={tabs} value={tab} onChange={changeTab} aria-label="Facebook marketing" />
        </div>
        {tab === 'feed' ? (
          <FeedTab
            onConnect={() => changeTab('credentials')}
            onCompose={() => changeTab('post')}
            onStats={() => changeTab('stats')}
          />
        ) : null}
        {tab === 'post' ? <PostTab onConnect={() => changeTab('credentials')} /> : null}
        {tab === 'credentials' ? <CredentialsTab /> : null}
        {tab === 'stats' ? <StatsTab onConnect={() => changeTab('credentials')} /> : null}
      </div>
    </Page>
  );
}
