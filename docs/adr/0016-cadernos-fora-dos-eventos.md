# 0016. Os cadernos ficam fora dos eventos

Status: aceito (2026-12-22).

## Contexto

Os cadernos (o Diário e os que o Eduardo criar) guardam texto íntimo, uma página por dia, gravado sozinho enquanto ele escreve. No log de eventos (ADR 0004), cada gravação ficaria para sempre com o texto inteiro, apagar uma frase não a apagaria de verdade, e a atividade é lida pelos agentes.

## Decisão

- Tabelas `notebooks` e `notebook_pages` (caderno, dia, texto, versão), sem eventos, como as preferências (ADR 0014).
- A versão continua valendo: quem gravou sobre uma página que mudou recebe conflito, e a tela junta os dois textos.
- Nem o texto nem os nomes dos cadernos aparecem na atividade ou no MCP.
- Guardar um caderno tira do cabeçalho com as páginas, e criar outro com o mesmo nome traz ele de volta. Excluir apaga o caderno e as páginas, sem desfazer, e só com o nome escrito para confirmar.

## Consequências

Apagar o texto de uma página, ou excluir um caderno, apaga do banco, mas as cópias diárias o guardam por até 14 dias. Não há histórico de versões de uma página; para recuperar algo, só a cópia do dia anterior. Um agente que precise ler um caderno vai exigir uma decisão nova, com escopo próprio.

## Alternativa descartada

Um evento por gravação: daria histórico e desfazer, ao custo de guardar para sempre o que foi apagado.
