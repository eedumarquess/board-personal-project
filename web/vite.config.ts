import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// BOARD_API: onde a API roda no desenvolvimento (padrão: a porta do `npm run dev:api`)
const api = process.env.BOARD_API ?? "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [react()],
  server: { proxy: { "/api": api, "/mcp": api } },
  preview: { proxy: { "/api": api, "/mcp": api } },
});
