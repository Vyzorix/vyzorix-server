import { describe, it, expect } from "vitest";
import { render } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { setupIntegrationTest } from "../helpers/integration-test-setup";
import { CacheInvalidationProvider } from "@/providers/cache-invalidation-provider";
import { postOrganizationsIdPause } from "@/generated-rq/organizations/organization-management";

const { server } = setupIntegrationTest();

describe("CacheInvalidationProvider", () => {
  it("invalidates the entity detail query after a successful mutation", async () => {
    server.use(
      http.post(/\/organizations\/org-1\/pause$/, () =>
        HttpResponse.json({ id: "org-1", name: "Acme", lifecycle: "inactive" }),
      ),
    );

    const queryClient = new QueryClient();
    const detailKey = ["org-1", "/organizations/org-1", "org-1"];
    queryClient.setQueryData(detailKey, { id: "org-1", lifecycle: "active" });

    render(
      <QueryClientProvider client={queryClient}>
        <CacheInvalidationProvider />
      </QueryClientProvider>,
    );

    await postOrganizationsIdPause("org-1");

    expect(queryClient.getQueryState(detailKey)?.isInvalidated).toBe(true);
  });
});
