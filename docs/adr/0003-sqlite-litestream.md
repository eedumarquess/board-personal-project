# 0003. SQLite com backup contínuo pelo Litestream

Status: aceito (2026-12-17).

## Contexto

Há um usuário e uma VPS.

## Decisão

SQLite no disco da VPS, replicado para um bucket S3 privado pelo Litestream.

## Consequências

Nenhum servidor de banco para operar. Exige testar a restauração e um usuário IAM que só acesse o bucket.

## Alternativa descartada

Postgres: mais um serviço consumindo RAM, sem ganho para um usuário.
