// WHAT: Exposes the integrated browser graphics surface.
// HOW: Keeps canvas rendering behind the graphics feature boundary while Workspace owns retained commands.
export { exportGraphicsPng, GraphicsCanvas } from "./GraphicsCanvas";
