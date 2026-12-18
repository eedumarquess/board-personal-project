# board

Quadro pessoal (tarefas, pendências, estudo, hábitos) em formato de mural livre, com o Claude Code e o Hermes como agentes.

**Estado:** fase 1, só o esqueleto (API com `/api/health` e uma tela que a consulta).

- Plano e fases: `../../06-pessoal/board/plano.md`
- Visual aprovado (referência para o front): `../../06-pessoal/board/mockup/index.html`
- Decisões: `docs/adr/`
- Vocabulário: `GLOSSARY.md`

## Pré-requisitos

Go 1.27, Node 22 e Docker Engine com Compose (neste PC, dentro do Ubuntu no WSL).

## No dia a dia (sem Docker)

Na raiz do repo, num terminal só:

```powershell
npm run dev
```

Abra http://localhost:5173. Salvou um arquivo, muda sozinho: o Vite atualiza a tela e o `air` recompila e reinicia a API. `Ctrl+C` encerra os dois. Na primeira vez, rode antes `npm --prefix web install`.

O Docker só serve para conferir o resultado como ele vai rodar na VPS.

## Tudo em containers

```powershell
wsl -d Ubuntu --cd "$PWD\deploy" -- docker compose up --build
```

Abra http://localhost:8090. Deixe o terminal aberto: sem um processo ligado a ele, o WSL desliga o Ubuntu e os containers param junto. `Ctrl+C` encerra.

## Testes

```powershell
cd api; go test ./...
```

```powershell
cd web; npm run lint; npm test; npm run build
```
