import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { LegalInstanceAdmin } from '@/hooks/legal';

export function InstanceAdminLine({ admin }: { admin?: LegalInstanceAdmin }) {
  const styles = useStyles2(getStyles);
  if (!admin) return null;

  const dpaLink = admin.dpa_link && /^https?:\/\//i.test(admin.dpa_link) ? admin.dpa_link : null;
  if (!admin.name && !admin.contact_email && !admin.jurisdiction && !dpaLink) return null;

  return (
    <p className={styles.line}>
      {admin.name ? (
        <>
          Administered by <strong>{admin.name}</strong>.{' '}
        </>
      ) : null}
      {admin.contact_email ? (
        <>
          Contact{' '}
          <a href={`mailto:${admin.contact_email}`} className={styles.link}>
            {admin.contact_email}
          </a>
          .{' '}
        </>
      ) : null}
      {admin.jurisdiction ? <>Jurisdiction: {admin.jurisdiction}. </> : null}
      {dpaLink ? (
        <a href={dpaLink} target="_blank" rel="noreferrer" className={styles.link}>
          Data processing addendum
        </a>
      ) : null}
    </p>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  line: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    textAlign: 'center',
  }),
  link: css({ color: 'inherit', textDecoration: 'underline' }),
});
