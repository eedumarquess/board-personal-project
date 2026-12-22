# board

Quadro pessoal (tarefas, prazos, estudo, hábitos) em formato de mural de cortiça em pixel art, feito para ser usado junto com agentes (Claude Code e Hermes).

**Estado:** fase 3. O quadro livre funciona de ponta a ponta: arrastar, redimensionar, criar, duplicar, fixar, travar, apagar, desfazer/refazer e zoom, os 8 tipos de card e os gatos. Tudo é gravado como eventos em SQLite. O plano de estudo vem de um repositório no GitHub e marcar um entregável no quadro vira commit nele. Os agentes (Claude Code, Hermes) usam o quadro pelo servidor MCP em `/mcp`, com token próprio; ações destrutivas viram pedidos que você aprova no card Agentes, e o que um agente fez dá para desfazer de lá.

- Decisões: `docs/adr/`
- Vocabulário: `GLOSSARY.md`

## Como funciona

- **API (Go, `api/`):** cada mudança vira um evento numa tabela só de acréscimo (`internal/events`). As tabelas de leitura (`internal/views`, geradas com sqlc) são atualizadas na mesma transação. Toda escrita leva a versão que o cliente viu: se outra aba mudou antes, a resposta é `409` com o estado atual. Criações aceitam o cabeçalho `Idempotency-Key`, então um reenvio não duplica nada.
- **Front (React + TypeScript, `web/`):** desfazer manda o comando que compensa (reabrir, restaurar, mover de volta), porque nada é apagado no servidor. A câmera (posição e zoom) fica no aparelho, em `localStorage`.
- **Cards:** Missões (tarefas sem data), Prazos (tarefas com data), Post-it, Polaroid, Estudo de hoje, Inglês (sequência de dias), Foco (cronômetro) e Agentes (pedidos esperando aprovação e atividade recente, com desfazer nas ações de agente).
- **Plano de estudo:** lido de um repositório (`semanas/semana-NN.md`) pela API do GitHub, com cache e ETag. Marcar um entregável ou a leitura entra numa fila e vira um commit que mexe só na caixa daquela linha (a linha de leitura ganha `[x]` na primeira vez). O inglês do card de estudo é o mesmo carimbo do card Inglês; o arquivo continua editável à mão e é a fonte da verdade (ADR 0012). A sequência de estudo conta os dias com algum entregável marcado.
- **EXP:** tarefa concluída +10, inglês +20, entregável de estudo +25, foco +1 por minuto (15, 25 ou 50). A cada 100, um nível.

### API

| Rota | O que faz |
|---|---|
| `GET /api/estado` | tudo que a tela precisa (cards, tarefas, hábito, estudo do dia, atividade, fotos, EXP) |
| `POST /api/cards` | cria card |
| `POST /api/cards/{id}/{acao}` | `mover`, `redimensionar`, `elevar`, `renomear`, `cor`, `fixar`, `conteudo`, `apagar`, `restaurar` |
| `POST /api/quadro/travar` | trava ou destrava todos os cards |
| `POST /api/tarefas` | cria tarefa (com `due` vira prazo) |
| `POST /api/tarefas/{id}/{acao}` | `concluir`, `reabrir`, `descartar`, `restaurar`, `prazo` |
| `POST /api/habitos/{nome}` | registra ou tira um dia do hábito |
| `POST /api/estudo` | marca ou desmarca um entregável do dia de estudo |
| `POST /api/foco` | registra um foco terminado |
| `POST /api/pedidos/{id}/{acao}` | `aprovar` ou `negar` um pedido de agente |
| `POST /api/atividade/{id}/desfazer` | desfaz uma ação de agente (se ainda for a última daquele item) |
| `GET /api/fotos/{nome}` | serve uma foto da pasta de fotos |

Todo `POST` exige `Content-Type: application/json` (um formulário de outro site não consegue mandar isso sem permissão).

### MCP (agentes)

`POST /mcp`: Streamable HTTP sem sessão, respostas em JSON (ADR 0013). Cada agente usa um token próprio no cabeçalho `Authorization: Bearer` (ADR 0008).

| Ferramenta | Escopo | O que faz |
|---|---|---|
| `hoje` | ler | resumo do dia: pendências, dia de estudo, hábitos, pedidos |
| `listar_pendencias` | ler | tarefas com prazo até uma data |
| `listar_tarefas` | ler | `abertas`, `feitas_hoje` ou `todas` |
| `atividade_recente` | ler | o que foi feito no quadro, por ator |
| `criar_tarefa` | escrever | cria tarefa (com prazo vira pendência); `chave` evita duplicar |
| `concluir` / `reabrir` | escrever | muda o estado de uma tarefa |
| `registrar_habito` | escrever | registra um dia de hábito |
| `marcar_estudo` | escrever | marca ou desmarca um entregável do dia (número, texto ou trecho) |
| `registrar_sessao_estudo` | escrever | sessão terminada (minutos, repositório, commits); conta como dia de estudo |
| `mudar_prazo` / `descartar` | confirmar | cria um pedido; só acontece quando você aprova no quadro |

Tokens:

```bash
go run ./cmd/board token criar -agente claude -nome notebook -escopos ler,escrever,confirmar
go run ./cmd/board token listar
go run ./cmd/board token revogar ID
```

No compose: `docker compose exec api /board token ...`. O token aparece uma vez; o banco guarda só o hash. Configurar o Claude Code e o hook de sessão de estudo: `agentes/claude-code/README.md`.

## Configuração

Só por variável de ambiente.

| Variável | Padrão | Para quê |
|---|---|---|
| `BOARD_ADDR` | `127.0.0.1:8080` | onde a API escuta |
| `BOARD_DB` | `board.db` | arquivo SQLite |
| `BOARD_FOTOS_DIR` | `../fotos` | pasta das fotos da polaroid (só leitura) |
| `BOARD_ESTUDO_REPO` | vazio | repositório do plano no GitHub (`dono/nome`); marcar no quadro vira commit |
| `BOARD_ESTUDO_BRANCH` | `main` | branch do plano |
| `BOARD_GITHUB_TOKEN` | vazio | token *fine-grained* só desse repositório, com *Contents: Read and write* |
| `BOARD_ESTUDO_CACHE` | `5m` | de quanto em quanto tempo relê o plano |
| `BOARD_ESTUDO_DIR` | vazio | sem repositório: pasta local com `semanas/semana-NN.md`, só leitura; sem nenhum dos dois, o card fica vazio |
| `BOARD_TZ` | `America/Sao_Paulo` | fuso de "hoje" |
| `VITE_NOME` | vazio | nome na saudação (build do front) |
| `VITE_GATOS` | dois gatos padrão | `Nome:#cor,Nome:#cor` (build do front) |

**Fotos e dados pessoais nunca entram no git.** A pasta `fotos/` está no `.gitignore` e é montada como volume. O formato do plano de estudo está em `deploy/estudo-exemplo/`.

## Importar uma lista de tarefas

```powershell
cd api
go run ./cmd/board importar-todo -n C:\caminho\TODO.md   # só mostra
go run ./cmd/board importar-todo C:\caminho\TODO.md      # importa no BOARD_DB
```

Cada item aberto (`- [ ]`) vira uma tarefa criada pelo ator `sistema`; subitens levam o nome do pai na frente. Rodar de novo não duplica. No compose: `docker compose run --rm -v /mnt/c/caminho/TODO.md:/TODO.md:ro api importar-todo /TODO.md` (dentro do WSL).

## Pré-requisitos

Go 1.27, Node 22 e Docker Engine com Compose.

## No dia a dia (sem Docker)

Na raiz do repo:

```powershell
npm --prefix web install   # só na primeira vez
npm run dev
```

O `npm run dev` lê o `deploy/.env`, o mesmo arquivo do compose (crie a partir do `.env.example`). `BOARD_FOTOS` e `BOARD_ESTUDO` são relativos a `deploy/`, e `BOARD_NOME` e `BOARD_GATOS` vão para o front. Uma variável já definida no terminal vale mais que a do arquivo.

Abra http://localhost:5173. O Vite atualiza a tela e o `air` recompila e reinicia a API quando um `.go` ou `.sql` muda. `Ctrl+C` encerra os dois. O banco fica em `api/board.db`.

Mudou `api/internal/views/query.sql` ou uma migração? Regenere o código com [sqlc](https://sqlc.dev) 1.31 dentro de `api/`: `sqlc generate`.

## Tudo em containers

```powershell
Copy-Item deploy\.env.example deploy\.env   # e ajuste
wsl -d Ubuntu --cd "$PWD\deploy" -- docker compose up --build
```

Abra http://localhost:8090. O banco fica no volume `board-data`. Deixe o terminal aberto: sem um processo ligado a ele, o WSL desliga o Ubuntu e os containers param junto.

## Testes

```powershell
cd api; go vet ./...; go test ./...
```

```powershell
cd web; npm run lint; npm test; npm run build
```
