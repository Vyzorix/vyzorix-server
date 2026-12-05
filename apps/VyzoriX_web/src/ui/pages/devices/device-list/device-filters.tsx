import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import {
  Combobox,
  Input,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useDebounce } from '@/hooks/_shared/use-debounce';
import { SearchInput } from '@/ui/components/shared/search-input';
import {
  DEVICE_ORDER_OPTIONS,
  DEVICE_SORT_OPTIONS,
  DEVICE_STATUS_OPTIONS,
  type DeviceListSearch,
} from './types';

export interface DeviceFiltersProps {
  search: DeviceListSearch;
  onSearchChange: (next: DeviceListSearch) => void;
}

export function DeviceFilters({ search, onSearchChange }: DeviceFiltersProps) {
  const styles = useStyles2(getStyles);
  const [text, setText] = useState(search.q ?? '');
  const [tagText, setTagText] = useState(search.tag ?? '');
  const debouncedText = useDebounce(text, 300);

  useEffect(() => {
    if ((search.q ?? '') === debouncedText) return;
    onSearchChange({ ...search, q: debouncedText || undefined, page: '1' });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedText]);

  const update = (patch: Partial<DeviceListSearch>) =>
    onSearchChange({ ...search, ...patch, page: patch.page ?? '1' });

  return (
    <div className={styles.filters}>
      <SearchInput
        value={text}
        onChange={setText}
        placeholder="Search by IMEI, name or model"
        aria-label="Search devices"
      />
      <Combobox
        options={DEVICE_STATUS_OPTIONS}
        value={search.status ?? 'all'}
        onChange={(value) => update({ status: value ?? 'all' })}
        aria-label="Status"
      />
      <Input
        value={tagText}
        onChange={(event) => setTagText(event.target.value)}
        onBlur={() => update({ tag: tagText.trim() || undefined })}
        onKeyDown={(event) => {
          if (event.key === 'Enter') update({ tag: tagText.trim() || undefined });
        }}
        placeholder="Filter by tag"
        aria-label="Tag"
      />
      <Combobox
        options={DEVICE_SORT_OPTIONS}
        value={search.sort ?? 'last_seen'}
        onChange={(value) => update({ sort: value ?? 'last_seen' })}
        aria-label="Sort by"
      />
      <Combobox
        options={DEVICE_ORDER_OPTIONS}
        value={search.order ?? 'desc'}
        onChange={(value) => update({ order: value ?? 'desc' })}
        aria-label="Sort order"
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  filters: css({
    display: 'flex',
    flexWrap: 'wrap',
    gap: theme.spacing(1),
    alignItems: 'center',
    marginBottom: theme.spacing(2),
    '& > *': { minWidth: 140 },
  }),
});
