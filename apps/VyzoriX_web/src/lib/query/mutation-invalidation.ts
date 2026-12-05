import type { QueryClient, QueryKey } from "@tanstack/react-query";

export interface MutationEvent {
  method: string;
  url: string;
  data?: unknown;
}

const MUTATING_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);

/** Transport bookkeeping, not a domain change. Logout clears the cache itself. */
const IGNORED_PATHS = new Set(["/auth/refresh", "/auth/csrf-token", "/auth/logout"]);

/**
 * `/v1/organizations/org-1/pause?x=1` → `/organizations/org-1/pause`.
 * Query keys built by the generated hooks store paths without the `/v1` prefix,
 * so both sides are normalised before matching.
 */
export function normalizeMutationPath(url: string): string {
  let path = url.split("?")[0] ?? "";
  if (path.startsWith("/v1/")) {
    path = path.slice(3);
  } else if (path === "/v1") {
    path = "/";
  } else if (path.startsWith("/v1")) {
    path = path.slice(3);
  }
  if (!path.startsWith("/")) path = `/${path}`;
  return path.length > 1 ? path.replace(/\/+$/, "") : path;
}

function pathSegments(path: string): string[] {
  return path.split("/").filter(Boolean);
}

/** URL-shaped strings inside a query key. */
function keyPaths(key: QueryKey): string[] {
  const out: string[] = [];
  for (const part of key) {
    if (typeof part === "string" && part.startsWith("/")) {
      out.push(normalizeMutationPath(part));
    }
  }
  return out;
}

/** Non-URL strings inside a query key (hand-written resource names). */
function keyTokens(key: QueryKey): string[] {
  return (
    key
      .filter((part): part is string => typeof part === "string" && !part.startsWith("/"))
      .map((part) => part.toLowerCase())
      // Resource names are alphabetic; ids (org-1, imei-1, uuid) must not make a
      // query match every mutation that happens to carry the same id.
      .filter((part) => /^[a-z][a-z-]{2,}$/.test(part))
  );
}

function pathMatches(candidate: string, target: string): boolean {
  return (
    candidate === target || candidate.startsWith(`${target}/`) || target.startsWith(`${candidate}/`)
  );
}

/**
 * Queries that must be refreshed whenever a resource family changes, even
 * though their URL is not a prefix of the mutated one. Pausing an organisation
 * changes what the account may do, so `/auth/me` and the capability set must be
 * re-read as well.
 */
const RELATED_PATHS: Record<string, string[]> = {
  organizations: ["/auth/me", "/me/capabilities", "/auth/organizations"],
  members: ["/auth/me", "/me/capabilities", "/auth/organizations"],
  invitations: ["/auth/me", "/me/capabilities"],
  auth: ["/auth/me", "/me/capabilities"],
  me: ["/auth/me", "/me/capabilities"],
  admin: ["/auth/me", "/me/capabilities"],
  instance: ["/auth/me", "/me/capabilities"],
};

function relatedPaths(mutationPath: string): string[] {
  const root = pathSegments(mutationPath)[0] ?? "";
  const related = [...(RELATED_PATHS[root] ?? [])];

  // The console reads accounts through two different route families: the
  // org-scoped admin list (`/auth/admin/users`) and the instance authority
  // (`/instance/users`). A write on one must refresh the other.
  if (mutationPath.startsWith("/instance/users") || mutationPath.startsWith("/instance/admins")) {
    related.push("/auth/admin/users", "/instance/admins");
  }
  if (mutationPath.startsWith("/auth/admin/users")) {
    related.push("/instance/admins");
  }

  return related;
}

/**
 * True when a cached query could contain data affected by the mutation.
 *
 * Two rules:
 *  1. URL prefixes in either direction — catches `/organizations` (list),
 *     `/organizations/org-1` (detail) and `/organizations/org-1/pause` itself.
 *  2. Hand-written resource keys such as `['auth', 'devices']` or
 *     `['members']`, matched by token against the mutation's path segments.
 */
export function queryMatchesMutation(key: QueryKey, mutationPath: string): boolean {
  const related = relatedPaths(mutationPath);

  for (const candidate of keyPaths(key)) {
    if (pathMatches(candidate, mutationPath)) return true;
    if (related.some((path) => pathMatches(candidate, path))) return true;
  }

  const segments = new Set(pathSegments(mutationPath).map((part) => part.toLowerCase()));
  for (const token of keyTokens(key)) {
    if (token.length >= 3 && segments.has(token)) return true;
  }

  return false;
}

/** Invalidates every cached query that the successful mutation could change. */
export function invalidateAfterMutation(queryClient: QueryClient, event: MutationEvent): void {
  if (!MUTATING_METHODS.has(event.method.toUpperCase())) return;

  const path = normalizeMutationPath(event.url);
  if (path === "/" || path === "") return;
  if (IGNORED_PATHS.has(path)) return;

  // The entity itself is gone: drop its exact detail cache instead of refetching
  // a URL that now returns 404. The parent list is invalidated below and will
  // refetch.
  if (event.method.toUpperCase() === "DELETE") {
    queryClient.removeQueries({
      predicate: (query) => keyPaths(query.queryKey).some((candidate) => candidate === path),
    });
  }

  void queryClient.invalidateQueries({
    predicate: (query) => queryMatchesMutation(query.queryKey, path),
  });
}
