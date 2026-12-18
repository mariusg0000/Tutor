// WHAT: Mounts the scaffold-only Tutor React application.
// HOW: Uses React strict mode and leaves all product behavior to future feature work.
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import "./styles.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
