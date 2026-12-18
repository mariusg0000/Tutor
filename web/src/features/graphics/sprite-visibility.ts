// WHAT: Detects sprites whose drawn rectangle no longer intersects the logical graphics surface.
// HOW: Uses the rotated axis-aligned bounding box so partly visible sprites stay on-screen and positions are never adjusted.
export type SpritePlacement = {
  path: string;
  center_x: number;
  center_y: number;
  angle: number;
  scale: number;
  imageWidth: number;
  imageHeight: number;
};

export function isOutsideSurface(placement: SpritePlacement, surfaceWidth = 800, surfaceHeight = 450): boolean {
  const radians = placement.angle * Math.PI / 180;
  const cosine = Math.abs(Math.cos(radians));
  const sine = Math.abs(Math.sin(radians));
  const halfWidth = placement.imageWidth * placement.scale / 2;
  const halfHeight = placement.imageHeight * placement.scale / 2;
  const extentX = cosine * halfWidth + sine * halfHeight;
  const extentY = sine * halfWidth + cosine * halfHeight;
  return placement.center_x + extentX < 0
    || placement.center_x - extentX > surfaceWidth
    || placement.center_y + extentY < 0
    || placement.center_y - extentY > surfaceHeight;
}

export function outOfViewSpritePaths(placements: readonly SpritePlacement[]): string[] {
  const paths: string[] = [];
  for (const placement of placements) {
    if (isOutsideSurface(placement) && !paths.includes(placement.path)) {
      paths.push(placement.path);
    }
  }
  return paths;
}
