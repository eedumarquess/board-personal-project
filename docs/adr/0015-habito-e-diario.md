# 0015. Hábito é diário

Status: aceito (2026-12-22).

## Contexto

O card Hábitos deixa o Eduardo cadastrar rotinas e marcar cada dia. A evolução é uma porcentagem, e para calcular é preciso saber em que dias cada hábito era esperado. Rotinas como academia podem ter dias de descanso, o que pediria uma meta por semana.

## Decisão

- Todo hábito é diário: um registro por dia, sem meta semanal nem dias de folga.
- Todo dia conta a partir do cadastro, ou do primeiro dia marcado, se for antes. Dia sem marca é dia não feito.
- Hoje só entra na conta depois de marcado, porque o dia ainda não acabou.
- A evolução considera os hábitos que estão na lista. Os arquivados guardam os dias, mas saem dos gráficos.

## Consequências

Sequência, mapa de calor, consistência por semana e mês contra mês usam a mesma regra, e o cadastro é só um nome. Uma rotina de três vezes por semana fica perto de 43% mesmo quando cumprida; ela funciona melhor como tarefa, ou reescrita como algo diário ("me mexer"). Tirar um hábito da lista muda as porcentagens de semanas passadas.

## Alternativa descartada

Meta por semana em cada hábito: daria conta do descanso, mas a sequência passaria a ter duas regras (dias e semanas) e o cadastro ganharia um campo a mais.
