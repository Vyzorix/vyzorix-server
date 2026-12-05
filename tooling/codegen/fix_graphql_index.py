#!/usr/bin/env python3
"""Restore the generated GraphQL barrel after graphql-codegen.

The `client` preset writes `index.ts` with only `export * from "./gql"`, but the
app imports the per-operation `*Document` constants from `./graphql`. Re-export
both so the generated client keeps its public surface.
"""
from pathlib import Path

INDEX = Path("packages/API_Client/src/generated/graphql/index.ts")
INDEX.write_text('export * from "./graphql";\nexport * from "./gql";\n')
print(f"graphql index restored: {INDEX}")
