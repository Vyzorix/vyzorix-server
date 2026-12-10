import { describe, expect, it } from 'vitest';
import {
  base64ToBytes,
  baseName,
  decodeText,
  joinPath,
  isSecretName,
  looksBinary,
  parentPath,
} from '@/hooks/files/use-files';

describe('files helpers', () => {
  it('joins and splits container paths', () => {
    expect(joinPath('/', 'sdcard')).toBe('/sdcard');
    expect(joinPath('/sdcard/', 'notes.txt')).toBe('/sdcard/notes.txt');
    expect(parentPath('/sdcard/notes.txt')).toBe('/sdcard');
    expect(parentPath('/sdcard')).toBe('/');
    expect(parentPath('/')).toBe('/');
    expect(baseName('/home/apps/demo/.env')).toBe('.env');
    expect(isSecretName('.env')).toBe(true);
    expect(isSecretName('/home/apps/demo/.env.production')).toBe(true);
    expect(isSecretName('notes.txt')).toBe(false);
  });

  it('decodes base64 bytes and text', () => {
    const bytes = base64ToBytes('aGVsbG8=');
    expect(Array.from(bytes)).toEqual([104, 101, 108, 108, 111]);
    expect(decodeText(bytes)).toBe('hello');
  });

  it('recognises binary content', () => {
    expect(looksBinary(new Uint8Array([0, 1, 2, 3]))).toBe(true);
    expect(looksBinary(new TextEncoder().encode('plain text\n'))).toBe(false);
  });
});
