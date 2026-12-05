import { describe, it, expect, beforeEach } from "vitest";
import { act } from "@testing-library/react";
import { QueryClient } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { renderHookWithQueryClient } from "../helpers/render-hook";
import { setupIntegrationTest } from "../helpers/integration-test-setup";
import { useAuthStore } from "@/stores/auth-store";
import {
  useCreateOrganization,
  useDeleteOrganization,
  useOrgLifecycleChange,
} from "@/hooks/organization";
import { getGetOrganizationsIdQueryKey } from "@/generated-rq/organizations/organization-management";

const { server } = setupIntegrationTest();

function detailKey(id: string) {
  return getGetOrganizationsIdQueryKey(id);
}

function queryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false, staleTime: 0 },
      mutations: { retry: false },
    },
  });
}

beforeEach(() => {
  useAuthStore.getState().setOrganization("org-1");
});

describe("organisation cache invalidation", () => {
  it("writes the paused organisation into the detail cache on pause", async () => {
    server.use(
      http.post(/\/organizations\/org-1\/pause$/, () =>
        HttpResponse.json({
          id: "org-1",
          name: "Acme",
          lifecycle: "inactive",
          is_active: false,
        }),
      ),
    );

    const client = queryClient();
    client.setQueryData(detailKey("org-1"), {
      id: "org-1",
      name: "Acme",
      lifecycle: "active",
      is_active: true,
    });

    const { result } = renderHookWithQueryClient(() => useOrgLifecycleChange(), {
      queryClient: client,
    });

    await act(async () => {
      await result.current.setPaused("org-1", true);
    });

    expect(client.getQueryData(detailKey("org-1"))).toMatchObject({
      lifecycle: "inactive",
      is_active: false,
    });
  });

  it("writes the resumed organisation into the detail cache on resume", async () => {
    server.use(
      http.post(/\/organizations\/org-1\/resume$/, () =>
        HttpResponse.json({
          id: "org-1",
          name: "Acme",
          lifecycle: "active",
          is_active: true,
        }),
      ),
    );

    const client = queryClient();
    client.setQueryData(detailKey("org-1"), {
      id: "org-1",
      name: "Acme",
      lifecycle: "inactive",
      is_active: false,
    });

    const { result } = renderHookWithQueryClient(() => useOrgLifecycleChange(), {
      queryClient: client,
    });

    await act(async () => {
      await result.current.setPaused("org-1", false);
    });

    expect(client.getQueryData(detailKey("org-1"))).toMatchObject({
      lifecycle: "active",
      is_active: true,
    });
  });

  it("drops the detail cache after a delete", async () => {
    server.use(
      http.delete(/\/organizations\/org-1$/, () => HttpResponse.json({ message: "deleted" })),
    );

    const client = queryClient();
    client.setQueryData(detailKey("org-1"), {
      id: "org-1",
      name: "Acme",
      lifecycle: "active",
    });

    const { result } = renderHookWithQueryClient(() => useDeleteOrganization(), {
      queryClient: client,
    });

    await act(async () => {
      await result.current.mutateAsync({ id: "org-1" });
    });

    expect(client.getQueryData(detailKey("org-1"))).toBeUndefined();
  });

  it('seeds the list under the current and selected keys on create', async () => {
    useAuthStore.getState().setOrganization(null);
    server.use(
      http.post(/\/organizations$/, () =>
        HttpResponse.json({
          id: 'org-new',
          name: 'New Org',
          lifecycle: 'active',
          is_active: true,
        }),
      ),
    );

    const client = queryClient();
    const { result } = renderHookWithQueryClient(() => useCreateOrganization(), {
      queryClient: client,
    });

    await act(async () => {
      await result.current.mutateAsync({
        data: { name: 'New Org', description: 'A new organisation', role: 'super_admin' },
      });
    });

    expect(client.getQueryData(['/organizations'])).toMatchObject({
      organizations: [{ id: 'org-new' }],
    });
    expect(client.getQueryData(['org-new', '/organizations'])).toMatchObject({
      organizations: [{ id: 'org-new' }],
    });
  });
})
