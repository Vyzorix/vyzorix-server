import { css } from '@emotion/css';
import { Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { DeviceCard } from './device-card';

export interface DeviceTagsCardProps {
  tags?: string[];
}

export function DeviceTagsCard({ tags }: DeviceTagsCardProps) {
  const styles = useStyles2(getStyles);
  return (
    <DeviceCard title="Tags">
      {tags && tags.length > 0 ? (
        <div className={styles.tags}>
          {tags.map((tag) => (
            <Tag key={tag} name={tag} />
          ))}
        </div>
      ) : (
        <span className={styles.empty}>No tags yet.</span>
      )}
    </DeviceCard>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  tags: css({ display: 'flex', gap: 6, flexWrap: 'wrap' }),
  empty: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
