import type { ReactNode } from 'react';
import { css } from '@emotion/css';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { TopicArt, type ArtTopic } from '@/lib/art';
import { DocHint } from '@/ui/components/shared/doc-hint';
import {
  DOCS_ANDROID_USAGE,
  DOCS_CONTAINER,
  DOCS_DEVICE_CLI,
  DOCS_SECURITY,
  DOCS_TERMINAL,
} from './terminal-doc-links';

export interface TerminalGuideProps {
  onOpenSession: () => void;
}

interface SectionProps {
  art: ArtTopic;
  title: string;
  children: ReactNode;
}

function Section({ art, title, children }: SectionProps) {
  const styles = useStyles2(getStyles);

  return (
    <section className={styles.section}>
      <TopicArt topic={art} size={132} className={styles.sectionArt} />
      <div className={styles.sectionBody}>
        <h3 className={styles.sectionTitle}>{title}</h3>
        {children}
      </div>
    </section>
  );
}

export function TerminalGuide({ onOpenSession }: TerminalGuideProps) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.guide}>
      <section className={styles.hero}>
        <TopicArt topic="terminal-overview" size={180} className={styles.heroArt} />
        <div className={styles.heroBody}>
          <h2 className={styles.heroTitle}>Your terminal, explained</h2>
          <p className={styles.lead}>
            The terminal is a shell inside the device&apos;s container. It is the same shell the
            Files tab browses and the same one the Vyzorix CLI runs in. This guide covers the
            CLI, the toolbar, the keyboard, recordings and the container filesystem.
          </p>
          <div className={styles.actions}>
            <Button variant="primary" size="sm" onClick={onOpenSession}>
              Open a session
            </Button>
            <a className={styles.textLink} href={DOCS_TERMINAL} target="_blank" rel="noreferrer">
              Read the full guide
            </a>
          </div>
        </div>
      </section>

      <DocHint
        href={DOCS_TERMINAL}
        label="The terminal guide"
        newUser="New here? Start with the CLI, then the toolbar and keys. Every section below has a short version and a link to the full documentation."
        returning={[
          'Welcome back. The sections below are the quick refresher; jump to the one you need.',
          'Pick up where you left off: CLI, toolbar, keys, recordings.',
        ]}
        familiar={[
          'Reference first: the sections below are grouped by task.',
          'Quick lookup: CLI, toolbar, keys, recordings.',
        ]}
      >
        New here? Start with the CLI, then the toolbar and keys. Every section below has a short
        version and a link to the full documentation.
      </DocHint>

      <Section art="terminal-cli" title="What is the Vyzorix CLI?">
        <p>
          <code>vyzorix</code> is the device-side CLI that runs inside the container. It is not
          the deploy CLI on your laptop: it lists the device APIs your session may call and
          prints JSON, so it works from a shell and from a script.
        </p>
        <pre className={styles.code}>{`vyzorix                 # who you are, and the commands you may run
vyzorix whoami          # identity, role, organization, expiry
vyzorix battery         # one call: JSON out, non-zero exit on failure
vyzorix help <command>  # a command's own help`}</pre>
      </Section>

      <Section art="terminal-getting-started" title="Getting started">
        <p>
          Open a session and wait for the prompt. Type <code>vyzorix</code> to see the command
          groups. Only the commands your role and the device tier allow are shown; the rest are
          dimmed.
        </p>
        <p>
          Commands have a short form and a wire API name. Both reach the same handler, so
          <code>vyzorix mem</code> and <code>vyzorix memory_info</code> are the same call.
        </p>
        <pre className={styles.code}>{`vyzorix bt state
vyzorix wdbg shell
vyzorix wruntime set runtime=runsc docker=true
vyzorix memory_info     # a raw wire API name also works`}</pre>
        <p>
          A bare command that only exists with a subcommand prints its formats (for example
          <code>bt needs a subcommand: state | ctrl</code>) instead of failing.
        </p>
      </Section>

      <Section art="terminal-toolbar" title="The toolbar">
        <p>Each session has its own toolbar. These are the controls, left to right:</p>
        <table className={styles.table}>
          <thead>
            <tr>
              <th className={styles.th}>Control</th>
              <th className={styles.th}>What it does</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td className={styles.td}>Find</td>
              <td className={styles.td}>Search the scrollback; Previous/Next jump between matches.</td>
            </tr>
            <tr>
              <td className={styles.td}>Copy</td>
              <td className={styles.td}>Copy the selection, or the whole buffer when nothing is selected.</td>
            </tr>
            <tr>
              <td className={styles.td}>Clear</td>
              <td className={styles.td}>Clear the visible buffer. The shell keeps running.</td>
            </tr>
            <tr>
              <td className={styles.td}>Session expiry</td>
              <td className={styles.td}>Change the session&apos;s lifetime, up to the server cap.</td>
            </tr>
            <tr>
              <td className={styles.td}>Details</td>
              <td className={styles.td}>Device, user, role, session id, size, recording and expiry.</td>
            </tr>
            <tr>
              <td className={styles.td}>Text size</td>
              <td className={styles.td}>Drag to resize terminal text; the size is remembered per browser.</td>
            </tr>
            <tr>
              <td className={styles.td}>Wireless ADB</td>
              <td className={styles.td}>Provision or disable the tier-2 <code>adb shell</code>.</td>
            </tr>
            <tr>
              <td className={styles.td}>On-screen keys</td>
              <td className={styles.td}>Show the touch keybar for devices without a physical keyboard.</td>
            </tr>
            <tr>
              <td className={styles.td}>Full screen</td>
              <td className={styles.td}>Fill the viewport; Esc leaves full screen.</td>
            </tr>
          </tbody>
        </table>
      </Section>

      <Section art="terminal-keys" title="Keyboard and on-screen keys">
        <table className={styles.table}>
          <thead>
            <tr>
              <th className={styles.th}>Key</th>
              <th className={styles.th}>What it does</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td className={styles.td}>Shift + PageUp / PageDown</td>
              <td className={styles.td}>Scroll one page through the scrollback.</td>
            </tr>
            <tr>
              <td className={styles.td}>Ctrl + Shift + Home / End</td>
              <td className={styles.td}>Jump to the top or bottom of the scrollback.</td>
            </tr>
            <tr>
              <td className={styles.td}>Esc · Tab · Ctrl · Alt · arrows · ^C · Enter</td>
              <td className={styles.td}>On-screen keybar; Ctrl and Alt modify the next key you press.</td>
            </tr>
          </tbody>
        </table>
        <p>
          The keybar docks above the soft keyboard on touch devices. The terminal icon in the
          toolbar shows or hides it.
        </p>
      </Section>

      <Section art="terminal-recording" title="Session recording">
        <p>
          Recording is opt-in per session. The server writes a cast file of the terminal
          output, so a session can be replayed and reviewed later. It records what the user
          actually saw, not the device&apos;s raw stream.
        </p>
        <ul>
          <li>Recording is a session option when the deployment has a recording directory.</li>
          <li>The Recordings tab lists sessions you may access; the owner and permitted roles can review them.</li>
          <li>Treat a recording as sensitive: anything printed in the shell is captured, including pasted secrets.</li>
        </ul>
      </Section>

      <Section art="terminal-files" title="The container filesystem">
        <p>
          The Files tab browses the same tree the shell sees. Upload, download, rename, delete
          and preview files; archives can be extracted in place. Changes happen inside the
          container, so the shell sees them immediately.
        </p>
        <ul>
          <li>Delete and rename are destructive. When your organization enables destructive confirmation, they ask for a passkey or MFA code before the change.</li>
          <li>The container&apos;s <code>/usr/local</code> holds the Vyzorix CLI and app tools; app storage survives a rootfs replacement.</li>
          <li>Previews are read-only. Use the shell for anything the browser cannot render.</li>
        </ul>
      </Section>

      <Section art="terminal-adb" title="Wireless ADB (tier 2)">
        <p>
          The wireless-debugging shell gives the container an <code>adb shell</code> as uid
          2000. It reaches <code>pm</code>, <code>am</code>, <code>dumpsys</code> and the full
          logcat, but not <code>/data</code> or root. Root stays tier 3.
        </p>
        <pre className={styles.code}>{`vyzorix wdbg set enabled=true code=123456   # pair once
vyzorix wdbg shell                         # state and serial
vyzorix wdbg set enabled=false             # switch it off`}</pre>
        <p>
          Read the 6-digit code from Developer options → Wireless debugging → “Pair device with
          pairing code”. The toolbar&apos;s smartphone icon opens the same flow.
        </p>
      </Section>

      <Section art="terminal-docker" title="Docker in the container">
        <p>
          Docker runs inside the container, not on the phone. Turning it on downloads gVisor
          and the engine on demand; the provisioning step is reported while it runs.
        </p>
        <pre className={styles.code}>{`vyzorix wruntime set runtime=runsc docker=true
vyzorix wruntime        # poll until provisioning.state is ready`}</pre>
        <p>Open a new session after it is ready; an already-open shell keeps the runtime it started with.</p>
      </Section>

      <Section art="terminal-security" title="Safety and scope">
        <ul>
          <li>Commands are scoped by your role and the device tier. The CLI dims what you cannot call, and the bridge refuses it too.</li>
          <li>Critical commands and enabled destructive actions may require a confirmation or a second factor.</li>
          <li>The shell runs inside the container; it is not a root shell on the phone.</li>
          <li>Do not paste secrets into a session, especially a recorded one. Close sessions you are done with: they hold a shell and a slot.</li>
        </ul>
      </Section>

      <Section art="error-offline" title="Troubleshooting">
        <table className={styles.table}>
          <thead>
            <tr>
              <th className={styles.th}>What you see</th>
              <th className={styles.th}>What to do</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td className={styles.td}>Device offline</td>
              <td className={styles.td}>Reconnect the device; the terminal reconnects and reattaches the shell.</td>
            </tr>
            <tr>
              <td className={styles.td}>Session detached</td>
              <td className={styles.td}>The shell outlived the socket. Reattach from Sessions or open a new session.</td>
            </tr>
            <tr>
              <td className={styles.td}>not in your scope</td>
              <td className={styles.td}>Your role does not include that API. Ask an organization administrator.</td>
            </tr>
            <tr>
              <td className={styles.td}>unknown user</td>
              <td className={styles.td}>The shell has no session identity (an old reattach). Open a new session.</td>
            </tr>
            <tr>
              <td className={styles.td}>no such command</td>
              <td className={styles.td}>The list shows the formats; use the subcommand form (for example <code>bt state</code>).</td>
            </tr>
          </tbody>
        </table>
      </Section>

      <Section art="browse" title="Further reading">
        <ul className={styles.links}>
          <li><a href={DOCS_TERMINAL} target="_blank" rel="noreferrer">The terminal guide</a> — this page, in full.</li>
          <li><a href={DOCS_DEVICE_CLI} target="_blank" rel="noreferrer">The on-device CLI</a> — the command index.</li>
          <li><a href={DOCS_CONTAINER} target="_blank" rel="noreferrer">The Debian container</a> — the userspace and the runtime tiers.</li>
          <li><a href={DOCS_ANDROID_USAGE} target="_blank" rel="noreferrer">Using a device</a> — terminal, apps, Docker, USB and telemetry.</li>
          <li><a href={DOCS_SECURITY} target="_blank" rel="noreferrer">Account security</a> — MFA, passkeys and step-up.</li>
        </ul>
      </Section>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  guide: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
  }),
  hero: css({
    display: 'flex',
    gap: theme.spacing(2),
    alignItems: 'center',
    flexWrap: 'wrap',
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.elevated,
  }),
  heroArt: css({ flex: '0 0 auto' }),
  heroBody: css({ flex: 1, minWidth: 280 }),
  heroTitle: css({
    margin: '0 0 6px',
    fontSize: theme.typography.lg.fontSize,
    color: theme.colors.text.primary,
  }),
  lead: css({
    margin: '0 0 10px',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
  }),
  actions: css({ display: 'flex', gap: theme.spacing(1), alignItems: 'center', flexWrap: 'wrap' }),
  textLink: css({
    color: theme.colors.primary.text,
    fontSize: theme.typography.sm.fontSize,
    textDecoration: 'underline',
    textUnderlineOffset: 2,
  }),
  section: css({
    display: 'flex',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.elevated,
  }),
  sectionArt: css({ flex: '0 0 auto', alignSelf: 'flex-start' }),
  sectionBody: css({
    flex: 1,
    minWidth: 260,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    '& p': { margin: '0 0 8px' },
    '& p:last-child': { marginBottom: 0 },
    '& ul': { margin: '0 0 8px', paddingLeft: 18 },
    '& li': { marginBottom: 4 },
    '& code': {
      fontFamily: "'JetBrains Mono', monospace",
      fontSize: 12,
      color: theme.colors.text.primary,
    },
  }),
  sectionTitle: css({
    margin: '0 0 8px',
    fontSize: theme.typography.lg.fontSize,
    color: theme.colors.text.primary,
  }),
  code: css({
    margin: '8px 0',
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.sm,
    background: '#0f0f0f',
    border: `1px solid ${theme.colors.border.weak}`,
    color: theme.colors.text.primary,
    fontFamily: "'JetBrains Mono', monospace",
    fontSize: 12,
    lineHeight: 1.55,
    overflowX: 'auto',
    whiteSpace: 'pre',
  }),
  table: css({
    width: '100%',
    borderCollapse: 'collapse',
    margin: '4px 0 8px',
    fontSize: theme.typography.sm.fontSize,
  }),
  th: css({
    textAlign: 'left',
    padding: '6px 8px',
    borderBottom: `1px solid ${theme.colors.border.medium}`,
    color: theme.colors.text.primary,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  td: css({
    padding: '6px 8px',
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    verticalAlign: 'top',
  }),
  links: css({ margin: 0, paddingLeft: 18, '& a': { color: theme.colors.primary.text } }),
});
