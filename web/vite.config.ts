// WHAT: Declares the Tutor browser build and local authenticated API boundary.
// HOW: Preserves ES worker output and forwards only development API requests to the loopback server.
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  worker: { format: "es" },
  server: { proxy: { "/api": "http://127.0.0.1:8080" } },
});
