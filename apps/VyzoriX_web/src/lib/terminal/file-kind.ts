import { languageForPath } from '@/ui/components/shared/code-block';

export type FileKind =
  | 'directory'
  | 'image'
  | 'video'
  | 'audio'
  | 'pdf'
  | 'archive'
  | 'code'
  | 'log'
  | 'text'
  | 'binary'
  | 'unknown';

const IMAGE = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'svg', 'ico', 'avif', 'heic', 'heif', 'tif', 'tiff']);
const VIDEO = new Set(['mp4', 'm4v', 'mkv', 'webm', 'mov', 'avi', 'mpg', 'mpeg', '3gp', 'ogv']);
const AUDIO = new Set(['mp3', 'wav', 'flac', 'ogg', 'oga', 'm4a', 'aac', 'opus', 'wma', 'aiff']);
const ARCHIVE = new Set(['zip', 'tar', 'gz', 'tgz', 'bz2', 'xz', '7z', 'rar']);
const LOG = new Set(['log', 'out', 'err', 'trace', 'journal']);
const TEXT = new Set(['txt', 'text', 'md', 'mdx', 'rst', 'csv', 'tsv', 'ini', 'cfg', 'conf', 'env', 'properties', 'yml', 'yaml']);
const BINARY = new Set([
  'bin', 'exe', 'dll', 'so', 'dylib', 'img', 'iso', 'o', 'a', 'lib', 'wasm', 'class', 'dex', 'elf',
  'msi', 'dmg', 'vmdk', 'qcow2', 'ova', 'ovf', 'dat', 'db', 'sqlite', 'sqlite3', 'mdb', 'pdb', 'pak',
  'jar', 'apk', 'deb', 'rpm', 'zst',
]);

const MIME: Record<string, string> = {
  png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', webp: 'image/webp',
  bmp: 'image/bmp', svg: 'image/svg+xml', ico: 'image/x-icon', avif: 'image/avif', heic: 'image/heic',
  tif: 'image/tiff', tiff: 'image/tiff',
  mp4: 'video/mp4', m4v: 'video/mp4', webm: 'video/webm', ogv: 'video/ogg', mov: 'video/quicktime',
  mkv: 'video/x-matroska', avi: 'video/x-msvideo', '3gp': 'video/3gpp', mpg: 'video/mpeg', mpeg: 'video/mpeg',
  mp3: 'audio/mpeg', wav: 'audio/wav', ogg: 'audio/ogg', oga: 'audio/ogg', flac: 'audio/flac',
  m4a: 'audio/mp4', aac: 'audio/aac', opus: 'audio/opus', wma: 'audio/x-ms-wma', aiff: 'audio/aiff',
  pdf: 'application/pdf',
};

export function extensionOf(name: string): string {
  const lower = name.toLowerCase();
  const dot = lower.lastIndexOf('.');
  return dot > 0 ? lower.slice(dot + 1) : '';
}

export function mimeForName(name: string): string {
  return MIME[extensionOf(name)] ?? 'application/octet-stream';
}

export function kindForName(name: string, isDirectory = false): FileKind {
  if (isDirectory) return 'directory';

  const ext = extensionOf(name);
  if (IMAGE.has(ext)) return 'image';
  if (VIDEO.has(ext)) return 'video';
  if (AUDIO.has(ext)) return 'audio';
  if (ext === 'pdf') return 'pdf';
  if (ARCHIVE.has(ext)) return 'archive';
  if (LOG.has(ext)) return 'log';
  if (BINARY.has(ext)) return 'binary';
  if (TEXT.has(ext)) return 'text';
  if (languageForPath(name) !== 'text') return 'code';

  return 'unknown';
}

export function isMediaKind(kind: FileKind): boolean {
  return kind === 'image' || kind === 'video' || kind === 'audio' || kind === 'pdf';
}
