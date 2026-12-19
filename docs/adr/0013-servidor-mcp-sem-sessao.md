# 0013. Servidor MCP sem sessão, com pedidos e desfazer limitado

Status: proposto (2026-12-18).

## Contexto

Claude Code e Hermes mexem no quadro pelo MCP (ADR 0008 define tokens e escopos). O servidor roda atrás do Caddy num container só, pode reiniciar a qualquer hora, e um agente pode errar.

## Decisão

- `/mcp` usa Streamable HTTP **sem sessão** e responde JSON: cada chamada é independente, então reiniciar a API não derruba nenhum agente, e um hook pode chamar uma ferramenta com um único POST.
- O token vai no cabeçalho `Authorization: Bearer`. Cada ferramenta confere o escopo e grava o evento com o agente como ator.
- Mudar prazo e descartar (escopo `confirmar`) só criam um **pedido**. Aprovar executa a ação como o agente que pediu. Se a tarefa mudou no meio do caminho e a ação falha, o pedido continua pendente.
- O quadro desfaz uma ação de agente se o evento dela ainda é o último do seu fluxo (da tarefa, do hábito naquele dia). Se algo veio depois, desfazer devolve conflito: o Eduardo ajusta à mão.
- Sessões de estudo (do hook do Claude Code) são idempotentes pela chave (o `session_id`) e marcam o hábito `estudo` do dia.

## Consequências

Nada de estado de sessão no servidor. O desfazer nunca apaga o que veio depois. Um pedido aprovado aparece no log em nome do agente, com a aprovação do Eduardo logo antes.

## Alternativa descartada

Sessão MCP com SSE: guarda estado na memória da API e cai a cada deploy, sem ganho para ferramentas que são todas pedido-e-resposta. Desfazer qualquer ação: compensar um evento que já tem outros depois dele poderia desfazer trabalho do Eduardo.
