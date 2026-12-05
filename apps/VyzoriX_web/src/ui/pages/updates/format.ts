export function formatBytes(bytes?: number): string {
  if (bytes === undefined || bytes <= 0) return '—';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function releaseTypeLabel(type?: string): string {
  switch (type) {
    case 'major':
      return 'Major';
    case 'minor':
      return 'Minor';
    case 'patch':
      return 'Patch';
    default:
      return type ?? '—';
  }
}

export function pushStatusColor(status?: string): number {
  switch (status) {
    case 'completed':
      return 1;
    case 'in_progress':
    case 'pending':
      return 2;
    case 'failed':
      return 3;
    case 'cancelled':
      return 4;
    default:
      return 0;
  }
}

export function versionStatusColor(status?: string): number {
  switch (status) {
    case 'latest':
      return 1;
    case 'previous':
      return 4;
    default:
      return 0;
  }
}

export const VERSION_STATUS_OPTIONS = [
  { value: 'all', label: 'All versions' },
  { value: 'latest', label: 'Latest' },
  { value: 'previous', label: 'Previous' },
];

export const PUSH_STATUS_OPTIONS = [
  { value: 'all', label: 'All pushes' },
  { value: 'pending', label: 'Pending' },
  { value: 'in_progress', label: 'In progress' },
  { value: 'completed', label: 'Completed' },
  { value: 'failed', label: 'Failed' },
  { value: 'cancelled', label: 'Cancelled' },
];

export const INSTALL_TYPE_OPTIONS = [
  { value: 'immediate', label: 'Immediate' },
  { value: 'scheduled', label: 'Scheduled' },
];
