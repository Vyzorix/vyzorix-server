import { css } from '@emotion/css';
import { Button, Card, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useEffect } from 'react';
import { Page } from '@/ui/components/layout';
import { markSocialsVisited } from '@/lib/socials-flow';

export function SocialsPage() {
  const styles = useStyles2(getStyles);

  useEffect(() => {
    markSocialsVisited();
  }, []);

  return (
    <Page title="Socials" subTitle="Publish to the Pages you own from the console.">
      <div className={styles.stack}>
        <Card heading="Vyzorix Socials">
          <div className={styles.intro}>
            <img className={styles.art} src="/socials/connect.svg" alt="" aria-hidden="true" />
            <div className={styles.copy}>
              <p className={styles.lede}>
                Connect a Page you own, compose in the console, and publish through the platform&apos;s
                official API.
              </p>
              <p className={styles.body}>
                It is not an ads platform and it does not read your audience&apos;s private data. Your
                credentials stay on your server, and every action is tied to the account you connected.
              </p>
              <div className={styles.actions}>
                <Button
                  variant="primary"
                  icon="arrow-right"
                  onClick={() => window.location.assign('/marketing/socials/meta')}
                >
                  Explore Meta
                </Button>
                <Button
                  variant="secondary"
                  onClick={() => window.location.assign('/marketing/socials')}
                >
                  Read the socials guide
                </Button>
              </div>
            </div>
          </div>
        </Card>

        <div className={styles.grid}>
          <Card heading="Supported today">
            <a className={styles.platform} href="/marketing/socials/meta">
              <img className={styles.logo} src="/socials/meta.svg" alt="Meta" />
              <span className={styles.platformText}>
                <strong>Meta · Facebook Pages</strong>
                <span>Facebook Pages through the Meta Graph API</span>
              </span>
            </a>
            <p className={styles.note}>
              Instagram, Messenger, WhatsApp Business and the Meta Ads APIs are not supported today.
            </p>
          </Card>
          <Card heading="What you can do">
            <ul className={styles.list}>
              <li>Connect a Facebook Page with a Page access token.</li>
              <li>Read the Page feed, photos and comments.</li>
              <li>Publish text or photo posts, then edit or delete them.</li>
              <li>See Page followers, fan count and engagement totals.</li>
            </ul>
          </Card>
        </div>

        <Card heading="Need a hand?">
          <p className={styles.body}>
            Setting up the Meta app, the Page asset and the token scopes is the fiddly part. Tell us what
            you are trying to publish and we will walk you through it.
          </p>
          <Button
            variant="secondary"
            onClick={() => window.location.assign('mailto:hello@mail.api-vyzorix.de5.net')}
          >
            Contact support
          </Button>
        </Card>
      </div>
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  intro: css({
    display: 'grid',
    gridTemplateColumns: '180px minmax(0, 1fr)',
    gap: theme.spacing(3),
    alignItems: 'center',
    '@media (max-width: 720px)': { gridTemplateColumns: '1fr' },
  }),
  art: css({ width: '100%', maxWidth: 180, justifySelf: 'center' }),
  copy: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.25) }),
  lede: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    lineHeight: 1.6,
    color: theme.colors.text.primary,
  }),
  body: css({
    margin: 0,
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.65,
    color: theme.colors.text.secondary,
  }),
  actions: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1) }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(2),
    '@media (max-width: 820px)': { gridTemplateColumns: '1fr' },
  }),
  platform: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    textDecoration: 'none',
    color: theme.colors.text.primary,
    '&:hover': { borderColor: theme.colors.primary.border },
  }),
  logo: css({ width: 36, height: 36, flexShrink: 0 }),
  platformText: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    '& strong': { fontSize: theme.typography.base.fontSize, fontWeight: 600 },
    '& span': { fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary },
  }),
  note: css({
    margin: `${theme.spacing(1.5)} 0 0`,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    color: theme.colors.text.disabled,
  }),
  list: css({
    margin: 0,
    paddingLeft: 18,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.75),
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.6,
    color: theme.colors.text.secondary,
  }),
});
