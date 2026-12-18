# 0010. docker compose desde o primeiro dia

Status: aceito (2026-12-17).

## Contexto

A VPS ainda está sendo avaliada.

## Decisão

O board roda com `docker compose` no PC, do mesmo jeito que rodará na VPS. Configuração só por variável de ambiente.

## Consequências

A migração vira trocar de máquina. No Windows exige Docker sobre o WSL 2; neste PC é o Docker Engine dentro do Ubuntu, porque o Docker Desktop não instala.

## Alternativa descartada

Rodar direto no Windows e containerizar depois: os problemas apareceriam todos de uma vez.
