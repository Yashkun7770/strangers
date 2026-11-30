import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [vue()],
  define: {
    "process.env.NODE_ENV": JSON.stringify("production"),
  },
  build: {
    lib: {
      entry: "src/main.ts",
      name: "Unknowns",
      formats: ["iife"],
      fileName: "app",
    },
    cssCodeSplit: false,
    outDir: "dist",
    emptyOutDir: true,
  },
});
