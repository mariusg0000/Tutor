# Graphics Surface

WHAT: One retained 800x450 y-up drawing surface beside Console, rendering typed drawing and sprite commands from the learner interpreter, with pointer interaction and sprite-visibility reporting.
HOW: The interpreter worker validates commands and emits them in batches; `GraphicsCanvas` bakes primitives incrementally onto an offscreen layer and composites current sprite state over it each frame. Workspace integration is specified in [web](../web/web.md).

## Scope

Integrated Graphics tab only: drawing commands, authenticated image sprites, incremental rendering, pointer events, visibility reporting, PNG export. Not a popup, second surface, unrestricted asset/host access, or saved-graphics store.

## Requirements

### [X] Retained 800x450 y-up surface

Logical surface is 800x450, origin at bottom-left, positive x right, positive y up. Display size scales proportionally (`min(hostWidth/800, hostHeight/450)`), centered with letterboxing on both axes; backing store multiplies by device pixel ratio. Learner coordinates never change on resize; retained commands replay/rebuild at new scale. Surface and letterbox fills are read once from `--graphics-viewport` and `--graphics-letterbox` computed styles, falling back to white and `#d1d5db` — Canvas 2D does not resolve CSS custom properties in `fillStyle`.
Sources: `web/src/features/graphics/GraphicsCanvas.tsx` (`GraphicsCanvas`, `themeColor`)

### [X] Bounded drawing commands

Interpreter emits typed `clear`, `line`, `rectangle`, `circle`, `ellipse` commands with validated values: dimensions (width, height, radius, radii) finite and > 0; line width > 0 and <= 100; color is one of `black white red green blue yellow orange purple pink brown gray cyan` or `#RRGGBB`. Defaults: clear color `white`, line color `black` width 2, shapes color `black`, unfilled. Rectangle/circle/ellipse outline strokes are 2 units wide when unfilled. At most 10,000 graphics commands per sequential run or per dispatched event handler (counter starts at 0 for a new interpreter and is reset to 0 in `advance()` when an event is dispatched to its handler); exceeding the bound is a learner-facing limit error. Commands arrive in batched worker messages tagged `surfaceId: "main"`; other surface ids are ignored. A `clear` resets the retained list in the workspace to that single command and revokes loaded sprite URLs. The first graphics command of a scene selects the Graphics tab; a fresh Run/Step and a project change clear the scene.
Sources: `web/src/features/execution/interpreter.ts` (`GraphicsCommand`, `graphicsCommand`, `graphicsColor`, `graphicsWidth`, `emitGraphics`), `web/src/workers/interpreter.worker.ts`, `web/src/features/workspace/Workspace.tsx` (`clearExecutionView`)

### [X] Sprite lifecycle over authenticated assets

`Sprite(path)` resolves against authenticated asset descriptors; supported image media types are PNG, JPEG, GIF, WebP. Creation emits `sprite-create` with defaults center (400, 225), angle 0, scale 1, alpha 255, visible. Property assignment emits `sprite-update` carrying the full current state (`center_x`, `center_y`, `angle`, `scale`, `alpha`, `visible`); removal emits `sprite-remove`. The workspace fetches asset bytes, decodes the image, and only then registers an object URL keyed by asset id; stale loads (scene, worker generation, or request changed) are revoked and dropped, and fetch/decode failure reports an execution error and returns to Console. Sprites render translated to center, rotated by angle (degrees), scaled uniformly, alpha applied as `alpha/255`, drawn only when visible, URL present, and image loaded. Invisible or unloaded sprites are skipped, not errors. Sprite properties are never clamped or wrapped by interpreter or browser.
Sources: `web/src/features/execution/interpreter.ts` (`SpriteValue`), `web/src/features/workspace/Workspace.tsx` (`fetchAssetContent` handling in graphics message branch), `web/src/features/graphics/GraphicsCanvas.tsx` (`GraphicsCanvas`)

### [X] Incremental rendering

Primitives are baked onto an offscreen layer; only commands after the last processed index are drawn per frame. The layer is rebuilt from scratch only when missing, on scale or device-pixel-ratio change, when the first command object changes, or when the retained list shrinks (non-append change). Sprite state is tracked separately and composited over the layer every frame, so sprite-only updates never replay primitives, and primitive-then-sprite ordering always holds. Redraws are coalesced through `requestAnimationFrame`; an image finishing loading schedules one redraw. Each batched worker message produces at most one workspace graphics state update.
Sources: `web/src/features/graphics/GraphicsCanvas.tsx` (`GraphicsCanvas`, `drawPrimitive`), `web/src/features/workspace/Workspace.tsx`

### [X] Pointer click and drag events

Canvas is focusable (`tabIndex 0`, accessible label from workspace) and forwards focus, key down/up, and blur callbacks to the workspace. Pointer input converts client coordinates to logical y-up coordinates with the same letterbox transform and is ignored outside the surface. Only primary-button presses start a gesture, one gesture at a time, and only while interaction is enabled. Hit testing walks sprites topmost-first (last created on top) over visible sprites with `alpha > 0`, testing the pointer against the rotated, scaled image rectangle; the topmost hit sprite is draggable only if its id is in the eligible list, otherwise the press is a plain click target. Movement of at least 4 client pixels turns the press into a drag; drag events report the proposed center (pointer position plus preserved grab offset) and are coalesced to at most one per animation frame, with the final position flushed on release. A press released without drag emits `click` with logical coordinates. Pointer capture is held for the gesture and released on up/cancel/lost capture/blur/cancel-version change; the browser never mutates sprite state — learner handler code assigns center properties. The workspace forwards pointer events to the worker only while running, or paused and event-idle.
Sources: `web/src/features/graphics/GraphicsCanvas.tsx` (`screenToLogical`, `transformedRectHit`, `GraphicsCanvas`), `web/src/features/workspace/Workspace.tsx` (`sendPointerInteraction`), `web/src/features/execution/interpreter.ts` (`PointerEvent`)

### [X] Out-of-view sprite reporting

A sprite is out of view when its rotated axis-aligned bounding box no longer intersects the 800x450 surface; partly visible sprites are not reported. Only sprites with a loaded image (asset URL present and image complete with nonzero natural size) enter the placements list: sprites with no URL or an incomplete image are skipped and never reported, while invisible sprites with a loaded image are included in placements and can be reported. Deduplicated asset paths are reported to the workspace through a callback only when the list changes, and the Graphics panel names them in a localized status line. Reporting is observational: it never adjusts positions and never affects execution, input, or pointer behavior, and it clears when the sprite returns or the scene is cleared.
Sources: `web/src/features/graphics/sprite-visibility.ts` (`isOutsideSurface`, `outOfViewSpritePaths`), `web/src/features/graphics/GraphicsCanvas.tsx` (`GraphicsCanvas`), `web/src/localization.ts` (`spriteOutsideScreen`)

### [X] PNG export and learner readback

`exportGraphicsPng` replays the full retained history on an offscreen 800x450 canvas with a white background, using the same primitive drawing as the on-screen layer, and returns base64 PNG data without the data-URL prefix; an empty history returns `null`. Sprites are drawn in export only when the caller supplies an asset URL map. In the workspace, the tutor tool `read_graphics` requires a nonempty `analysis_request` argument, returns PNG image content for a nonempty scene, and returns a text explanation when the scene is empty.
Sources: `web/src/features/graphics/GraphicsCanvas.tsx` (`exportGraphicsPng`, `replay`), `web/src/features/graphics/index.ts`, `web/src/features/workspace/Workspace.tsx` (`read_graphics` tool handling)

## Constraints

- Rendering and command validation are browser/interpreter owned; the surface holds no persistence and no network access beyond authenticated asset fetches performed by the workspace.
- Theme colors are cached after first read per CSS variable and persist for the page lifetime; a theme change is not picked up without reload.
