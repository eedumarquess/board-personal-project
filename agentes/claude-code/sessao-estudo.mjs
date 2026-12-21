#!/usr/bin/env node
// Hook do Claude Code para o repo de estudo: registra a sessão no board.
//
//   SessionStart -> anota a hora de início (num arquivo temporário, por sessão)
//   SessionEnd   -> calcula os minutos, conta os commits do período e chama a
//                   ferramenta MCP `registrar_sessao_estudo` (que também marca o hábito "estudo")
//
// Configuração por variável de ambiente:
//   BOARD_URL    endereço do board (ex.: https://board.exemplo.com), sem barra no fim
//   BOARD_TOKEN  token de agente com escopo "escrever" (board token criar ...)
//
// Sem dependências. Nunca falha a sessão: qualquer erro vira aviso no stderr e sai com 0.

import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";

const dir = join(tmpdir(), "board-sessoes");

function readStdin() {
  try {
    return JSON.parse(readFileSync(0, "utf8") || "{}");
  } catch {
    return {};
  }
}

function stampFile(sessionId) {
  return join(dir, `${String(sessionId).replace(/[^\w-]/g, "_")}.json`);
}

function commitsSince(cwd, since) {
  try {
    const out = execFileSync("git", ["rev-list", "--count", `--since=${since}`, "HEAD"], { cwd, encoding: "utf8" });
    return Number.parseInt(out.trim(), 10) || 0;
  } catch {
    return 0;
  }
}

function repoName(cwd) {
  try {
    const top = execFileSync("git", ["rev-parse", "--show-toplevel"], { cwd, encoding: "utf8" }).trim();
    return basename(top);
  } catch {
    return basename(cwd);
  }
}

async function callTool(name, args) {
  const url = `${(process.env.BOARD_URL ?? "").replace(/\/+$/, "")}/mcp`;
  const res = await fetch(url, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json, text/event-stream",
      Authorization: `Bearer ${process.env.BOARD_TOKEN}`,
    },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name, arguments: args } }),
    signal: AbortSignal.timeout(10_000),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(`board respondeu ${res.status}`);
  if (body.error) throw new Error(body.error.message);
  const text = body.result?.content?.map((c) => c.text).join(" ") ?? "";
  if (body.result?.isError) throw new Error(text);
  return text;
}

async function main() {
  const input = readStdin();
  const event = input.hook_event_name;
  const sessionId = input.session_id ?? "sem-id";
  const cwd = input.cwd ?? process.cwd();
  const file = stampFile(sessionId);

  if (event === "SessionStart") {
    mkdirSync(dir, { recursive: true });
    // `resume`/`compact` reaproveitam a sessão: mantém o início original
    try {
      readFileSync(file);
      return;
    } catch {
      writeFileSync(file, JSON.stringify({ start: new Date().toISOString() }));
    }
    return;
  }

  if (event !== "SessionEnd") return;
  let start;
  try {
    start = JSON.parse(readFileSync(file, "utf8")).start;
  } catch {
    return; // sem início anotado, não há o que registrar
  }
  rmSync(file, { force: true });

  const minutes = Math.round((Date.now() - Date.parse(start)) / 60_000);
  if (minutes < 1) return;
  if (!process.env.BOARD_URL || !process.env.BOARD_TOKEN) {
    console.error("board: BOARD_URL/BOARD_TOKEN não configurados; sessão não registrada");
    return;
  }
  const text = await callTool("registrar_sessao_estudo", {
    minutos: Math.min(minutes, 720),
    repo: repoName(cwd),
    commits: commitsSince(cwd, start),
    chave: sessionId,
  });
  console.error(`board: ${text}`);
}

main().catch((err) => {
  console.error(`board: não registrei a sessão (${err.message})`);
});
