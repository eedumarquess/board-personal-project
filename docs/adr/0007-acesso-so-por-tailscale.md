# 0007. Acesso apenas pela rede Tailscale

Status: aceito (2026-12-17).

## Contexto

O board guarda dados pessoais e não terá login no começo.

## Decisão

Nada é exposto na internet; PC, celular e VPS ficam na mesma rede Tailscale.

## Consequências

Não é preciso construir autenticação de usuário agora. Para abrir ao público, um ADR novo (passkey) vem antes.

## Alternativa descartada

Domínio público com login: mais superfície de ataque e mais trabalho.
