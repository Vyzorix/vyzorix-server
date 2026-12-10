import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

export type LegalKind = 'terms' | 'privacy' | 'cookies' | 'security';

export interface LegalDocument {
  kind: LegalKind;
  version: string;
  title: string;
  body_md: string;
  body_html?: string;
  effective_at: number;
  updated_at: number;

  published_at?: number;

  accepted_accounts?: number;

  total_accounts?: number;

  scheduled?: boolean;
}

export interface LegalInstanceAdmin {
  name: string;
  contact_email: string;
  jurisdiction: string;
  dpa_link?: string;
  updated_at?: number;
}

export interface LegalDocumentList {
  documents: LegalDocument[];

  history?: LegalDocument[];

  instance_admin?: LegalInstanceAdmin;
}

export type LegalInstanceAdminInput = Omit<LegalInstanceAdmin, 'updated_at'>;

const PENDING_KEY = ['legal', 'pending'] as const;
const ADMIN_KEY = ['legal', 'admin'] as const;
const PUBLIC_KEY = ['legal', 'public'] as const;

export function usePendingConsents(enabled: boolean) {
  return useQuery({
    queryKey: PENDING_KEY,
    queryFn: () =>
      customAxios<LegalDocumentList>({
        url: '/auth/me/consents',
        method: 'GET',
      }),
    enabled,
    staleTime: 0,
    refetchOnMount: 'always',
    refetchOnReconnect: true,
  });
}

export function useAcceptConsent() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (input: { kind: LegalKind; version: string }) =>
      customAxios<{ message: string }>({
        url: '/auth/me/consents',
        method: 'POST',
        data: input,
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: PENDING_KEY }),
  });
}

export function usePublicLegalDocuments() {
  return useQuery({
    queryKey: PUBLIC_KEY,
    queryFn: () =>
      customAxios<LegalDocumentList>({
        url: '/legal',
        method: 'GET',
      }),
    staleTime: 0,
    refetchOnMount: 'always',
  });
}

export function useAdminLegalDocuments(enabled: boolean) {
  return useQuery({
    queryKey: ADMIN_KEY,
    queryFn: () =>
      customAxios<LegalDocumentList>({
        url: '/instance/legal',
        method: 'GET',
      }),
    enabled,
    staleTime: 0,
    refetchOnMount: 'always',
    refetchOnReconnect: true,
  });
}

export interface PublishLegalDocumentInput {
  kind: LegalKind;
  version: string;
  title: string;
  body_md?: string;
  body_html?: string;

  effective_at?: number;
}

export function useUpdateLegalInstanceAdmin() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (input: LegalInstanceAdminInput) =>
      customAxios<LegalInstanceAdmin | null>({
        url: '/instance/legal-admin',
        method: 'PUT',
        data: input,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ADMIN_KEY });
      void queryClient.invalidateQueries({ queryKey: PENDING_KEY });
      void queryClient.invalidateQueries({ queryKey: PUBLIC_KEY });
    },
  });
}

export function usePublishLegalDocument() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ kind, ...body }: PublishLegalDocumentInput) =>
      customAxios<LegalDocument>({
        url: `/instance/legal/${encodeURIComponent(kind)}`,
        method: 'PUT',
        data: body,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ADMIN_KEY });
      void queryClient.invalidateQueries({ queryKey: PENDING_KEY });
      void queryClient.invalidateQueries({ queryKey: PUBLIC_KEY });
    },
  });
}
