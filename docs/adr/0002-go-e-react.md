# 0002. Go no backend, React + TypeScript no front

Status: aceito (2026-12-17).

## Contexto

O projeto serve de laboratório, e a API vai rodar numa VPS pequena.

## Decisão

API em Go (`net/http`, `sqlc`, `modernc.org/sqlite`, `goose`, SDK oficial de MCP). Front em React + TypeScript com Vite.

## Consequências

Binário único e leve; o esforço de aprendizado fica no backend. A fase 1 tende a ser mais lenta no começo.

## Alternativa descartada

TypeScript nos dois lados: mais rápido de entregar, com pouco a aprender.
