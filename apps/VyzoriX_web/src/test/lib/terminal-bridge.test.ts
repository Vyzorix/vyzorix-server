import { afterEach, describe, expect, it } from 'vitest';
import { openInTerminal, registerTerminalSender } from '@/lib/terminal/terminal-bridge';

describe('terminal bridge', () => {
  afterEach(() => registerTerminalSender(null));

  it('reports when no shell is attached', () => {
    expect(openInTerminal('/sdcard')).toBe(false);
  });

  it('sends a cd into the active shell', () => {
    const sent: string[] = [];
    registerTerminalSender((data) => sent.push(data));

    expect(openInTerminal('/sdcard')).toBe(true);
    expect(sent).toEqual(["cd -- '/sdcard'\r"]);
  });

  it('quotes a path containing a single quote', () => {
    const sent: string[] = [];
    registerTerminalSender((data) => sent.push(data));

    openInTerminal("/home/apps/o'brien");

    expect(sent).toEqual(["cd -- '/home/apps/o'\\''brien'\r"]);
  });
});
