# 0005. O plano de estudo continua em Markdown, num repositório git privado

Status: aceito (2026-12-17). Substituído pelo 0014.

## Contexto

O plano vive em `04-estudo/plano/` e o Claude Code já sabe escrever a semana em `.md`.

## Decisão

`04-estudo/plano/` vira o repositório privado `estudo-plano`. O board lê dele e grava por commit. O vault do Obsidian fica fora.

## Consequências

Uma fonte da verdade só. O board precisa entender a `semana-NN.md` e tratar conflito pelo SHA do arquivo.

## Alternativa descartada

Migrar o plano para o banco: o board ficaria mais simples, mas o plano deixaria de ser um texto editável.
