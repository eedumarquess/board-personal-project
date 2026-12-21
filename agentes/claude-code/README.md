# Claude Code ↔ board

Duas peças: o servidor MCP (o Claude Code lê e mexe no quadro) e o hook de sessão de estudo.

## 1. Token

Onde o board roda (dentro do WSL/VPS, na pasta `deploy/`):

```bash
docker compose exec api /board token criar -agente claude -nome notebook -escopos ler,escrever,confirmar
```

Em desenvolvimento: `go run ./cmd/board token criar ...` dentro de `api/` (usa o `BOARD_DB`).

O token (`brd_...`) aparece uma vez só; o board guarda apenas o hash. `/board token listar` e
`/board token revogar ID` cuidam do resto.

Escopos: `ler` (consultas), `escrever` (criar/concluir tarefas, hábitos, estudo, sessões),
`confirmar` (pedir mudança de prazo ou descarte; o Eduardo aprova no quadro).

## 2. Servidor MCP

```powershell
claude mcp add --transport http board https://SEU-BOARD/mcp --header "Authorization: Bearer brd_..."
```

## 3. Hook de sessão de estudo

Copie `sessao-estudo.mjs` para `.claude/hooks/` do repo de estudo e adicione em
`.claude/settings.json` desse repo:

```json
{
  "hooks": {
    "SessionStart": [{ "hooks": [{ "type": "command", "command": "node .claude/hooks/sessao-estudo.mjs" }] }],
    "SessionEnd": [{ "hooks": [{ "type": "command", "command": "node .claude/hooks/sessao-estudo.mjs" }] }]
  }
}
```

O token fica fora do repo, em variáveis de ambiente do usuário:

```powershell
[Environment]::SetEnvironmentVariable("BOARD_URL", "https://SEU-BOARD", "User")
[Environment]::SetEnvironmentVariable("BOARD_TOKEN", "brd_...", "User")
```

No fim da sessão o hook chama `registrar_sessao_estudo` com os minutos, o nome do repo e os
commits feitos desde o início. A chave de idempotência é o `session_id`, então rodar duas vezes
não duplica. Sessão de menos de 1 minuto não é registrada. Se o board não responder, o hook só
avisa no stderr; a sessão do Claude Code nunca falha por causa dele.
