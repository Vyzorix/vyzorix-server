import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Button, Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { DOCS_ANDROID } from '@/lib/docs';
import { agentStepScreenshot, type AgentStepTopic } from '@/lib/onboarding-screenshots';

interface AgentStep {
  topic: AgentStepTopic;
  title: string;
  body: string;
  path?: string;
}

const STEPS: AgentStep[] = [
  {
    topic: 'install',
    title: 'Install the mini agent',
    body: 'Download the mini agent (about 12 MB) and open it from your downloads. It is the same package as the full agent, signed by Vyzorix. The small download is deliberate: Android is where big sideloads get cancelled, and the full agent is 60+ MB. The mini installs in seconds and then pulls the full agent itself as an update.',
    path: 'Updates → Agent build',
  },
  {
    topic: 'sideload-warning',
    title: 'Tap "Install anyway"',
    body: 'Play Protect flags the agent because it is sideloaded and asks for more than a store app would. That warning is expected. Tap Install anyway (sometimes behind More details) and let the install finish.',
  },
  {
    topic: 'notification-start',
    title: 'Start it from the notification',
    body: 'The agent posts a "Start Vyzorix" notification as soon as it is installed — accessibility is not needed to start. Tap Start; the mini then downloads the full agent and hands it to the installer, so tap Update when it appears. If the notification does not show, open the Vyzorix app once: it posts the same start state.',
  },
  {
    topic: 'accessibility-restricted',
    title: 'Enable accessibility when the switch appears (optional)',
    body: 'The accessibility service is optional — it hides the launcher icon and re-posts the Start notification. Go to Settings → Accessibility → Downloaded apps → Vyzorix. Some phones grey the toggle out for a while and say the restricted setting is not allowed; the agent runs without it, so come back when the OS offers the switch.',
    path: 'Settings → Accessibility',
  },
  {
    topic: 'grant-restricted',
    title: 'Allow restricted settings, then turn Vyzorix on',
    body: 'If the toggle is still blocked, go to Settings → Apps → See all apps → Vyzorix → tap ⋯ in the top right → Allow restricted settings → confirm. Then return to Accessibility and turn Vyzorix on. This step can be done at any time after the agent is running.',
    path: 'Settings → Apps → Vyzorix → ⋯',
  },
  {
    topic: 'pairing-code',
    title: 'Enter the pairing code',
    body: 'When the agent is ready it posts a pairing code in the notification shade. Open Device notifications, find the new request, type the code, and the phone joins your estate.',
    path: 'Device notifications',
  },
];

export function AgentInstallPage() {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.page}>
      <header className={styles.head}>
        <p className={styles.eyebrow}>Get started</p>
        <h1 className={styles.title}>Install the Vyzorix agent on a phone</h1>
        <p className={styles.subtitle}>
          Six steps, about ten minutes. The first install is a small bootstrap, and the full
          agent arrives as an update; the accessibility steps are optional and can wait.
        </p>
        <div className={styles.actions}>
          <Link to="/app/updates" className={styles.plainLink}>
            <Button variant="primary" icon="download">
              Get the agent build
            </Button>
          </Link>
          <Link to="/app/notifications/devices" className={styles.plainLink}>
            <Button variant="secondary" fill="text" iconPlacement="right" icon="arrow-right">
              Open device notifications
            </Button>
          </Link>
        </div>
      </header>

      <DocHint
        href={DOCS_ANDROID}
        label="Read the Android guide"
        newUser="New here? The agent runs a Debian container on an unrooted phone. The guide covers what it needs, what it can reach, and how the pairing code works."
        returning={[
          'Welcome back. The guide covers the agent, its container and the permissions it asks for.',
          'Pick up where you left off: install, unblock the restricted setting, then pair.',
        ]}
        familiar="The Android guide covers the agent runtime and its permissions."
      />

      <ol className={styles.steps} aria-label="Installing the Vyzorix agent">
        {STEPS.map((step, index) => {
          const shot = agentStepScreenshot(step.topic);
          return (
            <li key={step.topic} className={styles.step}>
              <div className={styles.stepHead}>
                <span className={styles.stepIndex} aria-hidden>
                  {index + 1}
                </span>
                <div className={styles.stepCopy}>
                  <h2 className={styles.stepTitle}>{step.title}</h2>
                  {step.path ? <span className={styles.stepPath}>{step.path}</span> : null}
                  <p className={styles.stepBody}>{step.body}</p>
                </div>
              </div>

              {shot ? (
                <img
                  src={shot}
                  alt={`Screenshot: ${step.title}`}
                  className={styles.shot}
                  width={320}
                  height={640}
                  loading="lazy"
                  draggable={false}
                />
              ) : (
                <div className={styles.shotPlaceholder} role="img" aria-label={`Screenshot coming soon: ${step.title}`}>
                  <Icon name="image" size="xl" />
                  <span>Screenshot coming soon</span>
                  <code>src/assets/onboarding/agent/{step.topic}/</code>
                </div>
              )}
            </li>
          );
        })}
      </ol>

      <section className={styles.after} aria-label="After the device joins">
        <h2 className={styles.afterTitle}>After the phone joins</h2>
        <p className={styles.afterBody}>
          The phone appears under Devices. From there you can open a terminal, watch telemetry and
          deploy apps. The agent asks for the permissions it needs one at a time — you can grant
          more from App info → Permissions, and revoke any of them at any time.
        </p>
        <div className={styles.actions}>
          <Link to="/app/devices" className={styles.plainLink}>
            <Button variant="secondary" icon="smartphone">
              Open devices
            </Button>
          </Link>
          <Link to="/app" className={styles.plainLink}>
            <Button variant="secondary" fill="text" iconPlacement="right" icon="arrow-right">
              Back to home
            </Button>
          </Link>
        </div>
      </section>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3), maxWidth: 900 }),
  head: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  eyebrow: css({
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    letterSpacing: '0.08em',
    textTransform: 'uppercase',
    color: theme.colors.primary.text,
  }),
  title: css({
    margin: 0,
    fontSize: theme.typography.xxl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    letterSpacing: '-0.02em',
    lineHeight: 1.15,
    color: theme.colors.text.primary,
  }),
  subtitle: css({
    margin: 0,
    maxWidth: 680,
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.6,
    color: theme.colors.text.secondary,
  }),
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap', marginTop: theme.spacing(1) }),
  plainLink: css({ display: 'inline-flex', textDecoration: 'none' }),
  steps: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  step: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  stepHead: css({ display: 'flex', alignItems: 'flex-start', gap: theme.spacing(1.5) }),
  stepIndex: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 28,
    height: 28,
    flexShrink: 0,
    borderRadius: '50%',
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  stepCopy: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5), minWidth: 0 }),
  stepTitle: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  stepPath: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    fontFamily: theme.typography.code.fontFamily,
  }),
  stepBody: css({
    margin: 0,
    maxWidth: 720,
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.6,
    color: theme.colors.text.secondary,
  }),
  shot: css({
    width: '100%',
    maxWidth: 320,
    height: 'auto',
    alignSelf: 'center',
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
  }),
  shotPlaceholder: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    justifyContent: 'center',
    gap: theme.spacing(0.5),
    width: '100%',
    maxWidth: 320,
    minHeight: 220,
    alignSelf: 'center',
    padding: theme.spacing(2),
    borderRadius: theme.shape.radius.lg,
    border: `1px dashed ${theme.colors.border.medium}`,
    background: theme.colors.background.secondary,
    color: theme.colors.text.disabled,
    fontSize: theme.typography.sm.fontSize,
    textAlign: 'center',
    '& code': { fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary },
  }),
  after: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(2.5),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  afterTitle: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  afterBody: css({
    margin: 0,
    maxWidth: 720,
    fontSize: theme.typography.base.fontSize,
    lineHeight: 1.6,
    color: theme.colors.text.secondary,
  }),
});
