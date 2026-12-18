# 0011. Quadro livre próprio, portado do mockup

Status: aceito (2026-12-17).

## Contexto

O mockup aprovado é um mural em que os cards são movidos, redimensionados e sobrepostos à vontade.

## Decisão

Canvas próprio em React com Pointer Events. Posição, tamanho e ordem ficam no servidor; câmera e zoom ficam no aparelho.

## Consequências

Controle total e visual sob medida (jogo pixelado + cortiça). Toque, teclado e desempenho são responsabilidade nossa.

## Alternativa descartada

`react-grid-layout`: prende os cards numa grade. tldraw: traz a própria interface e licença; React Flow é voltado a diagramas de nós.
