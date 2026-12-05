import { Tag } from '@vyzorix/ui';
import { pushStatusColor, versionStatusColor } from '../format';

export function PushStatusBadge({ status }: { status?: string }) {
  return <Tag name={(status ?? 'unknown').replaceAll('_', ' ')} colorIndex={pushStatusColor(status)} />;
}

export function VersionStatusBadge({ status }: { status?: string }) {
  return <Tag name={status ?? 'unknown'} colorIndex={versionStatusColor(status)} />;
}
