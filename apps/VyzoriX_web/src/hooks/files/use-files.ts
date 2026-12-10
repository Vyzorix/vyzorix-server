import type {
  FsEntry as WireFsEntry,
  FsList as WireFsList,
  FsRead as WireFsRead,
  FsStat as WireFsStat,
} from '@vyzorix/api-client/generated/schemas';
import {
  deleteDashboardDeviceImeiFs,
  getDashboardDeviceImeiFs,
  getDashboardDeviceImeiFsRead,
  getDashboardDeviceImeiFsReadSecret,
  getDashboardDeviceImeiFsStat,
  getPutDashboardDeviceImeiFsWriteUrl,
  postDashboardDeviceImeiFsCopy,
  postDashboardDeviceImeiFsMkdir,
  postDashboardDeviceImeiFsRename,
} from '@/generated-rq/files/files';
import { sealedFetch } from '@/lib/api/channel';
import { getLocalGrant, localFetch, localFsPath, localRequest } from '@/lib/terminal/local-mode';

export interface FsEntry {
  name: string;
  type: string;
  size: number;
  mode: string;
  mtime: number;
  secret: boolean;
}

export interface FsList {
  path: string;
  truncated: boolean;
  entries: FsEntry[];
}

export interface FsRead {
  data: string;
  eof: boolean;
  size: number;
  secret: boolean;
}

export interface FsWriteResult {
  written: number;
  size: number;
  mtime: number;
}

const API_BASE = (import.meta.env.VITE_API_URL as string | undefined) ?? '/api';
const CHUNK = 256 * 1024;

function apiUrl(path: string): string {
  return `${API_BASE}/v1${path}`;
}

function normalizeEntry(entry: WireFsEntry): FsEntry {
  return {
    name: entry.name ?? '',
    type: entry.type ?? 'file',
    size: entry.size ?? 0,
    mode: entry.mode ?? '',
    mtime: entry.mtime ?? 0,
    secret: entry.secret ?? false,
  };
}

function normalizeList(list: WireFsList, fallback: string): FsList {
  return {
    path: list.path ?? fallback,
    truncated: list.truncated ?? false,
    entries: (list.entries ?? []).map(normalizeEntry).filter((entry) => entry.name !== ''),
  };
}

function normalizeStat(stat: WireFsStat): FsEntry {
  return {
    name: stat.name ?? '',
    type: stat.type ?? 'file',
    size: stat.size ?? 0,
    mode: stat.mode ?? '',
    mtime: stat.mtime ?? 0,
    secret: stat.secret ?? false,
  };
}

function normalizeRead(read: WireFsRead): FsRead {
  return {
    data: read.data ?? '',
    eof: read.eof ?? false,
    size: read.size ?? 0,
    secret: read.secret ?? false,
  };
}

export function joinPath(directory: string, name: string): string {
  if (directory === '/') return `/${name}`;
  return `${directory.replace(/\/$/, '')}/${name}`;
}

export function parentPath(path: string): string {
  if (path === '/' || path === '') return '/';
  const index = path.lastIndexOf('/');

  return index <= 0 ? '/' : path.slice(0, index);
}

export function isSecretName(name: string): boolean {
  const base = baseName(name);

  return base === '.env' || base.startsWith('.env.');
}

export function baseName(path: string): string {
  const index = path.lastIndexOf('/');

  return index < 0 ? path : path.slice(index + 1);
}

export async function listDirectory(deviceId: string, path: string): Promise<FsList> {
  if (getLocalGrant()) {
    const params = new URLSearchParams({ path });

    return normalizeList(await localRequest<WireFsList>(localFsPath(deviceId, '', params)), path);
  }

  return normalizeList(await getDashboardDeviceImeiFs(deviceId, { path }), path);
}

export async function statPath(deviceId: string, path: string): Promise<FsEntry> {
  if (getLocalGrant()) {
    const params = new URLSearchParams({ path });

    return normalizeStat(await localRequest<WireFsStat>(localFsPath(deviceId, '/stat', params)));
  }

  return normalizeStat(await getDashboardDeviceImeiFsStat(deviceId, { path }));
}

export async function readFile(
  deviceId: string,
  path: string,
  offset = 0,
  length = CHUNK,
  secret = false,
): Promise<FsRead> {
  if (getLocalGrant()) {
    const query = new URLSearchParams({
      path,
      offset: String(offset),
      length: String(length),
    });
    const result = await localRequest<WireFsRead>(
      localFsPath(deviceId, secret ? '/read-secret' : '/read', query),
    );

    return normalizeRead(result);
  }

  const params = { path, offset, length };
  const result = secret
    ? await getDashboardDeviceImeiFsReadSecret(deviceId, params)
    : await getDashboardDeviceImeiFsRead(deviceId, params);

  return normalizeRead(result);
}

export function base64ToBytes(value: string): Uint8Array {
  const binary = atob(value);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);

  return bytes;
}

export async function readBytes(
  deviceId: string,
  path: string,
  maxBytes = Number.POSITIVE_INFINITY,
  secret = false,
): Promise<{ bytes: Uint8Array; truncated: boolean; size: number }> {
  const parts: Uint8Array[] = [];
  let offset = 0;
  let size = 0;

  for (;;) {
    const remaining = maxBytes - offset;
    if (remaining <= 0) {
      return { bytes: concatBytes(parts, offset), truncated: true, size: Math.max(size, offset) };
    }

    const chunk = await readFile(deviceId, path, offset, Math.min(CHUNK, remaining), secret);
    const bytes = base64ToBytes(chunk.data);
    size = chunk.size ?? Math.max(size, offset + bytes.length);
    if (bytes.length === 0) break;

    parts.push(bytes);
    offset += bytes.length;
    if (chunk.eof) break;
  }

  return { bytes: concatBytes(parts, offset), truncated: offset < size, size: Math.max(size, offset) };
}

export interface ProgressOptions {
  onProgress?: (loaded: number, total: number) => void;
  secret?: boolean;
}

export async function downloadFile(
  deviceId: string,
  path: string,
  options: ProgressOptions = {},
): Promise<Blob> {
  const parts: BlobPart[] = [];
  let offset = 0;
  let total = 0;

  for (;;) {
    const chunk = await readFile(deviceId, path, offset, CHUNK, options.secret);
    const bytes = base64ToBytes(chunk.data);
    if (bytes.length > 0) parts.push(bytes.buffer as ArrayBuffer);
    offset += bytes.length;
    total = chunk.size || total;
    options.onProgress?.(offset, total || offset);
    if (chunk.eof || bytes.length === 0) break;
  }

  return new Blob(parts);
}

async function writeChunk(
  deviceId: string,
  path: string,
  body: Blob,
  offset: number,
  truncate: boolean,
  confirm: boolean,
  expectedMtime = -1,
  expectedSize = -1,
): Promise<FsWriteResult> {
  const local = Boolean(getLocalGrant());
  const params = {
    path,
    offset,
    truncate,
    append: false,
    confirm,
    expectedMtime,
    expectedSize,
  };
  const url = local
    ? localFsPath(deviceId, '/write', new URLSearchParams(Object.entries(params).map(([key, value]) => [key, String(value)])))
    : getPutDashboardDeviceImeiFsWriteUrl(deviceId, params);

  const response = local
    ? await localFetch(url, { method: 'PUT', body })
    : await sealedFetch(apiUrl(url), { method: 'PUT', credentials: 'include', body });
  if (!response.ok) throw new Error(await responseError(response));

  return (await response.json()) as FsWriteResult;
}

export interface UploadOptions extends ProgressOptions {
  expectedMtime?: number;
  expectedSize?: number;
}

export async function uploadFile(
  deviceId: string,
  path: string,
  file: File,
  options: UploadOptions = {},
): Promise<void> {
  if (file.size === 0) {
    await writeChunk(
      deviceId,
      path,
      new Blob([]),
      0,
      true,
      options.secret ?? false,
      options.expectedMtime,
      options.expectedSize,
    );

    return;
  }

  const temp = joinPath(parentPath(path), `.${baseName(path)}.vyzorix-upload-${Date.now()}`);
  let offset = 0;
  try {
    while (offset < file.size) {
      const slice = file.slice(offset, Math.min(offset + CHUNK, file.size));
      await writeChunk(deviceId, temp, slice, offset, offset === 0, options.secret ?? false);
      offset += slice.size;
      options.onProgress?.(offset, file.size);
    }

    await renamePath(deviceId, temp, path, {
      expectedMtime: options.expectedMtime,
      expectedSize: options.expectedSize,
      confirm: options.secret ?? false,
    });
  } catch (error) {
    await removePath(deviceId, temp, false).catch(() => undefined);
    throw error;
  }
}

export async function makeDirectory(deviceId: string, path: string): Promise<void> {
  if (getLocalGrant()) {
    await localRequest(localFsPath(deviceId, '/mkdir'), {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ path, recursive: true }),
    });

    return;
  }

  await postDashboardDeviceImeiFsMkdir(deviceId, { path, recursive: true });
}

export async function removePath(deviceId: string, path: string, recursive: boolean): Promise<void> {
  if (getLocalGrant()) {
    const params = new URLSearchParams({ path, recursive: String(recursive) });
    await localRequest(localFsPath(deviceId, '', params), { method: 'DELETE' });

    return;
  }

  await deleteDashboardDeviceImeiFs(deviceId, { path, recursive });
}

export interface RenameOptions {
  expectedMtime?: number;
  expectedSize?: number;
  confirm?: boolean;
}

export async function renamePath(
  deviceId: string,
  from: string,
  to: string,
  options: RenameOptions = {},
): Promise<void> {
  const body = {
    from,
    to,
    expectedMtime: options.expectedMtime,
    expectedSize: options.expectedSize,
    confirm: options.confirm ?? false,
  };
  if (getLocalGrant()) {
    await localRequest(localFsPath(deviceId, '/rename'), {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    });

    return;
  }

  await postDashboardDeviceImeiFsRename(deviceId, body);
}

export async function copyPath(
  deviceId: string,
  from: string,
  to: string,
  overwrite = false,
  confirm = false,
): Promise<void> {
  const body = { from, to, overwrite, confirm };
  if (getLocalGrant()) {
    await localRequest(localFsPath(deviceId, '/copy'), {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    });

    return;
  }

  await postDashboardDeviceImeiFsCopy(deviceId, body);
}

interface SaveFileHandle {
  createWritable: () => Promise<{ write: (data: Uint8Array) => Promise<void>; close: () => Promise<void> }>;
}

interface SaveFileWindow extends Window {
  showSaveFilePicker?: (options?: { suggestedName?: string }) => Promise<SaveFileHandle>;
}

export async function saveFile(
  deviceId: string,
  path: string,
  name: string,
  options: ProgressOptions = {},
): Promise<boolean> {
  const picker = (window as SaveFileWindow).showSaveFilePicker;
  if (!picker) return false;

  const handle = await picker({ suggestedName: name });
  const writable = await handle.createWritable();
  try {
    let offset = 0;
    for (;;) {
      const chunk = await readFile(deviceId, path, offset, CHUNK, options.secret);
      const bytes = base64ToBytes(chunk.data);
      if (bytes.length > 0) await writable.write(bytes);
      offset += bytes.length;
      options.onProgress?.(offset, chunk.size || offset);
      if (chunk.eof || bytes.length === 0) break;
    }
  } finally {
    await writable.close();
  }

  return true;
}

export function looksBinary(bytes: Uint8Array): boolean {
  const sample = Math.min(bytes.length, 8192);
  if (sample === 0) return false;

  let control = 0;
  for (let index = 0; index < sample; index += 1) {
    const byte = bytes[index] ?? 0;
    if (byte === 0) return true;
    if (byte < 7 || (byte > 13 && byte < 32)) control += 1;
  }
  return control / sample > 0.05;
}

export function decodeText(bytes: Uint8Array): string {
  return new TextDecoder('utf-8', { fatal: false }).decode(bytes).replaceAll('\u0000', '');
}

function concatBytes(parts: Uint8Array[], total: number): Uint8Array {
  const out = new Uint8Array(total);
  let offset = 0;
  for (const part of parts) {
    out.set(part, offset);
    offset += part.length;
  }
  return out;
}

async function responseError(response: Response): Promise<string> {
  const fallback = `request failed (${response.status})`;
  try {
    const body = (await response.json()) as { error?: string | { message?: string } };
    if (typeof body.error === 'string') return body.error;
    if (body.error?.message) return body.error.message;
  } catch {
    return fallback;
  }

  return fallback;
}
