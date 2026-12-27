import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig({
  plugins: [vue()],
  build: {
    outDir: "../server/webdist",
    emptyOutDir: false,
    sourcemap: false,
    assetsDir: "assets",
  },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8080",
      "/reader": "http://127.0.0.1:8080",
    },
  },
});
