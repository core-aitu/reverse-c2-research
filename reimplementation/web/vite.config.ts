import { randomUUID } from "node:crypto";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  define: { __UI_BUILD_ID__: JSON.stringify(randomUUID()) },
  server: {
    port: 3000,
    proxy: {
      "/api": { target: "http://localhost:8080", ws: true },
      "/healthz": { target: "http://localhost:8080" },
    },
  },
});
