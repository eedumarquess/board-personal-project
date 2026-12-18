# 0004. Event sourcing com autor em cada evento

Status: aceito (2026-12-17).

## Contexto

Eduardo e dois agentes mexem nos mesmos dados.

## Decisão

Tabela `events` só de acréscimo, com `actor`, `idempotency_key` e `version`. Projeções atualizadas na mesma transação. Desfazer é um evento que compensa o anterior. No quadro, cada gesto terminado gera um evento.

## Consequências

Histórico, auditoria, sequências e desfazer saem do modelo. Há mais código do que num CRUD, e mudar o formato de um evento exige cuidado.

## Alternativa descartada

CRUD com tabela de auditoria: mais simples, mas o desfazer precisa ser escrito caso a caso.
