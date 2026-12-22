# 0012. Marcação de estudo vira commit por uma fila

Status: proposto (2026-12-18). Substituído pelo 0014.

## Contexto

O plano de estudo é o repositório `estudo-plano` (ADR 0005) e continua editável à mão e por agentes. O quadro também marca entregáveis. O GitHub pode estar fora do ar, e o arquivo pode mudar entre a leitura e a gravação.

## Decisão

- Marcar um entregável grava o evento e, na mesma transação, uma linha numa fila (`study_outbox`).
- Um sincronizador esvazia a fila em ordem. Para cada linha, lê a versão atual do arquivo, troca só o `[ ]`/`[x]` daquele item e grava com o SHA lido. Se o SHA mudou, lê de novo e repete. Cada marcação vira um commit com autor `board`.
- O arquivo é a fonte da verdade. A tela mostra o arquivo mais o que ainda está na fila.
- Se o item sumiu do arquivo (editado à mão), a marcação vai para `erro` e vale o arquivo.
- A leitura usa cache com ETag. Com o GitHub fora, o quadro segue com a última cópia, e a fila espera.

## Consequências

Nenhuma marcação se perde com o GitHub fora, e nenhuma edição feita no arquivo é sobrescrita: só a linha do item muda. O histórico do plano ganha um commit por marcação. O clone local do plano precisa de `git pull` antes de ser editado.

## Alternativa descartada

Gravar no GitHub dentro do pedido HTTP: com o GitHub lento ou fora, marcar travaria ou falharia. Juntar várias marcações num commit: menos commits, mas mais código para pouco ganho.
