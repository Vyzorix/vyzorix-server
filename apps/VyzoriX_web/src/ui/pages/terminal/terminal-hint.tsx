import { Button } from '@vyzorix/ui';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { DOCS_TERMINAL } from './terminal-doc-links';
import type { TerminalTab } from './terminal-tabs';

type HintTab = Exclude<TerminalTab, 'guide'>;

const HINTS: Record<HintTab, string> = {
  session:
    'A shell inside the device container. Type vyzorix to see the commands your session may run; the toolbar and keys are in the guide.',
  files:
    'This is the same filesystem the shell sees. Rename and delete can ask for a passkey or MFA code when your organization enables destructive confirmation.',
  recordings:
    'Recordings are cast files of terminal sessions, kept so a session can be reviewed later. Recording is opt-in per session.',
  limits:
    'These limits keep terminal sessions safe and predictable. Your role decides what you can do here.',
};

export interface TerminalHintProps {
  tab: HintTab;
  onOpenGuide: () => void;
}

export function TerminalHint({ tab, onOpenGuide }: TerminalHintProps) {
  return (
    <DocHint
      href={DOCS_TERMINAL}
      label="Read the terminal guide"
      newUser={`New here? ${HINTS[tab]} The guide below walks through the shell, files and recordings step by step.`}
      returning={[
        `Welcome back. ${HINTS[tab]}`,
        `Pick up where you left off. ${HINTS[tab]}`,
      ]}
      familiar={[`Reference: ${HINTS[tab]}`, `Quick refresher: ${HINTS[tab]}`]}
      action={
        <Button size="sm" variant="secondary" fill="text" onClick={onOpenGuide}>
          Open the guide
        </Button>
      }
    >
      {HINTS[tab]}
    </DocHint>
  );
}
