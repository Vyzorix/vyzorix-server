import { describe, expect, it } from 'vitest';
import { terminalCloseFailure, terminalFailure } from '@/lib/terminal/use-terminal-socket';

describe('terminal failure mapping', () => {
  it('maps the server open errors to distinct codes', () => {
    expect(terminalFailure('device is offline').code).toBe('offline');
    expect(terminalFailure('pty session limit reached').code).toBe('limit');
    expect(terminalFailure('pty session id already in use').code).toBe('duplicate');
    expect(terminalFailure('no capability resolved for this session').code).toBe('capability');
    expect(terminalFailure('step-up required').code).toBe('confirmation');
  });

  it('keeps an unmapped server message verbatim', () => {
    const failure = terminalFailure('something new happened');
    expect(failure.code).toBe('unknown');
    expect(failure.message).toBe('something new happened');
  });

  it('maps close reasons to expired and idle', () => {
    expect(terminalCloseFailure('session_expired')?.code).toBe('expired');
    expect(terminalCloseFailure('idle_timeout')?.code).toBe('idle');
    expect(terminalCloseFailure('user_closed')).toBeNull();
  });
});
