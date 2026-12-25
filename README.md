# board

Quadro pessoal (tarefas, prazos, estudo, hábitos) em formato de mural de cortiça em pixel art, feito para ser usado junto com agentes (Claude Code e Hermes).

**Estado:** fase 3. O quadro livre funciona de ponta a ponta: arrastar, redimensionar por qualquer borda, encaixar na grade, criar, duplicar, fixar, travar, apagar, desfazer/refazer e zoom, os 11 tipos de card e os gatos. Tudo é gravado como eventos em SQLite. O plano de estudo, as marcações e o estado da tela ficam no mesmo banco, copiado uma vez por dia. Os agentes (Claude Code, Hermes) usam o quadro pelo servidor MCP em `/mcp`, com token próprio; ações destrutivas viram pedidos que você aprova no card Agentes, e o que um agente fez dá para desfazer de lá.

- Decisões: `docs/adr/`
- Vocabulário: `GLOSSARY.md`

## Como funciona

- **API (Go, `api/`):** cada mudança vira um evento numa tabela só de acréscimo (`internal/events`). As tabelas de leitura (`internal/views`, geradas com sqlc) são atualizadas na mesma transação. Toda escrita leva a versão que o cliente viu: se outra aba mudou antes, a resposta é `409` com o estado atual. Criações aceitam o cabeçalho `Idempotency-Key`, então um reenvio não duplica nada.
- **Front (React + TypeScript, `web/`):** desfazer manda o comando que compensa (reabrir, restaurar, mover de volta), porque nada é apagado no servidor. A câmera (posição e zoom), os gatos e o cronômetro de foco são salvos no banco; tela estreita tem a sua câmera.
- **Grade:** com o encaixe ligado (padrão, em Opções) a posição e o tamanho de cada card são múltiplos de 20, guardados em `x`, `y`, `w` e `h` inteiros. O menu do card tem os tamanhos P, M e G, calculados sobre o padrão do tipo.
- **Estilo de página:** fundo, textura, moldura e cores dos cards novos, um JSON por tema em `web/src/themes/` (Cortiça, Lousa e Linho), escolhido em Opções. Para criar um tema basta um arquivo novo; as cores dos cards saem de uma das paletas. Trocar de tema não repinta os cards que já existem.
- **Tocador:** card que toca as suas playlists do Spotify no navegador, ou controla a música de outro aparelho (ADR 0017). Com música, um dos gatos sobe nele e dança.
- **Cards:** Missões (tarefas sem data), Prazos (tarefas com data), Post-it, Polaroid, Estudo de hoje, Inglês (sequência de dias), Foco (cronômetro), Hábitos (rotinas que você cadastra e marca por dia, com a última semana e a sequência), Evolução (mapa de calor, consistência por semana e mês contra mês dos hábitos, ADR 0015) e Agentes (pedidos esperando aprovação e atividade recente, com desfazer nas ações de agente).
- **Cores de card:** três paletas no menu `⋯` do card: Clássica, Quintal (terra e planta) e Fliperama (cores fortes). Ficam em `web/src/palettes.ts`; os textos vermelhos e verdes do card escurecem sozinhos até ficarem legíveis na cor escolhida.
- **Tipos de card:** um JSON por tipo em `api/internal/board/cards/` (nome, tamanho, cor, conteúdo inicial e posição no menu); a API embute os arquivos e os entrega à tela. Um tipo novo pede o JSON, o desenho em `web/src/Bodies.tsx` (e o nome em `CardType`) e um lugar no quadro inicial (`defaultLayout`).
- **Cadernos:** pendurados na borda de cima do quadro; o primeiro é o Diário, e a vaga ao lado cria outro (até 6), com nome e cor. Cada um tem uma página por dia, com calendário e as últimas páginas, e grava sozinho quando a escrita para. Ficam fora dos eventos e do MCP: os agentes não veem (ADR 0016).
- **Plano de estudo:** um documento Markdown por semana, mais o roadmap, no próprio banco (ADR 0014). Os agentes escrevem com `salvar_plano`; marcar um item troca só a caixa daquela linha. O inglês do card de estudo é o mesmo carimbo do card Inglês. A sequência de estudo conta os dias com algum item marcado. Para trazer um plano de uma pasta: `go run ./cmd/board importar-plano C:\caminho` (não sobrescreve).
- **EXP:** tarefa concluída +10, hábito do dia +5 (o inglês é um deles), entregável de estudo +25, foco +1 por minuto (15, 25 ou 50). A cada 100, um nível.

### API

| Rota | O que faz |
|---|---|
| `GET /api/estado` | tudo que a tela precisa (cards, tarefas, hábito, estudo do dia, atividade, fotos, EXP) |
| `GET /api/spotify` | se o Tocador está configurado e com conta ligada |
| `POST /api/spotify/{acao}` | `entrar` (devolve a página de login), `token` (token de acesso para a tela) ou `sair` |
| `GET /api/spotify/volta` | para onde o Spotify manda o navegador depois do login |
| `POST /api/cards` | cria card |
| `POST /api/cards/{id}/{acao}` | `mover`, `redimensionar` (`w`, `h` e, se o canto mudar, `x`, `y`), `elevar`, `renomear`, `cor`, `fixar`, `conteudo`, `apagar`, `restaurar` |
| `POST /api/quadro/travar` | trava ou destrava todos os cards |
| `POST /api/tarefas` | cria tarefa (com `due` vira prazo) |
| `POST /api/tarefas/{id}/{acao}` | `concluir`, `reabrir`, `descartar`, `restaurar`, `prazo` |
| `POST /api/habitos` | cadastra um hábito (`name`) |
| `POST /api/habitos/{nome}` | registra ou tira um dia do hábito |
| `POST /api/habitos/{nome}/{acao}` | `arquivar` (guarda o histórico) ou `restaurar` |
| `POST /api/estudo` | marca ou desmarca um entregável do dia de estudo |
| `POST /api/foco` | registra um foco terminado |
| `POST /api/pedidos/{id}/{acao}` | `aprovar` ou `negar` um pedido de agente |
| `POST /api/atividade/{id}/desfazer` | desfaz uma ação de agente (se ainda for a última daquele item) |
| `POST /api/cadernos` | cria um caderno (`name`, `color`) |
| `POST /api/cadernos/{id}/{acao}` | `editar` (`name`, `color`), `guardar`, `restaurar` ou `excluir` (apaga as páginas; `name` confirma) |
| `GET /api/cadernos/{id}/paginas` | dias com texto e o começo de cada um |
| `GET /api/cadernos/{id}/paginas/{dia}` | a página de um dia (`version` 0 se ainda não existe) |
| `POST /api/cadernos/{id}/paginas/{dia}` | grava a página inteira (`version`, `content`) |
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
| `marcar_estudo` | escrever | marca ou desmarca um entregável ou a leitura do dia (número, texto ou trecho) |
| `ler_plano` | ler | roadmap ou uma semana do plano, em Markdown |
| `salvar_plano` | escrever | cria ou substitui o roadmap ou uma semana |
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
| `BOARD_BACKUP_DIR` | `backups/` ao lado do banco | cópia diária do banco (ficam as 14 últimas) |
| `BOARD_TZ` | `America/Sao_Paulo` | fuso de "hoje" |
| `BOARD_SPOTIFY_CLIENT_ID` | vazio | app do Spotify para o card Tocador |
| `BOARD_SPOTIFY_REDIRECT` | `http://127.0.0.1:8080/api/spotify/volta` | volta do login, cadastrada igual no Spotify (o compose usa a `BOARD_PORT`) |
| `BOARD_SPOTIFY_FILE` | `spotify.json` ao lado do banco | login do Spotify; é segredo, fora do git e das cópias |
| `VITE_NOME` | vazio | nome na saudação (build do front) |
| `VITE_GATOS` | dois gatos padrão | `Nome:#cor,Nome:#cor` (build do front) |

**Fotos e dados pessoais nunca entram no git.** A pasta `fotos/` está no `.gitignore` e é montada como volume. Há um exemplo do formato do plano em `deploy/estudo-exemplo/`.

## Ligar o Spotify (card Tocador)

Precisa de Spotify Premium.

1. Em https://developer.spotify.com/dashboard, crie um app marcando **Web API** e **Web Playback SDK**. Em Redirect URIs, ponha `http://127.0.0.1:8080/api/spotify/volta` (para o `npm run dev`) e `http://127.0.0.1:8090/api/spotify/volta` (para o compose).
2. Copie o Client ID para `BOARD_SPOTIFY_CLIENT_ID` no `deploy/.env` e reinicie. O client secret não é usado.
3. No quadro: Opções, Tocador, **Conectar Spotify**. Faça isso no computador onde o quadro roda; o login vale para os outros aparelhos.

O navegador só libera o som em `localhost` ou HTTPS. Para tocar no celular pela rede Tailscale: `tailscale serve --bg 8090` e abra o endereço `https://...ts.net` que ele mostra. Sem HTTPS, o card controla o Spotify aberto em outro aparelho. O login vence 180 dias depois; aí é só conectar de novo.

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

O `npm run dev` lê o `deploy/.env`, o mesmo arquivo do compose (crie a partir do `.env.example`). `BOARD_FOTOS` é relativo a `deploy/`, e `BOARD_NOME` e `BOARD_GATOS` vão para o front. Uma variável já definida no terminal vale mais que a do arquivo.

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
