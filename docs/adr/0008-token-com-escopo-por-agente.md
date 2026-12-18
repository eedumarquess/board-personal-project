# 0008. Cada agente tem token e escopo próprios

Status: aceito (2026-12-17).

## Contexto

Agentes erram, e alguns erros são caros (apagar, mudar prazo).

## Decisão

Tokens por agente, guardados com hash, com escopos `ler`, `escrever` e `confirmar`. Apagar e mudar prazo criam um pedido que só vale depois de aprovado.

## Consequências

Todo evento é atribuível e um token pode ser revogado sozinho. Há um fluxo de aprovação a construir.

## Alternativa descartada

Um token único: não separa quem fez o quê.
