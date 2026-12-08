import { mount } from "svelte";
import "./app.css";
import App from "./App.svelte";

// Desktop shell, not a browser: block reload / hard-refresh shortcuts.
window.addEventListener(
  "keydown",
  (e) => {
    const key = e.key.toLowerCase();
    if (e.key === "F5" || ((e.metaKey || e.ctrlKey) && (key === "r" || key === "f5"))) {
      e.preventDefault();
      e.stopPropagation();
    }
  },
  true,
);
window.addEventListener("contextmenu", (e) => e.preventDefault());

mount(App, { target: document.getElementById("app")! });
