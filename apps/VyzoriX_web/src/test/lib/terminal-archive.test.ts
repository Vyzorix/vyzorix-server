import { describe, expect, it } from 'vitest';
import {
  archiveBaseName,
  archiveKindForName,
  normalizeArchivePath,
  readArchive,
} from '@/lib/terminal/archive';

const encoder = new TextEncoder();

function makeZip(files: { name: string; data: Uint8Array }[]): Uint8Array {
  const locals: Uint8Array[] = [];
  const centrals: Uint8Array[] = [];
  let offset = 0;

  for (const file of files) {
    const name = encoder.encode(file.name);

    const local = new Uint8Array(30 + name.length + file.data.length);
    const localView = new DataView(local.buffer);
    localView.setUint32(0, 0x04034b50, true);
    localView.setUint16(4, 20, true);
    localView.setUint16(8, 0, true);
    localView.setUint32(18, file.data.length, true);
    localView.setUint32(22, file.data.length, true);
    localView.setUint16(26, name.length, true);
    local.set(name, 30);
    local.set(file.data, 30 + name.length);
    locals.push(local);

    const central = new Uint8Array(46 + name.length);
    const centralView = new DataView(central.buffer);
    centralView.setUint32(0, 0x02014b50, true);
    centralView.setUint16(4, 20, true);
    centralView.setUint16(6, 20, true);
    centralView.setUint32(20, file.data.length, true);
    centralView.setUint32(24, file.data.length, true);
    centralView.setUint16(28, name.length, true);
    centralView.setUint32(42, offset, true);
    central.set(name, 46);
    centrals.push(central);

    offset += local.length;
  }

  const centralSize = centrals.reduce((sum, part) => sum + part.length, 0);
  const eocd = new Uint8Array(22);
  const eocdView = new DataView(eocd.buffer);
  eocdView.setUint32(0, 0x06054b50, true);
  eocdView.setUint16(8, files.length, true);
  eocdView.setUint16(10, files.length, true);
  eocdView.setUint32(12, centralSize, true);
  eocdView.setUint32(16, offset, true);

  const out = new Uint8Array(offset + centralSize + 22);
  let pointer = 0;
  for (const part of [...locals, ...centrals]) {
    out.set(part, pointer);
    pointer += part.length;
  }
  out.set(eocd, pointer);
  return out;
}

function tarHeader(name: string, size: number, type = '0'): Uint8Array {
  const header = new Uint8Array(512);
  header.set(encoder.encode(name).subarray(0, 100), 0);
  header.set(encoder.encode('0000644\0'), 100);
  header.set(encoder.encode('0000000\0'), 108);
  header.set(encoder.encode('0000000\0'), 116);
  header.set(encoder.encode(`${size.toString(8).padStart(11, '0')}\0`), 124);
  header.set(encoder.encode('00000000000\0'), 136);
  header.set(encoder.encode(type), 156);
  header.set(encoder.encode('ustar\0'), 257);
  header.set(encoder.encode('00'), 263);
  return header;
}

function makeTar(files: { name: string; data: Uint8Array }[]): Uint8Array {
  const parts: Uint8Array[] = [];
  for (const file of files) {
    parts.push(tarHeader(file.name, file.data.length));
    const padded = new Uint8Array(Math.ceil(file.data.length / 512) * 512);
    padded.set(file.data);
    parts.push(padded);
  }
  parts.push(new Uint8Array(1024));
  const total = parts.reduce((sum, part) => sum + part.length, 0);
  const out = new Uint8Array(total);
  let pointer = 0;
  for (const part of parts) {
    out.set(part, pointer);
    pointer += part.length;
  }
  return out;
}

async function gzip(data: Uint8Array): Promise<Uint8Array> {
  const source = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(data);
      controller.close();
    },
  });
  const transform = new CompressionStream('gzip') as unknown as TransformStream<Uint8Array, Uint8Array>;
  const stream = source.pipeThrough(transform);
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

describe('archive detection', () => {
  it('detects the supported archive types', () => {
    expect(archiveKindForName('a.zip')).toBe('zip');
    expect(archiveKindForName('a.tar')).toBe('tar');
    expect(archiveKindForName('a.tar.gz')).toBe('tar.gz');
    expect(archiveKindForName('a.tgz')).toBe('tar.gz');
    expect(archiveKindForName('a.gz')).toBe('gz');
    expect(archiveKindForName('a.7z')).toBeNull();
  });

  it('strips the archive suffix for the default folder', () => {
    expect(archiveBaseName('logs.tar.gz')).toBe('logs');
    expect(archiveBaseName('photos.zip')).toBe('photos');
  });

  it('rejects traversal and absolute paths', () => {
    expect(normalizeArchivePath('../../etc/passwd')).toBeNull();
    expect(normalizeArchivePath('/etc/passwd')).toBe('etc/passwd');
    expect(normalizeArchivePath('a/./b//c')).toBe('a/b/c');
  });
});

describe('readArchive', () => {
  it('reads a zip archive', async () => {
    const zip = makeZip([{ name: 'notes.txt', data: encoder.encode('hello') }]);
    const contents = await readArchive('notes.zip', zip);

    expect(contents.kind).toBe('zip');
    expect(contents.entries).toHaveLength(1);
    const entry = contents.entries[0]!;
    expect(entry.path).toBe('notes.txt');
    expect(new TextDecoder().decode(entry.data)).toBe('hello');
  });

  it('reads a tar archive', async () => {
    const tar = makeTar([{ name: 'folder/notes.txt', data: encoder.encode('hello tar') }]);
    const contents = await readArchive('notes.tar', tar);

    expect(contents.kind).toBe('tar');
    const entry = contents.entries[0]!;
    expect(entry.path).toBe('folder/notes.txt');
    expect(new TextDecoder().decode(entry.data)).toBe('hello tar');
  });

  it('reads a tar.gz archive', async () => {
    const tar = makeTar([{ name: 'a.txt', data: encoder.encode('compressed') }]);
    const contents = await readArchive('a.tar.gz', await gzip(tar));

    expect(contents.kind).toBe('tar.gz');
    expect(new TextDecoder().decode(contents.entries[0]!.data)).toBe('compressed');
  });

  it('reads a single gzip file', async () => {
    const contents = await readArchive('access.log.gz', await gzip(encoder.encode('log line')));

    expect(contents.kind).toBe('gz');
    const entry = contents.entries[0]!;
    expect(entry.path).toBe('access.log');
    expect(new TextDecoder().decode(entry.data)).toBe('log line');
  });
});
