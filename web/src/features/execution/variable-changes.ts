// WHAT: Merges execution changes into the per-variable latest-change map rendered by the Variables panel.
// HOW: Each incoming change replaces only its variable's entry, preserving every other recorded change.
import type { VariableChange } from "./interpreter";

export type VariableChangeMap = Readonly<Record<string, VariableChange>>;

export function mergeVariableChanges(current: VariableChangeMap, incoming: readonly VariableChange[]): Record<string, VariableChange> {
  const next: Record<string, VariableChange> = { ...current };
  for (const change of incoming) {
    next[change.name] = change;
  }
  return next;
}
