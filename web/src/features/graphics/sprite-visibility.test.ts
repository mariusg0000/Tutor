// WHAT: Verifies the graphics surface's outside-sprite detection.
// HOW: Exercises centered, off-surface, partly visible, rotated, and path-deduplication placements directly.
import { describe, expect, it } from "vitest";
import { isOutsideSurface, outOfViewSpritePaths, type SpritePlacement } from "./sprite-visibility";

function placement(overrides: Partial<SpritePlacement> = {}): SpritePlacement {
  return {
    path: "cat.png",
    center_x: 400,
    center_y: 225,
    angle: 0,
    scale: 1,
    imageWidth: 100,
    imageHeight: 100,
    ...overrides,
  };
}

describe("sprite visibility", () => {
  it("does not report a sprite at the surface center", () => {
    expect(isOutsideSurface(placement())).toBe(false);
  });

  it("reports sprites far outside on the right and on the left", () => {
    expect(isOutsideSurface(placement({ center_x: 900 }))).toBe(true);
    expect(isOutsideSurface(placement({ center_x: -100 }))).toBe(true);
  });

  it("does not report a sprite that only sticks out partly", () => {
    expect(isOutsideSurface(placement({ center_x: 780 }))).toBe(false);
  });

  it("reports a rotated sprite outside where the unrotated sprite is partly visible", () => {
    const unrotated = placement({ center_y: 540, imageWidth: 20, imageHeight: 200 });
    const rotated = { ...unrotated, angle: 90 };
    expect(isOutsideSurface(unrotated)).toBe(false);
    expect(isOutsideSurface(rotated)).toBe(true);
  });

  it("returns only outside paths in the given order without duplicates", () => {
    const placements = [
      placement({ path: "left.png", center_x: -100 }),
      placement({ path: "inside.png" }),
      placement({ path: "right.png", center_x: 900 }),
      placement({ path: "left.png", center_x: -200 }),
      placement({ path: "also-right.png", center_x: 950 }),
    ];
    expect(outOfViewSpritePaths(placements)).toEqual(["left.png", "right.png", "also-right.png"]);
  });
});
