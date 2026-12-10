export type ArchiveKind = 'zip' | 'tar' | 'tar.gz' | 'gz';

export interface ArchiveEntry {
  path: string;
  isDir: boolean;
  size: number;
  data?: Uint8Array;
}

export interface ArchiveContents {
  kind: ArchiveKind;
  entries: ArchiveEntry[];
  totalBytes: number;
}

export function archiveKindForName(name: string): ArchiveKind | null {
  const lower = name.toLowerCase();
  if (lower.endsWith('.tar.gz') || lower.endsWith('.tgz')) return 'tar.gz';
  if (lower.endsWith('.tar')) return 'tar';
  if (lower.endsWith('.zip')) return 'zip';
  if (lower.endsWith('.gz')) return 'gz';
  return null;
}

export function archiveBaseName(name: string): string {
  return name
    .replace(/\.tar\.gz$/i, '')
    .replace(/\.(tgz|tar|zip|gz)$/i, '')
    .trim();
}

export function normalizeArchivePath(raw: string): string | null {
  const cleaned = raw.replace(/\\/g, '/').replace(/^\/+/, '');
  const parts: string[] = [];
  for (const part of cleaned.split('/')) {
    if (part === '' || part === '.') continue;
    if (part === '..') return null;
    parts.push(part);
  }
  return parts.length > 0 ? parts.join('/') : null;
}

async function inflate(bytes: Uint8Array, format: CompressionFormat): Promise<Uint8Array> {
  if (typeof DecompressionStream === 'undefined') {
    throw new Error('this browser cannot decompress archives');
  }
  const source = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(bytes);
      controller.close();
    },
  });
  const transform = new DecompressionStream(format) as unknown as TransformStream<Uint8Array, Uint8Array>;
  const stream = source.pipeThrough(transform);
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

function readCString(bytes: Uint8Array, offset: number, length: number): string {
  let end = offset;
  const limit = Math.min(offset + length, bytes.length);
  while (end < limit && bytes[end] !== 0) end += 1;
  return new TextDecoder('utf-8', { fatal: false }).decode(bytes.subarray(offset, end));
}

function u16(view: DataView, offset: number): number {
  return view.getUint16(offset, true);
}

function u32(view: DataView, offset: number): number {
  return view.getUint32(offset, true);
}

async function parseZip(bytes: Uint8Array): Promise<ArchiveEntry[]> {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const min = Math.max(0, bytes.length - 22 - 0xffff);

  let eocd = -1;
  for (let index = bytes.length - 22; index >= min; index -= 1) {
    if (u32(view, index) === 0x06054b50) {
      eocd = index;
      break;
    }
  }
  if (eocd < 0) throw new Error('this is not a zip archive');

  const count = u16(view, eocd + 10);
  const directoryOffset = u32(view, eocd + 16);
  const entries: ArchiveEntry[] = [];
  let pointer = directoryOffset;

  for (let index = 0; index < count; index += 1) {
    if (u32(view, pointer) !== 0x02014b50) throw new Error('the zip central directory is corrupt');

    const flags = u16(view, pointer + 8);
    const method = u16(view, pointer + 10);
    const compressedSize = u32(view, pointer + 20);
    const uncompressedSize = u32(view, pointer + 24);
    const nameLength = u16(view, pointer + 28);
    const extraLength = u16(view, pointer + 30);
    const commentLength = u16(view, pointer + 32);
    const externalAttributes = u32(view, pointer + 38);
    const localOffset = u32(view, pointer + 42);
    const rawName = new TextDecoder('utf-8', { fatal: false }).decode(
      bytes.subarray(pointer + 46, pointer + 46 + nameLength),
    );

    pointer += 46 + nameLength + extraLength + commentLength;

    if ((flags & 0x1) !== 0) throw new Error('encrypted zip entries are not supported');

    const safe = normalizeArchivePath(rawName);
    if (!safe) continue;

    const isDir = rawName.endsWith('/') || (externalAttributes & 0x10) !== 0;
    if (isDir) {
      entries.push({ path: safe, isDir: true, size: 0 });
      continue;
    }

    if (compressedSize === 0xffffffff || uncompressedSize === 0xffffffff || localOffset === 0xffffffff) {
      throw new Error('zip64 archives are not supported');
    }

    if (u32(view, localOffset) !== 0x04034b50) throw new Error('a zip entry header is corrupt');
    const localNameLength = u16(view, localOffset + 26);
    const localExtraLength = u16(view, localOffset + 28);
    const dataStart = localOffset + 30 + localNameLength + localExtraLength;
    const raw = bytes.subarray(dataStart, dataStart + compressedSize);

    let data: Uint8Array;
    if (method === 0) data = raw.slice();
    else if (method === 8) data = await inflate(raw, 'deflate-raw');
    else throw new Error(`zip compression method ${method} is not supported`);

    entries.push({ path: safe, isDir: false, size: uncompressedSize || data.length, data });
  }

  return entries;
}

function parseTar(bytes: Uint8Array): ArchiveEntry[] {
  const entries: ArchiveEntry[] = [];
  let offset = 0;
  let pendingName: string | null = null;

  while (offset + 512 <= bytes.length) {
    const header = bytes.subarray(offset, offset + 512);
    if (header.every((byte) => byte === 0)) break;

    const name = readCString(header, 0, 100);
    const sizeField = readCString(header, 124, 12).trim();
    const size = sizeField ? Number.parseInt(sizeField, 8) || 0 : 0;
    const type = String.fromCharCode(header[156] || 0x30);
    const prefix = readCString(header, 345, 155);
    const full = pendingName ?? (prefix ? `${prefix}/${name}` : name);

    const dataStart = offset + 512;
    const dataEnd = dataStart + size;
    const padded = Math.ceil(size / 512) * 512;

    if (type === 'L') {
      pendingName = readCString(bytes, dataStart, size);
      offset = dataStart + padded;
      continue;
    }
    if (type === 'x' || type === 'g' || type === 'K') {
      offset = dataStart + padded;
      continue;
    }

    pendingName = null;
    const safe = normalizeArchivePath(full);
    const isDir = type === '5' || full.endsWith('/');

    if (safe) {
      if (isDir) {
        entries.push({ path: safe, isDir: true, size: 0 });
      } else if (type === '0' || type === '\0' || type === '7') {
        entries.push({ path: safe, isDir: false, size, data: bytes.slice(dataStart, Math.min(dataEnd, bytes.length)) });
      }
    }

    offset = dataStart + padded;
  }

  return entries;
}

export async function readArchive(name: string, bytes: Uint8Array): Promise<ArchiveContents> {
  const kind = archiveKindForName(name);
  if (!kind) throw new Error('this file is not a supported archive');

  let entries: ArchiveEntry[];
  if (kind === 'zip') {
    entries = await parseZip(bytes);
  } else if (kind === 'tar') {
    entries = parseTar(bytes);
  } else if (kind === 'tar.gz') {
    entries = parseTar(await inflate(bytes, 'gzip'));
  } else {
    const data = await inflate(bytes, 'gzip');
    entries = [{ path: archiveBaseName(name) || 'extracted', isDir: false, size: data.length, data }];
  }

  const totalBytes = entries.reduce((sum, entry) => sum + (entry.isDir ? 0 : entry.size), 0);
  return { kind, entries, totalBytes };
}
