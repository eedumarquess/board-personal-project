// `npm run dev`: carrega o deploy/.env (o mesmo do compose) e sobe a API e o front.
// O que já estiver definido no terminal vale mais que o arquivo.
import { spawn } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const deploy = resolve(root, "deploy");
const file = resolve(deploy, ".env");
const env = { ...process.env };

if (existsSync(file)) {
  // Sem `node --env-file`: ele corta o valor no "#" das cores dos gatos.
  for (const line of readFileSync(file, "utf8").split(/\r?\n/)) {
    const match = line.match(/^\s*(\w+)\s*=\s*(.*?)\s*$/);
    if (!match) continue;
    const [, key, value] = match;
    env[key] ||= value.replace(/^(["'])(.*)\1$/, "$2");
  }
}

// Nomes do compose traduzidos para os que a API e o Vite leem. Pastas são relativas a deploy/.
if (env.BOARD_FOTOS) env.BOARD_FOTOS_DIR ||= resolve(deploy, env.BOARD_FOTOS);
if (env.BOARD_ESTUDO) env.BOARD_ESTUDO_DIR ||= resolve(deploy, env.BOARD_ESTUDO);
if (env.BOARD_NOME) env.VITE_NOME ||= env.BOARD_NOME;
if (env.BOARD_GATOS) env.VITE_GATOS ||= env.BOARD_GATOS;

// shell: true porque no Windows o npm é um .cmd.
const child = spawn("npm --prefix web run dev:all", { cwd: root, env, stdio: "inherit", shell: true });
child.on("exit", (code) => process.exit(code ?? 1));
