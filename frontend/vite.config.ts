import { defineConfig } from "vite";

export default defineConfig({
  build: {
    rolldownOptions: {
      external: ["@wailsio/runtime"],
      output: { paths: { "@wailsio/runtime": "/wails/runtime.js" } },
      onwarn(warning, warn) {
        if (
          warning.code === "MODULE_LEVEL_DIRECTIVE" &&
          warning.message.includes("use client")
        )
          return;
        warn(warning);
      },
    },
  },
});
