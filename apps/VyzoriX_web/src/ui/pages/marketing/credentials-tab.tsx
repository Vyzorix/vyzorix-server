import { useStyles2 } from '@vyzorix/ui';
import { useVyzorTranslation } from '@/hooks/i18n';
import { useFacebookConnection } from '@/hooks/marketing/use-marketing';
import { ConnectionCard } from './connection-card';
import { marketingStyles } from './styles';

export function CredentialsTab() {
  const styles = useStyles2(marketingStyles);
  const { t } = useVyzorTranslation();
  const connection = useFacebookConnection();

  return (
    <div className={styles.credentialsTab}>
      <p className={styles.tabLead}>
        {t('marketing.credentials.lead', {
          defaultValue:
            'Configure the Meta app and the Page this workspace manages. Each workspace can connect its own Page; Vyzorix is just one Page you can manage with the same credentials.',
        })}
      </p>
      <ConnectionCard connection={connection.data} />
    </div>
  );
}
