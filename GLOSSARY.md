# Glossário

- **Tarefa:** algo a fazer, sem data. Estados: aberta, feita, descartada. No quadro aparece como *missão*.
- **Pendência:** tarefa com prazo. Ganha destaque quando o prazo chega perto ou passa. No quadro aparece no card *Prazos*.
- **Foco:** bloco cronometrado (15, 25 ou 50 min); terminar um vale EXP.
- **Hábito:** algo diário (inglês, estudo, academia), com um registro por dia.
- **Sequência:** dias seguidos em que um hábito foi registrado. A de estudo conta os dias com algum entregável marcado (ou o hábito `estudo`).
- **Dia de estudo:** o que a `semana-NN.md` pede num dia (objetivo, entregáveis, leitura, inglês). Entregáveis e leitura são marcados no arquivo; o inglês é marcado pelo carimbo do hábito.
- **Plano:** o roadmap e as semanas de estudo, guardados no banco como documentos Markdown.
- **Card:** objeto no quadro, com tipo, posição, tamanho, ordem, cor, travamento e conteúdo.
- **Quadro:** o mural livre onde os cards ficam.
- **Câmera:** posição e zoom de quem está olhando o quadro; é do aparelho, não do quadro.
- **XP / Nível:** pontuação calculada dos eventos.
- **Ator:** quem gerou um evento: `eduardo`, `claude`, `hermes` ou `sistema`.
- **Evento:** fato registrado, nunca alterado nem apagado.
- **Projeção:** tabela de leitura calculada a partir dos eventos.
- **Pedido de confirmação:** ação de um agente (mudar prazo, descartar) que só vale depois de aprovada no card Agentes. Estados: pendente, aprovado, negado. No código, `Request`.
- **Token de agente:** credencial de um agente (`claude` ou `hermes`) com escopos `ler`, `escrever` e `confirmar`; guardado só como hash e revogável.
- **Sessão de estudo:** tempo de trabalho no repositório de estudo registrado pelo hook do Claude Code (minutos, repositório, commits). Marca o hábito `estudo` do dia.
- **Desfazer ação de agente:** compensar, pelo quadro, um evento feito por agente, enquanto ele for o último do seu item.
