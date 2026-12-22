# 0014. O plano de estudo e as preferências moram no banco

Status: aceito (2026-12-21). Substitui o 0005 e o 0012.

## Contexto

O estado do quadro estava espalhado: eventos no SQLite, plano em um repositório no GitHub, câmera e gatos no navegador. Marcar estudo dependia de um token com permissão de escrita e de uma fila de commits. Editar o plano à mão deixou de ser um requisito: os agentes têm MCP.

## Decisão

- Cada semana e o roadmap são um documento Markdown na tabela `study_docs`. Salvar um documento é um evento; marcar um item troca a caixa no texto, na mesma transação.
- Agentes leem e escrevem o plano pelas ferramentas `ler_plano` e `salvar_plano`.
- Câmera, gatos e cronômetro de foco ficam na tabela `preferences`, sem eventos: mudam o tempo todo e não têm o que desfazer. A câmera de tela estreita é separada.
- A API copia o banco uma vez por dia (`VACUUM INTO`) e guarda 14 cópias.
- Fotos continuam em arquivos e segredos continuam no `.env`.

## Consequências

Saem o token do GitHub, a fila de commits e os erros de sincronização. O histórico do plano passa a ser o dos eventos. Um único arquivo concentra tudo: as cópias diárias ficam no mesmo disco e não substituem o backup fora da máquina (ADR 0003).

## Alternativa descartada

Tabelas de dias e itens: o quadro já entende o Markdown, e é o formato que um agente escreve sem intermediário.
