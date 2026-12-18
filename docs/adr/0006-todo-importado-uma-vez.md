# 0006. O TODO.md é importado uma vez

Status: aceito (2026-12-17).

## Contexto

Manter duas listas de tarefas garante que uma fique velha.

## Decisão

Na fase 2 o `TODO.md` é importado como eventos (`actor: sistema`) e passa a conter só o link do board.

## Consequências

As tarefas passam a depender do board estar no ar; os agentes leem pelo MCP.

## Alternativa descartada

Sincronizar nos dois sentidos: complexidade alta para pouco ganho.
