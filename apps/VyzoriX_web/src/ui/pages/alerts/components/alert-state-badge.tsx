import { Tag } from '@vyzorix/ui';
import { alertStateColor, alertStateLabel } from '../format';

export function AlertStateBadge({ state }: { state?: string }) {
  return <Tag name={alertStateLabel(state)} colorIndex={alertStateColor(state)} />;
}
