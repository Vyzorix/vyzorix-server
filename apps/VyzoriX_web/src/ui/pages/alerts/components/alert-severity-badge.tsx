import { Tag } from '@vyzorix/ui';
import { severityColor, severityLabel } from '../format';

export function AlertSeverityBadge({ severity }: { severity?: string }) {
  return <Tag name={severityLabel(severity)} colorIndex={severityColor(severity)} />;
}
