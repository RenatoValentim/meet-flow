import basicSsl from "@vitejs/plugin-basic-ssl";
import react from "@vitejs/plugin-react";
import { VitePWA } from "vite-plugin-pwa";
import type { ProxyOptions } from "vite";
import { defineConfig } from "vitest/config";
import { securityHeaders } from "./server/securityHeaders.ts";

const apiTarget = process.env["MEET_FLOW_API_URL"] ?? "http://127.0.0.1:8090";
const webPort = Number(process.env["MEET_FLOW_WEB_PORT"] ?? 5173);

const allowedHosts = (process.env["WEB_ALLOWED_HOSTS"] ?? "").split(",").filter((host) => host !== "");

const apiProxy: Record<string, ProxyOptions> = {
  "/api": { target: apiTarget, rewrite: (path) => path.replace(/^\/api/, "") },
};

export default defineConfig({
  plugins: [
    basicSsl(),
    react(),
    VitePWA({
      registerType: "prompt",
      injectRegister: false,
      workbox: {
        globPatterns: ["**/*.{js,css,html,svg,png,woff2}"],
        navigateFallback: "/index.html",
        navigateFallbackDenylist: [/^\/api(\/|$)/],
        cleanupOutdatedCaches: true,
      },
      manifest: {
        name: "Meet Flow",
        short_name: "Meet Flow",
        lang: "pt-BR",
        start_url: "/",
        scope: "/",
        display: "standalone",
        background_color: "#ffffff",
        theme_color: "#0a84ff",
        icons: [
          { src: "/icons/icon-192.png", sizes: "192x192", type: "image/png" },
          { src: "/icons/icon-512.png", sizes: "512x512", type: "image/png" },
          { src: "/icons/icon-maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
        ],
      },
    }),
  ],
  server: {
    host: "localhost",
    port: webPort,
    strictPort: true,
    allowedHosts,
    proxy: apiProxy,
    headers: securityHeaders({ development: true }),
  },
  preview: {
    host: "localhost",
    port: webPort,
    strictPort: true,
    allowedHosts,
    proxy: apiProxy,
    headers: securityHeaders({ development: false }),
  },
  build: { sourcemap: false },
  test: { environment: "jsdom", setupFiles: ["src/testing/setup.ts", "src/testing/contractSetup.ts"], include: ["src/**/*.test.{ts,tsx}", "server/**/*.test.ts", "seed/**/*.test.ts"] },
});
