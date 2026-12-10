import type { QueryClient, QueryKey } from "@tanstack/react-query";

export interface MutationEvent {
  method: string;
  url: string;
  data?: unknown;
}

const MUTATING_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);

const IGNORED_PATHS = new Set(["/auth/refresh", "/auth/csrf-token", "/auth/logout"]);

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

function keyPaths(key: QueryKey): string[] {
  const out: string[] = [];
  for (const part of key) {
    if (typeof part === "string" && part.startsWith("/")) {
      out.push(normalizeMutationPath(part));
    }
  }
  return out;
}

function keyTokens(key: QueryKey): string[] {
  return (
    key
      .filter((part): part is string => typeof part === "string" && !part.startsWith("/"))
      .map((part) => part.toLowerCase())

      .filter((part) => /^[a-z][a-z-]{2,}$/.test(part))
  );
}

function pathMatches(candidate: string, target: string): boolean {
  return (
    candidate === target || candidate.startsWith(`${target}/`) || target.startsWith(`${candidate}/`)
  );
}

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

  if (mutationPath.startsWith("/instance/users") || mutationPath.startsWith("/instance/admins")) {
    related.push("/auth/admin/users", "/instance/admins");
  }
  if (mutationPath.startsWith("/auth/admin/users")) {
    related.push("/instance/admins");
  }

  return related;
}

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

export function invalidateAfterMutation(queryClient: QueryClient, event: MutationEvent): void {
  if (!MUTATING_METHODS.has(event.method.toUpperCase())) return;

  const path = normalizeMutationPath(event.url);
  if (path === "/" || path === "") return;
  if (IGNORED_PATHS.has(path)) return;

  if (event.method.toUpperCase() === "DELETE") {
    queryClient.removeQueries({
      predicate: (query) => keyPaths(query.queryKey).some((candidate) => candidate === path),
    });
  }

  void queryClient.invalidateQueries({
    predicate: (query) => queryMatchesMutation(query.queryKey, path),
  });
}
