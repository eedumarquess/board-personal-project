# Guia do pacote `events`

Você escreve três funções. Os testes dizem quando cada uma está certa.

| Onde | Função | Passos |
|---|---|---|
| `events.go` | `NewEvent.validate` | 1 |
| `store.go` | `Store.Load` | 2 |
| `store.go` | `Store.Append` | 2 a 5 |

Já estão prontos: os tipos, os erros, `Open`, `Close`, `newID` e a tabela (`schema.sql`). Leia esses primeiro.

## A ideia

Nada é alterado nem apagado; só se acrescenta uma linha:

| stream | version | type | actor |
|---|---|---|---|
| task:1 | 1 | TaskCreated | eduardo |
| task:1 | 2 | DeadlineChanged | hermes |
| task:1 | 3 | TaskCompleted | eduardo |

- **Stream:** a história de um item. A versão conta 1, 2, 3 dentro dele.
- **Projeção:** tabela de leitura atualizada junto com o evento, para a tela não precisar reler tudo.

## Como rodar

Dentro de `api/`:

```powershell
go test ./internal/events -run Passo1 -v
```

Troque o número a cada passo. Sem o `-run`, roda tudo.

## Passo 1: validação (Go puro, sem banco)

`validate` devolve `nil` ou um erro que **embrulha** `ErrInvalid`:

```go
return fmt.Errorf("%w: stream vazio", ErrInvalid)
```

O `%w` é o que faz `errors.Is(err, ErrInvalid)` dar verdadeiro lá em cima. Em Go, erro é valor: você devolve, quem chama examina.

Para pensar: `switch` sem expressão fica bom aqui; para o ator, `switch e.Actor { case Eduardo, Claude, ... }`; para o JSON, procure `json.Valid`.

## Passo 2: gravar e ler

Comece o `Append` simples: valida, monta o `Event` (versão = a última do stream + 1) e faz o `INSERT`.

O que aprender:

- **Contexto:** use sempre `ExecContext`, `QueryContext`, `QueryRowContext`. O `ctx` cancela a consulta se o pedido HTTP for abandonado.
- **Parâmetros com `?`:** nunca monte SQL juntando strings.
- **Versão atual:** `SELECT COALESCE(MAX(version), 0) FROM events WHERE stream = ?` devolve 0 para um stream novo.
- **Transação**, o padrão que você vai repetir a vida toda:

```go
tx, err := s.db.BeginTx(ctx, nil)
if err != nil {
	return Event{}, fmt.Errorf("iniciar transação: %w", err)
}
defer tx.Rollback() // não faz nada se o Commit já aconteceu

// ... usa tx (não s.db) ...

if err := tx.Commit(); err != nil {
```

- **Hora:** grave `time.Now().UTC()` como `t.Format(time.RFC3339Nano)` e leia com `time.Parse`.
- **Chave vazia:** grave `NULL`, não `""` (veja `sql.NullString`).

No `Load`, o padrão é `QueryContext`, `defer rows.Close()`, `for rows.Next()`, `rows.Scan(...)` e, **depois do laço, `rows.Err()`**. Ordene por `version`.

## Passo 3: concorrência otimista

"Otimista": ninguém trava o item enquanto pensa. Quem grava diz qual versão leu; se não é mais a atual, devolve `ErrConflict`.

A conferência e o `INSERT` precisam estar **na mesma transação**. Se ficarem separados, 20 gravadores leem "versão 0" ao mesmo tempo. O teste da corrida pega isso. (O `_txlock=immediate` no `Open` faz uma transação esperar a outra.)

## Passo 4: idempotência

Um agente manda o pedido, a resposta se perde, ele manda de novo. Não pode gravar duas vezes.

Antes de olhar a versão: se há chave, procure um evento com o mesmo `actor` e a mesma chave.

- Achou e é o mesmo pedido (stream, tipo e payload): devolva o evento antigo, sem erro.
- Achou e é diferente: `ErrKeyReused`.
- Não achou (`errors.Is(err, sql.ErrNoRows)`): siga normalmente.

Por que antes da versão? No reenvio, a versão que o agente leu já está velha.

## Passo 5: projeções

Depois do `INSERT` e **antes do `Commit`**, chame cada `s.projectors` passando o `tx`. Se uma falhar, devolva o erro; o `defer tx.Rollback()` desfaz o evento e o que as outras projeções já fizeram.

## Quando terminar

```powershell
go test ./internal/events -count=5
go vet ./...
gofmt -l .
```

Depois me peça a revisão.
