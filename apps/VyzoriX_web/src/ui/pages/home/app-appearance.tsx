import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { SegmentedSetting } from '@/ui/components/preferences/segmented-setting';
import { LanguageSelect } from '@/ui/components/preferences/language-select';
import { useThemeStore } from '@/stores/theme-store';
import { useVyzorI18nStore } from '@/stores/vyzor-i18n-store';
import { useVyzorTranslation } from '@/hooks/i18n';

type ThemeMode = 'dark' | 'light' | 'system';

export function AppAppearance() {
  const styles = useStyles2(getStyles);
  const { t } = useVyzorTranslation();
  const themeId = useThemeStore((s) => s.themeId);
  const followSystem = useThemeStore((s) => s.followSystem);
  const setTheme = useThemeStore((s) => s.setTheme);
  const setFollowSystem = useThemeStore((s) => s.setFollowSystem);
  const locale = useVyzorI18nStore((s) => s.locale);
  const setLocale = useVyzorI18nStore((s) => s.setLocale);

  const mode: ThemeMode = followSystem ? 'system' : themeId === 'light' ? 'light' : 'dark';

  const changeMode = (next: ThemeMode) => {
    if (next === 'system') {
      setFollowSystem(true);
      return;
    }
    setFollowSystem(false);
    setTheme(next);
  };

  return (
    <section className={styles.panel} aria-label={t('home.appearance', { defaultValue: 'Appearance and language' })}>
      <header className={styles.head}>
        <h2 className={styles.title}>{t('home.appearance', { defaultValue: 'Appearance and language' })}</h2>
        <p className={styles.note}>
          {t('home.appearanceNote', {
            defaultValue:
              'This is the app theme outside an organisation. Each organisation keeps its own theme preference.',
          })}
        </p>
      </header>

      <SegmentedSetting
        label={t('prefs.theme', { defaultValue: 'Theme' })}
        description={t('home.themeDesc', { defaultValue: 'Dark, light, or follow your device.' })}
        value={mode}
        onChange={changeMode}
        options={[
          { label: t('prefs.themeDark', { defaultValue: 'Dark' }), value: 'dark' },
          { label: t('prefs.themeLight', { defaultValue: 'Light' }), value: 'light' },
          { label: t('prefs.themeSystem', { defaultValue: 'System' }), value: 'system' },
        ]}
      />

      <div className={styles.row}>
        <div className={styles.rowText}>
          <span className={styles.rowLabel}>{t('prefs.language')}</span>
          <span className={styles.rowDescription}>
            {t('home.languageDesc', { defaultValue: 'The console language on this browser.' })}
          </span>
        </div>
        <div className={styles.rowControl}>
          <LanguageSelect
            value={locale}
            onChange={(next) => next && setLocale(next as typeof locale)}
            aria-label={t('prefs.language')}
          />
        </div>
      </div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    marginTop: theme.spacing(3),
    padding: theme.spacing(2.5),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  head: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  title: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  note: css({ margin: 0, fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  rowText: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }),
  rowLabel: css({ fontSize: theme.typography.base.fontSize, color: theme.colors.text.primary }),
  rowDescription: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  rowControl: css({ minWidth: 220 }),
});
