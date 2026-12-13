import { css, cx } from '@emotion/css';
import { useEffect, useState } from 'react';
import {
  BrandWordmark,
  Button,
  Icon,
  Input,
  useStyles2,
  type IconName,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { usePatchMePreferences } from '@/generated-rq/settings/user-settings';
import { useVyzorAnalytics } from '@/hooks/analytics';
import { usePreferencesStore, type OnboardingSource } from '@/stores/preferences-store';
import { useAuthStore, useOnboardingStore } from '@/stores';
import { ONBOARDING_TOTAL_STEPS, readOnboardingStep } from '@/lib/onboarding-progress';
import { VYZOR_ANALYTICS_EVENTS } from '@/lib/analytics';

interface SourceOption {
  value: Exclude<OnboardingSource, ''>;
  label: string;
  detail: string;
  icon: IconName;
}

const SOURCES: SourceOption[] = [
  { value: 'search', label: 'Search engine', detail: 'Google, Bing, DuckDuckGo', icon: 'search' },
  { value: 'github', label: 'GitHub', detail: 'A repository, issue or release', icon: 'code' },
  { value: 'friend', label: 'Friend or colleague', detail: 'Someone told me about it', icon: 'users' },
  { value: 'social', label: 'Social media', detail: 'X, Reddit, YouTube, LinkedIn', icon: 'globe' },
  { value: 'blog', label: 'Blog or article', detail: 'A post, newsletter or docs', icon: 'book-open' },
  { value: 'event', label: 'Conference or event', detail: 'A talk, meetup or demo', icon: 'calendar' },
  { value: 'other', label: 'Other', detail: 'Tell us where', icon: 'plus' },
  {
    value: 'prefer_not_to_say',
    label: 'Prefer not to say',
    detail: 'Skip this question',
    icon: 'eye-off',
  },
];

const STEP_LABELS = ['About you', 'The estate', 'Enrol a device', 'Stay in control'];

const FEATURES = [
  { icon: 'smartphone' as const, title: 'Enrol devices', detail: 'One to one hundred phones, one estate.' },
  { icon: 'terminal' as const, title: 'Operate them', detail: 'Terminal, commands and telemetry.' },
  { icon: 'box' as const, title: 'Deploy apps', detail: 'A signed ARM64 build pipeline.' },
];

const CAPABILITIES = [
  { icon: 'activity' as const, title: 'Telemetry', detail: 'CPU, memory, battery, thermal, network and storage.' },
  { icon: 'bell' as const, title: 'Alerts', detail: 'Rules that page Slack, PagerDuty or Opsgenie.' },
  { icon: 'box' as const, title: 'Updates', detail: 'Signed rollouts and acknowledgements.' },
  { icon: 'shield' as const, title: 'Permissions', detail: 'Scoped grants and an audit trail.' },
];

export function WelcomePage() {
  const styles = useStyles2(getStyles);
  const analytics = useVyzorAnalytics();
  const patchPreferences = usePatchMePreferences();
  const userId = useAuthStore((s) => s.user?.id ?? null);
  const saveStep = useOnboardingStore((s) => s.saveStep);
  const complete = useOnboardingStore((s) => s.complete);
  const [step, setStep] = useState(() =>
    Math.min(readOnboardingStep(userId), ONBOARDING_TOTAL_STEPS - 1),
  );
  const [source, setSource] = useState<OnboardingSource>('');
  const [detail, setDetail] = useState('');

  useEffect(() => {
    if (userId && readOnboardingStep(userId) >= ONBOARDING_TOTAL_STEPS) {
      window.location.assign('/app');
    }
  }, [userId]);

  useEffect(() => {
    analytics.track(VYZOR_ANALYTICS_EVENTS.onboardingStepViewed, { step, total: 4 });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step]);

  const goTo = (next: number) => {
    const clamped = Math.min(Math.max(next, 0), ONBOARDING_TOTAL_STEPS - 1);
    setStep(clamped);
    saveStep(clamped);
  };

  const finish = (destination: '/app' | '/app/devices') => {
    const cleanDetail = detail.trim();
    if (userId) complete(userId);
    usePreferencesStore.setState({
      onboardingSource: source,
      onboardingDetail: cleanDetail,
      onboardingCompleted: true,
    });
    patchPreferences.mutate({
      data: {
        preferences: {
          onboarding_source: source,
          onboarding_detail: cleanDetail,
          onboarding_completed: true,
        },
      } as never,
    });
    analytics.track(VYZOR_ANALYTICS_EVENTS.onboardingCompleted, {
      source: source || 'unanswered',
      detail: cleanDetail || undefined,
    });
    window.location.assign(destination);
  };

  const next = () => {
    if (step === 0) {
      if (!source) return;
      analytics.track(VYZOR_ANALYTICS_EVENTS.onboardingReferralSource, {
        source,
        detail: detail.trim() || undefined,
      });
      goTo(1);
      return;
    }
    if (step < 3) {
      goTo(step + 1);
      return;
    }
    finish('/app');
  };

  const back = () => goTo(step - 1);

  return (
    <div className={styles.page}>
      <div className={styles.backdrop} aria-hidden="true" />
      <div className={styles.grid} aria-hidden="true" />

      <header className={styles.topbar}>
        <BrandWordmark height={22} />
        <div className={styles.topRight}>
          <span className={styles.stepCount}>
            Step {step + 1} of 4
          </span>
          {step > 0 ? (
            <button type="button" className={styles.skip} onClick={() => finish('/app')}>
              Skip
            </button>
          ) : null}
        </div>
      </header>

      <main className={styles.main}>
        <section className={styles.panel} aria-live="polite">
          <div className={styles.progress} aria-hidden="true">
            {STEP_LABELS.map((label, index) => (
              <span
                key={label}
                className={cx(styles.segment, index <= step && styles.segmentActive)}
                title={label}
              />
            ))}
          </div>

          {step === 0 ? (
            <div className={styles.content}>
              <span className={styles.eyebrow}>Welcome to Vyzorix</span>
              <h1 className={styles.title}>Where did you hear about us?</h1>
              <p className={styles.subtitle}>
                This helps us understand how people find Vyzorix. Your answer is stored with your
                account and used for product analytics.
              </p>

              <div className={styles.options} role="group" aria-label="Where did you hear about Vyzorix?">
                {SOURCES.map((option) => {
                  const selected = source === option.value;
                  return (
                    <button
                      key={option.value}
                      type="button"
                      className={cx(styles.option, selected && styles.optionSelected)}
                      aria-pressed={selected}
                      onClick={() => setSource(option.value)}
                    >
                      <span className={styles.optionIcon}>
                        <Icon name={option.icon} size="md" />
                      </span>
                      <span className={styles.optionBody}>
                        <span className={styles.optionLabel}>{option.label}</span>
                        <span className={styles.optionDetail}>{option.detail}</span>
                      </span>
                      <span className={cx(styles.radio, selected && styles.radioSelected)} aria-hidden="true" />
                    </button>
                  );
                })}
              </div>

              {source === 'other' ? (
                <div className={styles.otherField}>
                  <Input
                    value={detail}
                    onChange={(event) => setDetail(event.target.value)}
                    placeholder="A podcast, a forum, a friend…"
                    aria-label="Where did you hear about Vyzorix?"
                    maxLength={160}
                  />
                </div>
              ) : null}

              <div className={styles.actions}>
                <span className={styles.note}>Takes one answer. No follow-up email.</span>
                <Button variant="primary" icon="arrow-right" disabled={!source} onClick={next}>
                  Continue
                </Button>
              </div>
            </div>
          ) : null}

          {step === 1 ? (
            <div className={styles.content}>
              <span className={styles.eyebrow}>The estate</span>
              <h1 className={styles.title}>One console for the phones you already own.</h1>
              <p className={styles.subtitle}>
                Vyzorix turns one to one hundred Android phones into a private Linux server estate — up to
                500 per organisation for a farm. The console is the control plane: enrol the phones,
                run signed commands, watch telemetry, and deploy apps.
              </p>

              <div className={styles.split}>
                <div className={styles.estate}>
                  <div className={styles.estateBar}>
                    <span className={styles.windowDot} />
                    <span className={styles.windowDot} />
                    <span className={styles.windowDot} />
                    <span className={styles.estateTitle}>estate</span>
                  </div>
                  <div className={styles.estateRow}>
                    <span className={styles.deviceDot} />
                    <span>old-pixel-4</span>
                    <span className={styles.estateMeta}>online</span>
                  </div>
                  <div className={styles.estateRow}>
                    <span className={styles.deviceDot} />
                    <span>spare-oneplus</span>
                    <span className={styles.estateMeta}>84% battery</span>
                  </div>
                  <div className={styles.estateRow}>
                    <span className={cx(styles.deviceDot, styles.deviceDotWarn)} />
                    <span>drawer-samsung</span>
                    <span className={styles.estateMeta}>offline · 6m</span>
                  </div>
                </div>

                <ul className={styles.bullets}>
                  {FEATURES.map((feature) => (
                    <li key={feature.title}>
                      <span className={styles.bulletIcon}>
                        <Icon name={feature.icon} size="sm" />
                      </span>
                      <span>
                        <strong>{feature.title}</strong>
                        <span className={styles.bulletDetail}>{feature.detail}</span>
                      </span>
                    </li>
                  ))}
                </ul>
              </div>

              <div className={styles.actions}>
                <Button variant="secondary" fill="text" icon="arrow-left" onClick={back}>
                  Back
                </Button>
                <Button variant="primary" icon="arrow-right" onClick={next}>
                  Continue
                </Button>
              </div>
            </div>
          ) : null}

          {step === 2 ? (
            <div className={styles.content}>
              <span className={styles.eyebrow}>First device</span>
              <h1 className={styles.title}>Start with one phone.</h1>
              <p className={styles.subtitle}>
                Install the Vyzorix agent on a phone, open the device inbox, and approve the request.
                The console takes over from there.
              </p>

              <ol className={styles.steps}>
                <li>
                  <span className={styles.stepIndex}>1</span>
                  <span>
                    <strong>Install the mini agent</strong>
                    <span className={styles.stepDetail}>
                      The ~12 MB mini goes on the phone and pulls the full agent itself; start it from the notification.
                    </span>
                  </span>
                </li>
                <li>
                  <span className={styles.stepIndex}>2</span>
                  <span>
                    <strong>Submit the request</strong>
                    <span className={styles.stepDetail}>
                      The phone appears in the device inbox with its model and IMEI.
                    </span>
                  </span>
                </li>
                <li>
                  <span className={styles.stepIndex}>3</span>
                  <span>
                    <strong>Approve it</strong>
                    <span className={styles.stepDetail}>
                      Name the phone, set its tags and thresholds, and it joins the estate.
                    </span>
                  </span>
                </li>
              </ol>

              <div className={styles.actions}>
                <Button variant="secondary" fill="text" icon="arrow-left" onClick={back}>
                  Back
                </Button>
                <div className={styles.actionGroup}>
                  <Button variant="secondary" onClick={() => finish('/app')}>
                    I&apos;ll do it later
                  </Button>
                  <Button variant="primary" icon="arrow-right" onClick={next}>
                    Continue
                  </Button>
                </div>
              </div>
              <p className={styles.note}>
                Ready now?{' '}
                <button
                  type="button"
                  className={styles.inlineLink}
                  onClick={() => finish('/app')}
                >
                  Open the device inbox
                </button>
              </p>
            </div>
          ) : null}

          {step === 3 ? (
            <div className={styles.content}>
              <span className={styles.eyebrow}>Stay in control</span>
              <h1 className={styles.title}>You are in control.</h1>
              <p className={styles.subtitle}>
                Every command is signed, high-risk actions need a fresh proof, and the audit log
                keeps the record. The whole estate is one surface.
              </p>

              <div className={styles.capabilities}>
                {CAPABILITIES.map((capability) => (
                  <div key={capability.title} className={styles.capability}>
                    <span className={styles.capabilityIcon}>
                      <Icon name={capability.icon} size="md" />
                    </span>
                    <span>
                      <strong>{capability.title}</strong>
                      <span className={styles.capabilityDetail}>{capability.detail}</span>
                    </span>
                  </div>
                ))}
              </div>

              <div className={styles.actions}>
                <Button variant="secondary" fill="text" icon="arrow-left" onClick={back}>
                  Back
                </Button>
                <Button
                  variant="primary"
                  icon="arrow-right"
                  loading={patchPreferences.isPending}
                  onClick={() => finish('/app')}
                >
                  Enter the console
                </Button>
              </div>
            </div>
          ) : null}
        </section>
      </main>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({
    position: 'relative',
    display: 'flex',
    flexDirection: 'column',
    minHeight: '100vh',
    padding: `${theme.spacing(3)} ${theme.spacing(2)}`,
    background: theme.colors.background.canvas,
    color: theme.colors.text.primary,
    overflow: 'hidden',
  }),
  backdrop: css({
    position: 'fixed',
    inset: 0,
    pointerEvents: 'none',
    background:
      'radial-gradient(ellipse 60% 50% at 10% 0%, rgba(139,30,63,.20) 0%, transparent 60%), radial-gradient(ellipse 50% 60% at 100% 100%, rgba(244,63,94,.10) 0%, transparent 55%)',
  }),
  grid: css({
    position: 'fixed',
    inset: 0,
    pointerEvents: 'none',
    opacity: 0.22,
    backgroundImage: `linear-gradient(${theme.colors.border.weak} 1px, transparent 1px), linear-gradient(90deg, ${theme.colors.border.weak} 1px, transparent 1px)`,
    backgroundSize: '48px 48px',
    maskImage: 'radial-gradient(ellipse at center, black 0%, transparent 78%)',
    WebkitMaskImage: 'radial-gradient(ellipse at center, black 0%, transparent 78%)',
  }),
  topbar: css({
    position: 'relative',
    zIndex: 1,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    width: '100%',
    maxWidth: 1040,
    margin: '0 auto',
    paddingBottom: theme.spacing(3),
  }),
  topRight: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(2) }),
  stepCount: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    fontVariantNumeric: 'tabular-nums',
  }),
  skip: css({
    border: 'none',
    background: 'transparent',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
    padding: 0,
    '&:hover': { color: theme.colors.text.primary },
  }),
  main: css({
    position: 'relative',
    zIndex: 1,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    flex: 1,
    width: '100%',
    paddingBottom: theme.spacing(4),
  }),
  panel: css({
    width: '100%',
    maxWidth: 760,
    padding: theme.spacing(3),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.lg,
    boxShadow: theme.shadows.z3,
    '@media (max-width: 640px)': { padding: theme.spacing(2) },
  }),
  progress: css({ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 6, marginBottom: theme.spacing(3) }),
  segment: css({ height: 3, borderRadius: 999, background: theme.colors.border.weak, transition: 'background .2s' }),
  segmentActive: css({ background: theme.colors.primary.main }),
  content: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  eyebrow: css({
    color: theme.colors.primary.text,
    fontSize: 11,
    fontWeight: 600,
    letterSpacing: '0.12em',
    textTransform: 'uppercase',
  }),
  title: css({
    margin: 0,
    fontFamily: theme.typography.fontFamily,
    fontSize: 'clamp(1.7rem, 3.4vw, 2.4rem)',
    fontWeight: 600,
    letterSpacing: '-0.025em',
    lineHeight: 1.12,
  }),
  subtitle: css({
    margin: 0,
    maxWidth: 620,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.65,
  }),
  options: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(1.25),
    marginTop: theme.spacing(1),
    '@media (max-width: 640px)': { gridTemplateColumns: '1fr' },
  }),
  option: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.25),
    padding: theme.spacing(1.5),
    textAlign: 'left',
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.md,
    background: 'transparent',
    color: theme.colors.text.primary,
    cursor: 'pointer',
    transition: 'border-color .15s, background .15s',
    '&:hover': { borderColor: theme.colors.border.strong, background: theme.colors.action.hover },
  }),
  optionSelected: css({
    borderColor: theme.colors.primary.border,
    background: theme.colors.primary.subtleBackground,
    '&:hover': { borderColor: theme.colors.primary.border, background: theme.colors.primary.subtleBackground },
  }),
  optionIcon: css({
    display: 'grid',
    placeItems: 'center',
    width: 36,
    height: 36,
    flexShrink: 0,
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.background.secondary,
    color: theme.colors.primary.text,
  }),
  optionBody: css({ display: 'flex', flexDirection: 'column', gap: 1, flex: 1, minWidth: 0 }),
  optionLabel: css({ fontSize: theme.typography.base.fontSize, fontWeight: 500 }),
  optionDetail: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  radio: css({
    width: 16,
    height: 16,
    flexShrink: 0,
    borderRadius: '50%',
    border: `1px solid ${theme.colors.border.strong}`,
    transition: 'border-color .15s, box-shadow .15s',
  }),
  radioSelected: css({
    borderColor: theme.colors.primary.border,
    boxShadow: `inset 0 0 0 4px ${theme.colors.background.primary}, inset 0 0 0 8px ${theme.colors.primary.main}`,
  }),
  otherField: css({ marginTop: theme.spacing(1) }),
  actions: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    marginTop: theme.spacing(2),
    paddingTop: theme.spacing(2),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    flexWrap: 'wrap',
  }),
  actionGroup: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  note: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  inlineLink: css({
    padding: 0,
    border: 'none',
    background: 'transparent',
    color: theme.colors.primary.text,
    font: 'inherit',
    cursor: 'pointer',
    textDecoration: 'underline',
    textUnderlineOffset: 2,
    '&:hover': { color: theme.colors.text.primary },
  }),
  split: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr)',
    gap: theme.spacing(3),
    alignItems: 'center',
    marginTop: theme.spacing(1),
    '@media (max-width: 640px)': { gridTemplateColumns: '1fr' },
  }),
  estate: css({
    display: 'flex',
    flexDirection: 'column',
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.md,
    background: theme.colors.background.canvas,
    overflow: 'hidden',
  }),
  estateBar: css({
    display: 'flex',
    alignItems: 'center',
    gap: 6,
    padding: `${theme.spacing(1)} ${theme.spacing(1.5)}`,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.secondary,
  }),
  windowDot: css({ width: 7, height: 7, borderRadius: '50%', background: theme.colors.border.strong }),
  estateTitle: css({ marginLeft: 4, color: theme.colors.text.secondary, fontSize: 11 }),
  estateRow: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: `${theme.spacing(1)} ${theme.spacing(1.5)}`,
    fontSize: theme.typography.sm.fontSize,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    '&:last-child': { borderBottom: 'none' },
  }),
  deviceDot: css({ width: 6, height: 6, borderRadius: '50%', background: theme.colors.success.main, flexShrink: 0 }),
  deviceDotWarn: css({ background: theme.colors.warning.main }),
  estateMeta: css({ marginLeft: 'auto', color: theme.colors.text.secondary, fontSize: 11 }),
  bullets: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    '& li': { display: 'flex', gap: theme.spacing(1), alignItems: 'flex-start' },
    '& strong': { display: 'block', fontSize: theme.typography.base.fontSize, fontWeight: 500 },
  }),
  bulletIcon: css({
    display: 'grid',
    placeItems: 'center',
    width: 26,
    height: 26,
    flexShrink: 0,
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.primary.subtleBackground,
    color: theme.colors.primary.text,
  }),
  bulletDetail: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.5 }),
  steps: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    counterReset: 'step',
    '& li': { display: 'flex', gap: theme.spacing(1.5), alignItems: 'flex-start' },
    '& strong': { display: 'block', fontSize: theme.typography.base.fontSize, fontWeight: 500 },
  }),
  stepIndex: css({
    display: 'grid',
    placeItems: 'center',
    width: 28,
    height: 28,
    flexShrink: 0,
    borderRadius: '50%',
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: 600,
  }),
  stepDetail: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.55 }),
  capabilities: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(1.25),
    '@media (max-width: 640px)': { gridTemplateColumns: '1fr' },
  }),
  capability: css({
    display: 'flex',
    gap: theme.spacing(1),
    alignItems: 'flex-start',
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.md,
    background: theme.colors.background.secondary,
    '& strong': { display: 'block', fontSize: theme.typography.base.fontSize, fontWeight: 500 },
  }),
  capabilityIcon: css({
    display: 'grid',
    placeItems: 'center',
    width: 30,
    height: 30,
    flexShrink: 0,
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.primary.subtleBackground,
    color: theme.colors.primary.text,
  }),
  capabilityDetail: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.5 }),
});
