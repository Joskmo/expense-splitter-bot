/// <reference types="vite/client" />

import { posix } from "node:path";
import { parseSync } from "vite";
import { expect, test } from "vitest";

const rawSources = import.meta.glob<string>("/src/**/*.{ts,tsx,css}", {
  query: "?raw", import: "default", eager: true,
});
const sources = new Map(
  Object.entries(rawSources).filter(([path]) => !/\.test\.(?:ts|tsx|css)$/.test(path)),
);

const entry = "/src/main.tsx";
const layers = ["main", "app", "pages", "features", "entities", "shared"];
const isSliced = (layer: string | undefined) => layer === "pages" || layer === "features";

function layerOf(path: string): number {
  if (path === entry) return 0;
  const [, , directory, child, nested] = path.split("/");
  if (!directory || !child || directory === "main" || (isSliced(directory) && !nested)) return -1;
  return layers.indexOf(directory);
}

function resolveLocal(from: string, specifier: string): string | undefined {
  let path = specifier.replace(/[?#].*$/, "");
  if (path.startsWith("@/")) path = `/src/${path.slice(2)}`;
  else if (!path.startsWith("/src/") && !/^\.\.?(?:\/|$)/.test(path)) return undefined;
  const base = posix.resolve(posix.dirname(from), path);
  const stem = base.replace(/\.jsx?$/, "");
  const target = [base, `${stem}.ts`, `${stem}.tsx`, `${base}.css`, `${base}/index.ts`, `${base}/index.tsx`]
    .find((candidate) => sources.has(candidate));
  expect(target, `${from}: unresolved local import ${specifier}`).toBeDefined();
  return target;
}

const graph = new Map<string, Set<string>>();
for (const [path, source] of sources) {
  const dependencies = new Set<string>();
  graph.set(path, dependencies);
  if (path.endsWith(".css")) continue;
  const parsed = parseSync(path, source);
  expect(parsed.errors, `Parse errors in ${path}`).toEqual([]);
  const specifiers = [
    ...parsed.module.staticImports.map((i) => i.moduleRequest.value),
    ...parsed.module.staticExports.flatMap((e) => e.entries.map((i) => i.moduleRequest?.value)),
  ];
  for (const specifier of specifiers) {
    if (specifier === undefined) continue;
    const target = resolveLocal(path, specifier);
    if (target !== undefined) dependencies.add(target);
  }
}

test("production files live in a layer except for main.tsx", () => {
  const misplaced = [...sources.keys()].filter((path) => layerOf(path) < 0).sort();
  expect(sources.has(entry), `Missing entry point: ${entry}`).toBe(true);
  expect(misplaced).toEqual([]);
});

test("dependencies point down and do not cross sibling page or feature slices", () => {
  const violations: string[] = [];
  for (const [from, dependencies] of graph) {
    const origin = layerOf(from);
    for (const to of dependencies) {
      const target = layerOf(to);
      if (origin < 0 || target < 0) continue; // Reported by the placement test.
      if ((origin === 0 && target !== 1) || target < origin) {
        violations.push(`${from} -> ${to}: disallowed layer dependency`);
      } else if (origin === target && isSliced(layers[origin]) && from.split("/")[3] !== to.split("/")[3]) {
        violations.push(`${from} -> ${to}: sibling slice dependency`);
      }
    }
  }
  expect(violations.sort()).toEqual([]);
});

test("the production dependency graph has no cycles", () => {
  const active = new Set<string>();
  const visited = new Set<string>();
  function visit(path: string): string | undefined {
    if (active.has(path)) {
      const chain = [...active];
      return [...chain.slice(chain.indexOf(path)), path].join(" -> ");
    }
    if (visited.has(path)) return undefined;
    active.add(path);
    for (const target of graph.get(path) ?? []) {
      const cycle = visit(target);
      if (cycle !== undefined) return cycle;
    }
    active.delete(path);
    visited.add(path);
    return undefined;
  }
  for (const path of graph.keys()) {
    const cycle = visit(path);
    expect(cycle, cycle).toBeUndefined();
  }
});
