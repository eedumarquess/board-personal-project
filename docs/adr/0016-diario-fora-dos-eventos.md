# 0016. O diário fica fora dos eventos

Status: aceito (2026-12-22).

## Contexto

O diário guarda texto íntimo, uma página por dia, gravado sozinho enquanto o Eduardo escreve. No log de eventos (ADR 0004), cada gravação ficaria para sempre com o texto inteiro, apagar uma frase não a apagaria de verdade, e a atividade é lida pelos agentes.

## Decisão

- Uma tabela `diary` com dia, texto e versão, sem eventos, como as preferências (ADR 0014).
- A versão continua valendo: quem gravou sobre uma página que mudou recebe conflito, e a tela junta os dois textos.
- O diário não aparece na atividade nem tem ferramenta no MCP.

## Consequências

Apagar uma página apaga o texto do banco, mas as cópias diárias o guardam por até 14 dias. Não há histórico de versões de uma página; para recuperar algo, só a cópia do dia anterior. Um agente que precise ler o diário vai exigir uma decisão nova, com escopo próprio.

## Alternativa descartada

Um evento por gravação: daria histórico e desfazer, ao custo de guardar para sempre o que foi apagado.
