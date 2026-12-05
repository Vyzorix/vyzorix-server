export interface DeviceListSearch {
  q?: string;
  status?: string;
  tag?: string;
  sort?: string;
  order?: string;
  page?: string;
}

export interface DeviceListPageProps {
  search: DeviceListSearch;
  onSearchChange: (next: DeviceListSearch) => void;
}

export const DEVICE_PAGE_SIZE = 20;

export const DEVICE_STATUS_OPTIONS = [
  { value: 'all', label: 'All statuses' },
  { value: 'online', label: 'Online' },
  { value: 'offline', label: 'Offline' },
  { value: 'pending', label: 'Pending' },
];

export const DEVICE_SORT_OPTIONS = [
  { value: 'last_seen', label: 'Last seen' },
  { value: 'name', label: 'Name' },
  { value: 'status', label: 'Status' },
  { value: 'registered_at', label: 'Registered' },
];

export const DEVICE_ORDER_OPTIONS = [
  { value: 'desc', label: 'Descending' },
  { value: 'asc', label: 'Ascending' },
];
