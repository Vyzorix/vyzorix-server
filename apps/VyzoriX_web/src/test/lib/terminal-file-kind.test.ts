import { describe, expect, it } from 'vitest';
import { extensionOf, isMediaKind, kindForName, mimeForName } from '@/lib/terminal/file-kind';

describe('file kind detection', () => {
  it('classifies media, archives, code, logs and binaries', () => {
    expect(kindForName('photo.PNG')).toBe('image');
    expect(kindForName('clip.mp4')).toBe('video');
    expect(kindForName('track.flac')).toBe('audio');
    expect(kindForName('manual.pdf')).toBe('pdf');
    expect(kindForName('bundle.tar.gz')).toBe('archive');
    expect(kindForName('app.py')).toBe('code');
    expect(kindForName('service.log')).toBe('log');
    expect(kindForName('firmware.bin')).toBe('binary');
    expect(kindForName('notes.txt')).toBe('text');
    expect(kindForName('mystery')).toBe('unknown');
  });

  it('treats directories as directories', () => {
    expect(kindForName('anything', true)).toBe('directory');
  });

  it('maps mime types for the media viewer', () => {
    expect(mimeForName('a.png')).toBe('image/png');
    expect(mimeForName('a.mp4')).toBe('video/mp4');
    expect(mimeForName('a.mp3')).toBe('audio/mpeg');
    expect(mimeForName('a.pdf')).toBe('application/pdf');
    expect(mimeForName('a.bin')).toBe('application/octet-stream');
  });

  it('reports which kinds are media', () => {
    expect(isMediaKind('image')).toBe(true);
    expect(isMediaKind('pdf')).toBe(true);
    expect(isMediaKind('code')).toBe(false);
  });

  it('extracts extensions case-insensitively', () => {
    expect(extensionOf('Archive.TAR.GZ')).toBe('gz');
    expect(extensionOf('no-extension')).toBe('');
  });
});
