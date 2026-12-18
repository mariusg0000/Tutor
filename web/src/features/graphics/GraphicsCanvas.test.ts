// WHAT: Verifies pure pointer-coordinate and transformed-sprite hit-test helpers.
// HOW: Uses the existing node Vitest environment without mounting React or adding DOM test dependencies.
import { describe, expect, it } from "vitest";
import { screenToLogical, transformedRectHit } from "./GraphicsCanvas";

describe("graphics pointer helpers", () => {
  it("maps letterboxed screen coordinates to the logical y-up surface and marks outside points", () => {
    const bounds = { left: 10, top: 20, width: 1000, height: 600 } as DOMRect;
    const scale = Math.min(bounds.width / 800, bounds.height / 450);
    const left = (bounds.width - 800 * scale) / 2;
    const top = (bounds.height - 450 * scale) / 2;
    expect(screenToLogical(510, 320, bounds)).toEqual({ x: 400, y: 225, inside: true });
    expect(screenToLogical(bounds.left + left, bounds.top + top, bounds)).toEqual({ x: 0, y: 450, inside: true });
    expect(screenToLogical(1011, 320, bounds).inside).toBe(false);
    expect(screenToLogical(bounds.left + left, bounds.top + top - 1, bounds).inside).toBe(false);
  });

  it("tests a sprite's rotated and scaled rectangular bounds", () => {
    const sprite = { assetId: "a", path: "a.png", center_x: 100, center_y: 100, angle: 45, scale: 2, alpha: 255, visible: true };
    expect(transformedRectHit(sprite, 100, 20, 160, 160)).toBe(true);
    expect(transformedRectHit(sprite, 100, 20, 180, 180)).toBe(false);
    expect(transformedRectHit({ ...sprite, scale: 1 }, 100, 20, 160, 160)).toBe(false);
  });
});
