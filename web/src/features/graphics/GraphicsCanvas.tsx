// WHAT: Renders retained primitives and authenticated image sprites in the logical graphics surface.
// HOW: Bakes primitives onto an offscreen layer incrementally (only newly arrived commands) and recomposites the
// visible canvas from that layer plus the current sprite states every frame, so sprite-only animation and long
// drawing histories do not replay the full command log each time.
import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import type { GraphicsCommand, PointerEvent as LearnerPointerEvent } from "../execution/interpreter";
import { outOfViewSpritePaths, type SpritePlacement } from "./sprite-visibility";

const LOGICAL_WIDTH = 800;
const LOGICAL_HEIGHT = 450;

// Canvas 2D does not resolve CSS custom properties in fillStyle, so the surface colors are read once from the theme.
const themeColorCache = new Map<string, string>();
function themeColor(variable: string, fallback: string): string {
  const cached = themeColorCache.get(variable);
  if (cached !== undefined) return cached;
  const resolved = typeof window === "undefined" ? "" : getComputedStyle(document.documentElement).getPropertyValue(variable).trim();
  const color = resolved === "" ? fallback : resolved;
  themeColorCache.set(variable, color);
  return color;
}
type Props = { commands: readonly GraphicsCommand[]; accessibilityLabel: string; assetUrls?: ReadonlyMap<string, string>; onFocus?: () => void; onKeyDown?: (event: KeyboardEvent<HTMLCanvasElement>) => void; onKeyUp?: (event: KeyboardEvent<HTMLCanvasElement>) => void; onBlur?: () => void; onPointerInteraction?: (event: LearnerPointerEvent) => void; dragEligibleSpriteIds?: readonly number[]; interactionEnabled?: boolean; interactionCancelVersion?: number; onOutOfViewSpritePaths?: (paths: string[]) => void };

type PrimitiveCommand = Exclude<GraphicsCommand, { type: "sprite-create" } | { type: "sprite-update" } | { type: "sprite-remove" }>;
type SpriteState = { assetId: string; path: string; center_x: number; center_y: number; angle: number; scale: number; alpha: number; visible: boolean };

export function screenToLogical(clientX: number, clientY: number, bounds: DOMRect): { x: number; y: number; inside: boolean } {
  const scale = Math.min(bounds.width / LOGICAL_WIDTH, bounds.height / LOGICAL_HEIGHT);
  const left = (bounds.width - LOGICAL_WIDTH * scale) / 2;
  const top = (bounds.height - LOGICAL_HEIGHT * scale) / 2;
  const x = (clientX - bounds.left - left) / scale;
  const y = LOGICAL_HEIGHT - (clientY - bounds.top - top) / scale;
  return { x, y, inside: x >= 0 && x <= LOGICAL_WIDTH && y >= 0 && y <= LOGICAL_HEIGHT };
}

export function transformedRectHit(sprite: SpriteState, width: number, height: number, x: number, y: number): boolean {
  const radians = -sprite.angle * Math.PI / 180;
  const dx = x - sprite.center_x;
  const dy = y - sprite.center_y;
  const localX = (dx * Math.cos(radians) - dy * Math.sin(radians)) / sprite.scale;
  const localY = (dx * Math.sin(radians) + dy * Math.cos(radians)) / sprite.scale;
  return Math.abs(localX) <= width / 2 && Math.abs(localY) <= height / 2;
}

type Gesture = { pointerId: number; startX: number; startY: number; logicalStart: { x: number; y: number }; spriteId: number | null; offsetX: number; offsetY: number; moved: boolean; last?: LearnerPointerEvent };

// WHAT: Draws one retained primitive onto an already-transformed 2D context.
// HOW: Shared by the incremental layer builder and the full-history export/replay path below, so both draw identically.
function drawPrimitive(context: CanvasRenderingContext2D, command: PrimitiveCommand): void {
  if (command.type === "clear") { context.fillStyle = command.color; context.fillRect(0, 0, LOGICAL_WIDTH, LOGICAL_HEIGHT); }
  else if (command.type === "line") { context.beginPath(); context.moveTo(command.x1, command.y1); context.lineTo(command.x2, command.y2); context.strokeStyle = command.color; context.lineWidth = command.width; context.stroke(); }
  else if (command.type === "rectangle") { context.fillStyle = command.color; context.strokeStyle = command.color; context.lineWidth = 2; command.filled ? context.fillRect(command.x, command.y, command.width, command.height) : context.strokeRect(command.x, command.y, command.width, command.height); }
  else { context.beginPath(); context.ellipse(command.x, command.y, command.type === "circle" ? command.radius : command.radiusX, command.type === "circle" ? command.radius : command.radiusY, 0, 0, Math.PI * 2); context.fillStyle = command.color; context.strokeStyle = command.color; context.lineWidth = 2; command.filled ? context.fill() : context.stroke(); }
}

function replay(context: CanvasRenderingContext2D, commands: readonly GraphicsCommand[], urls: ReadonlyMap<string, string>): void {
  const sprites = new Map<number, SpriteState & { image?: HTMLImageElement }>();
  for (const command of commands) {
    if (command.type === "sprite-create") sprites.set(command.spriteId, { ...command });
    else if (command.type === "sprite-update") { const sprite = sprites.get(command.spriteId); if (sprite) Object.assign(sprite, command); }
    else if (command.type === "sprite-remove") sprites.delete(command.spriteId);
    else drawPrimitive(context, command);
  }
  for (const sprite of sprites.values()) {
    const url = urls.get(sprite.assetId); if (!url || !sprite.visible) continue;
    const image = sprite.image ?? (sprite.image = new Image());
    if (image.src !== url) image.src = url;
    if (!image.complete || image.naturalWidth === 0) continue;
    context.save(); context.translate(sprite.center_x, sprite.center_y); context.rotate(sprite.angle * Math.PI / 180); context.scale(sprite.scale, sprite.scale); context.globalAlpha = sprite.alpha / 255; context.drawImage(image, -image.naturalWidth / 2, -image.naturalHeight / 2); context.restore();
  }
}

export function exportGraphicsPng(commands: readonly GraphicsCommand[], assetUrls: ReadonlyMap<string, string> = new Map()): string | null {
  if (commands.length === 0) return null; const canvas = document.createElement("canvas"); canvas.width = LOGICAL_WIDTH; canvas.height = LOGICAL_HEIGHT; const context = canvas.getContext("2d"); if (!context) return null;
  context.fillStyle = "white"; context.fillRect(0, 0, LOGICAL_WIDTH, LOGICAL_HEIGHT); context.save(); context.translate(0, LOGICAL_HEIGHT); context.scale(1, -1); context.rect(0, 0, LOGICAL_WIDTH, LOGICAL_HEIGHT); context.clip(); replay(context, commands, assetUrls); context.restore(); return canvas.toDataURL("image/png").replace(/^data:image\/png;base64,/, "");
}

export function GraphicsCanvas({ commands, accessibilityLabel, assetUrls = new Map(), onFocus, onKeyDown, onKeyUp, onBlur, onPointerInteraction, dragEligibleSpriteIds = [], interactionEnabled = false, interactionCancelVersion = 0, onOutOfViewSpritePaths }: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });

  // Offscreen layer holding only baked primitives, plus the bookkeeping that lets a frame draw just the new commands.
  const layerRef = useRef<HTMLCanvasElement | null>(null);
  const processedRef = useRef(0);
  const firstRef = useRef<GraphicsCommand | undefined>(undefined);
  const layerScaleRef = useRef(0);
  const layerDprRef = useRef(0);
  const spritesRef = useRef<Map<number, SpriteState>>(new Map());
  const imagesRef = useRef<Map<string, HTMLImageElement>>(new Map());
  const canvasSizeRef = useRef({ width: -1, height: -1, dpr: -1 });
  const frameRef = useRef<number | null>(null);
  const gestureRef = useRef<Gesture | null>(null);
  const moveFrameRef = useRef<number | null>(null);
  const runFrameRef = useRef<() => void>(() => {});
  const lastOutOfViewRef = useRef<string[] | null>(null);
  const onOutOfViewSpritePathsRef = useRef(onOutOfViewSpritePaths);
  onOutOfViewSpritePathsRef.current = onOutOfViewSpritePaths;
  // Stable across renders: an image finishing load later calls this, which always runs the latest runFrame.
  const requestRedraw = useRef(() => {
    if (frameRef.current !== null) return;
    frameRef.current = requestAnimationFrame(() => { frameRef.current = null; runFrameRef.current(); });
  }).current;

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    const observer = new ResizeObserver(([entry]) => entry && setSize({ width: entry.contentRect.width, height: entry.contentRect.height }));
    observer.observe(host);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    runFrameRef.current = () => {
      const canvas = canvasRef.current;
      if (!canvas || size.width <= 0 || size.height <= 0) return;
      const dpr = window.devicePixelRatio;
      const scale = Math.min(size.width / LOGICAL_WIDTH, size.height / LOGICAL_HEIGHT);
      const width = LOGICAL_WIDTH * scale;
      const height = LOGICAL_HEIGHT * scale;
      const left = (size.width - width) / 2;
      const top = (size.height - height) / 2;

      const layerWasMissing = layerRef.current === null;
      if (layerRef.current === null) layerRef.current = document.createElement("canvas");
      const layer = layerRef.current;
      const layerContext = layer.getContext("2d");
      if (!layerContext) return;

      const needsRebuild = layerWasMissing
        || layerScaleRef.current !== scale
        || layerDprRef.current !== dpr
        || commands[0] !== firstRef.current
        || commands.length < processedRef.current;

      if (needsRebuild) {
        // Reassigning width/height resets the context (transform, clip, pixels), so reconfigure it right after.
        layer.width = Math.max(1, Math.round(LOGICAL_WIDTH * scale * dpr));
        layer.height = Math.max(1, Math.round(LOGICAL_HEIGHT * scale * dpr));
        layerContext.setTransform(scale * dpr, 0, 0, -scale * dpr, 0, LOGICAL_HEIGHT * scale * dpr);
        layerContext.beginPath();
        layerContext.rect(0, 0, LOGICAL_WIDTH, LOGICAL_HEIGHT);
        layerContext.clip();
        layerContext.fillStyle = themeColor("--graphics-viewport", "#ffffff");
        layerContext.fillRect(0, 0, LOGICAL_WIDTH, LOGICAL_HEIGHT);
        spritesRef.current = new Map();
        processedRef.current = 0;
        layerScaleRef.current = scale;
        layerDprRef.current = dpr;
        firstRef.current = commands[0];
      }

      for (let index = processedRef.current; index < commands.length; index += 1) {
        const command = commands[index];
        if (command.type === "sprite-create") {
          spritesRef.current.set(command.spriteId, { assetId: command.assetId, path: command.path, center_x: command.center_x, center_y: command.center_y, angle: command.angle, scale: command.scale, alpha: command.alpha, visible: command.visible });
        } else if (command.type === "sprite-update") {
          const sprite = spritesRef.current.get(command.spriteId);
          if (sprite) Object.assign(sprite, command);
        } else if (command.type === "sprite-remove") {
          spritesRef.current.delete(command.spriteId);
        } else {
          drawPrimitive(layerContext, command);
        }
      }
      processedRef.current = commands.length;

      const sizeChanged = canvasSizeRef.current.width !== size.width || canvasSizeRef.current.height !== size.height || canvasSizeRef.current.dpr !== dpr;
      if (sizeChanged) {
        canvas.width = Math.max(1, Math.round(size.width * dpr));
        canvas.height = Math.max(1, Math.round(size.height * dpr));
        canvasSizeRef.current = { width: size.width, height: size.height, dpr };
      }
      const context = canvas.getContext("2d");
      if (!context) return;
      context.setTransform(dpr, 0, 0, dpr, 0, 0);
      context.fillStyle = themeColor("--graphics-letterbox", "#d1d5db");
      context.fillRect(0, 0, size.width, size.height);
      context.drawImage(layer, left, top, width, height);

      context.save();
      context.translate(left, top + height);
      context.scale(scale, -scale);
      context.beginPath();
      context.rect(0, 0, LOGICAL_WIDTH, LOGICAL_HEIGHT);
      context.clip();
      for (const sprite of spritesRef.current.values()) {
        if (!sprite.visible) continue;
        const url = assetUrls.get(sprite.assetId);
        if (!url) continue;
        let image = imagesRef.current.get(url);
        if (!image) {
          image = new Image();
          image.onload = () => requestRedraw();
          image.src = url;
          imagesRef.current.set(url, image);
        }
        if (!image.complete || image.naturalWidth === 0) continue;
        context.save();
        context.translate(sprite.center_x, sprite.center_y);
        context.rotate(sprite.angle * Math.PI / 180);
        context.scale(sprite.scale, sprite.scale);
        context.globalAlpha = sprite.alpha / 255;
        context.drawImage(image, -image.naturalWidth / 2, -image.naturalHeight / 2);
        context.restore();
      }
      context.restore();

      const placements: SpritePlacement[] = [];
      for (const sprite of spritesRef.current.values()) {
        const url = assetUrls.get(sprite.assetId);
        if (!url) continue;
        const image = imagesRef.current.get(url);
        if (!image?.complete || image.naturalWidth === 0) continue;
        placements.push({
          path: sprite.path,
          center_x: sprite.center_x,
          center_y: sprite.center_y,
          angle: sprite.angle,
          scale: sprite.scale,
          imageWidth: image.naturalWidth,
          imageHeight: image.naturalHeight,
        });
      }
      const outsidePaths = outOfViewSpritePaths(placements);
      const lastOutsidePaths = lastOutOfViewRef.current;
      if (lastOutsidePaths === null || lastOutsidePaths.length !== outsidePaths.length || lastOutsidePaths.some((path, index) => path !== outsidePaths[index])) {
        lastOutOfViewRef.current = outsidePaths;
        onOutOfViewSpritePathsRef.current?.(outsidePaths);
      }
    };

    if (frameRef.current !== null) cancelAnimationFrame(frameRef.current);
    frameRef.current = requestAnimationFrame(() => { frameRef.current = null; runFrameRef.current(); });
    return () => {
      if (frameRef.current !== null) { cancelAnimationFrame(frameRef.current); frameRef.current = null; }
    };
  }, [commands, assetUrls, size, requestRedraw]);

  const cancelGesture = useCallback(() => {
    if (moveFrameRef.current !== null) cancelAnimationFrame(moveFrameRef.current);
    moveFrameRef.current = null;
    const gesture = gestureRef.current;
    gestureRef.current = null;
    const canvas = canvasRef.current;
    if (canvas) canvas.style.touchAction = "";
    if (gesture && canvas?.hasPointerCapture(gesture.pointerId)) {
      try { canvas.releasePointerCapture(gesture.pointerId); } catch { /* capture may already be gone */ }
    }
  }, []);
  useEffect(() => { cancelGesture(); }, [cancelGesture, interactionCancelVersion]);
  useEffect(() => () => cancelGesture(), [cancelGesture]);
  const pointerDown = (event: PointerEvent<HTMLCanvasElement>) => {
    if (!interactionEnabled || event.button !== 0 || gestureRef.current !== null) return;
    const point = screenToLogical(event.clientX, event.clientY, event.currentTarget.getBoundingClientRect());
    if (!point.inside) return;
    let hit: number | null = null;
    for (const [id, sprite] of [...spritesRef.current.entries()].reverse()) {
      if (!sprite.visible || sprite.alpha <= 0) continue;
      const image = imagesRef.current.get(assetUrls.get(sprite.assetId) ?? "");
      if (!image?.complete || image.naturalWidth === 0 || !transformedRectHit(sprite, image.naturalWidth, image.naturalHeight, point.x, point.y)) continue;
      hit = dragEligibleSpriteIds.includes(id) ? id : null;
      break;
    }
    const sprite = hit === null ? undefined : spritesRef.current.get(hit);
    gestureRef.current = { pointerId: event.pointerId, startX: event.clientX, startY: event.clientY, logicalStart: point, spriteId: hit, offsetX: (sprite?.center_x ?? 0) - point.x, offsetY: (sprite?.center_y ?? 0) - point.y, moved: false };
    event.currentTarget.setPointerCapture(event.pointerId);
    event.currentTarget.style.touchAction = "none";
  };
  const pointerMove = (event: PointerEvent<HTMLCanvasElement>) => {
    const gesture = gestureRef.current;
    if (!gesture || gesture.pointerId !== event.pointerId) return;
    if (Math.hypot(event.clientX - gesture.startX, event.clientY - gesture.startY) >= 4) gesture.moved = true;
    if (!gesture.moved || gesture.spriteId === null) return;
    const point = screenToLogical(event.clientX, event.clientY, event.currentTarget.getBoundingClientRect());
    gesture.last = { type: "drag", spriteId: gesture.spriteId, x: point.x + gesture.offsetX, y: point.y + gesture.offsetY };
    if (moveFrameRef.current === null) moveFrameRef.current = requestAnimationFrame(() => {
      moveFrameRef.current = null;
      const pending = gestureRef.current?.last;
      if (pending) { gestureRef.current!.last = undefined; onPointerInteraction?.(pending); }
    });
  };
  const pointerUp = (event: PointerEvent<HTMLCanvasElement>) => {
    const gesture = gestureRef.current;
    if (!gesture || gesture.pointerId !== event.pointerId) return;
    pointerMove(event);
    const final = gestureRef.current?.last;
    if (moveFrameRef.current !== null) { cancelAnimationFrame(moveFrameRef.current); moveFrameRef.current = null; }
    if (final) onPointerInteraction?.(final);
    const point = screenToLogical(event.clientX, event.clientY, event.currentTarget.getBoundingClientRect());
    if (!gesture.moved && point.inside) onPointerInteraction?.({ type: "click", x: point.x, y: point.y });
    cancelGesture();
    event.currentTarget.style.touchAction = "";
  };

  return <div ref={hostRef} className="graphics-canvas-host"><canvas ref={canvasRef} tabIndex={0} aria-label={accessibilityLabel} onFocus={onFocus} onKeyDown={onKeyDown} onKeyUp={onKeyUp} onBlur={() => { cancelGesture(); onBlur?.(); }} onPointerDown={pointerDown} onPointerMove={pointerMove} onPointerUp={pointerUp} onPointerCancel={cancelGesture} onLostPointerCapture={cancelGesture} /></div>;
}
