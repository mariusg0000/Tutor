// WHAT: Verifies per-variable latest-change merging for the Variables panel.
// HOW: Exercises the pure helper with replacement, preservation, and empty-batch cases.
import { describe, expect, it } from "vitest";
import type { VariableChange } from "./interpreter";
import { mergeVariableChanges } from "./variable-changes";

const created = (name: string, value: string): VariableChange => ({
  name,
  previous: null,
  current: { type: "number", value },
  kind: "created",
});

const changed = (name: string, previous: string, value: string): VariableChange => ({
  name,
  previous: { type: "number", value: previous },
  current: { type: "number", value },
  kind: "changed",
});

describe("mergeVariableChanges", () => {
  it("replaces the entries of named variables and preserves the others", () => {
    const current = { x: created("x", "1"), y: created("y", "2") };
    const nextX = changed("x", "1", "3");
    const nextZ = created("z", "4");
    expect(mergeVariableChanges(current, [nextX, nextZ])).toEqual({ x: nextX, y: current.y, z: nextZ });
  });

  it("keeps every entry when the incoming batch is empty", () => {
    const current = { x: created("x", "1"), y: changed("y", "2", "3") };
    expect(mergeVariableChanges(current, [])).toEqual(current);
  });
});
