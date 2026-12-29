import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { build, type Plugin } from "vite";
import { defineConfig } from "vitest/config";

// The API is served on the same origin (dev: this proxy, prod: the ingress),
// so the browser never needs CORS and cookies/tokens stay first-party.
// NEBULA_API_PROXY points the proxy at another API (e.g. a branch build).
const apiTarget = process.env.NEBULA_API_PROXY ?? "http://localhost:8080";

/**
 * Builds src/sw/worker.ts into dist/sw.js (ADR-0151): one classic script at a
 * fixed URL, as service workers need. It is built after the app because it
 * carries the list of the app's content-hashed files, the only ones it may
 * cache. `vite dev` has no service worker.
 */
function serviceWorker(): Plugin {
  return {
    name: "nebula-service-worker",
    apply: "build",
    async writeBundle(options, bundle) {
      const files = Object.keys(bundle).filter((f) => f.startsWith("assets/") && !f.endsWith(".map")).sort();
      if (files.length === 0) throw new Error("service worker: the build has no assets");
      await build({
        configFile: false,
        publicDir: false,
        logLevel: "warn",
        define: { __ASSETS__: JSON.stringify(files.map((f) => `/${f}`)) },
        build: {
          outDir: options.dir,
          emptyOutDir: false,
          target: "es2023",
          rolldownOptions: { input: "src/sw/worker.ts", output: { format: "iife", entryFileNames: "sw.js" } },
        },
      });
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), serviceWorker()],
  server: {
    host: "localhost",
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": { target: apiTarget, changeOrigin: false },
    },
  },
  // `vite preview` serves the production build for E2E tests, same-origin like prod.
  preview: {
    host: "localhost",
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": { target: apiTarget, changeOrigin: false },
    },
  },
  build: {
    sourcemap: "hidden",
    target: "es2023",
    rolldownOptions: {
      output: {
        // Libraries every page needs go into one long-cached vendor chunk, so
        // a release that only changes app code does not re-download them.
        // Libraries of lazy pages (dnd-kit for the board) stay with those pages.
        codeSplitting: {
          groups: [{ name: "vendor", test: /[\\/]node_modules[\\/](react|react-dom|scheduler|react-router|@tanstack|oidc-client-ts|jwt-decode)[\\/]/ }],
        },
      },
    },
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
  },
});
