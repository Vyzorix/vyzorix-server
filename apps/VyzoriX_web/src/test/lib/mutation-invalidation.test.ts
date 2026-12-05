import { describe, it, expect } from "vitest";
import { QueryClient } from "@tanstack/react-query";
import {
  invalidateAfterMutation,
  normalizeMutationPath,
  queryMatchesMutation,
} from "@/lib/query/mutation-invalidation";

describe("normalizeMutationPath", () => {
  it("strips the /v1 prefix and query string", () => {
    expect(normalizeMutationPath("/v1/organizations/org-1/pause?x=1")).toBe(
      "/organizations/org-1/pause",
    );
    expect(normalizeMutationPath("/v1")).toBe("/");
    expect(normalizeMutationPath("/organizations/")).toBe("/organizations");
  });
});

describe("queryMatchesMutation", () => {
  const pause = "/organizations/org-1/pause";

  it("matches the list and detail queries of the mutated resource", () => {
    expect(queryMatchesMutation(["org-1", "/organizations"], pause)).toBe(true);
    expect(queryMatchesMutation(["org-1", "/organizations/org-1", "org-1"], pause)).toBe(true);
  });

  it("does not match a sibling resource of the same organisation", () => {
    expect(queryMatchesMutation(["org-1", "/organizations/org-1/policy", "org-1"], pause)).toBe(
      false,
    );
  });

  it("matches auth and capability queries for organisation mutations", () => {
    expect(queryMatchesMutation(["org-1", "/auth/me"], pause)).toBe(true);
    expect(queryMatchesMutation(["org-1", "/me/capabilities"], pause)).toBe(true);
  });

  it("matches hand-written resource keys by token", () => {
    expect(queryMatchesMutation(["auth", "devices"], "/auth/devices/abc/trust")).toBe(true);
    expect(queryMatchesMutation(["members"], "/organizations/org-1/members/m-1")).toBe(true);
    expect(queryMatchesMutation(["auth", "security", "activity", 10], "/auth/mfa/enroll")).toBe(
      true,
    );
  });

  it("ignores unrelated keys", () => {
    expect(queryMatchesMutation(["search", "org-1", "router"], "/devices/imei-1/settings")).toBe(
      false,
    );
  });
});

describe("invalidateAfterMutation", () => {
  it("invalidates matching queries and leaves unrelated ones alone", () => {
    const queryClient = new QueryClient();
    const listKey = ["org-1", "/organizations"];
    const detailKey = ["org-1", "/organizations/org-1", "org-1"];
    const policyKey = ["org-1", "/organizations/org-1/policy", "org-1"];

    queryClient.setQueryData(listKey, [{ id: "org-1" }]);
    queryClient.setQueryData(detailKey, { id: "org-1", lifecycle: "active" });
    queryClient.setQueryData(policyKey, { values: {} });

    invalidateAfterMutation(queryClient, {
      method: "POST",
      url: "/v1/organizations/org-1/pause",
    });

    expect(queryClient.getQueryState(listKey)?.isInvalidated).toBe(true);
    expect(queryClient.getQueryState(detailKey)?.isInvalidated).toBe(true);
    expect(queryClient.getQueryState(policyKey)?.isInvalidated).toBe(false);
  });

  it("ignores reads", () => {
    const queryClient = new QueryClient();
    const key = ["org-1", "/organizations/org-1", "org-1"];
    queryClient.setQueryData(key, { id: "org-1" });

    invalidateAfterMutation(queryClient, {
      method: "GET",
      url: "/v1/organizations/org-1",
    });

    expect(queryClient.getQueryState(key)?.isInvalidated).toBe(false);
  });

  it("drops the exact detail cache on delete and invalidates the list", () => {
    const queryClient = new QueryClient();
    const detailKey = ["org-1", "/organizations/org-1", "org-1"];
    const listKey = ["org-1", "/organizations"];

    queryClient.setQueryData(detailKey, { id: "org-1", lifecycle: "active" });
    queryClient.setQueryData(listKey, [{ id: "org-1" }]);

    invalidateAfterMutation(queryClient, {
      method: "DELETE",
      url: "/v1/organizations/org-1",
    });

    expect(queryClient.getQueryData(detailKey)).toBeUndefined();
    expect(queryClient.getQueryState(listKey)?.isInvalidated).toBe(true);
  });

  it("ignores transport bookkeeping such as logout and refresh", () => {
    const queryClient = new QueryClient();
    const key = ["org-1", "/auth/me"];
    queryClient.setQueryData(key, { id: "user-1" });

    invalidateAfterMutation(queryClient, { method: "POST", url: "/v1/auth/logout" });
    invalidateAfterMutation(queryClient, { method: "POST", url: "/v1/auth/refresh" });

    expect(queryClient.getQueryState(key)?.isInvalidated).toBe(false);
  });

  it("matches the admin account queries for instance authority mutations", () => {
    const disable = "/instance/users/user-1/disable";
    expect(queryMatchesMutation(["org-1", "/auth/admin/users"], disable)).toBe(true);
    expect(queryMatchesMutation(["org-1", "/auth/admin/users/user-1", "user-1"], disable)).toBe(
      true,
    );
  });
});
