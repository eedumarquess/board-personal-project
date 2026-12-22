# 0017. O Tocador usa o Spotify pela tela, e o login fica no servidor

Status: aceito (2026-12-22).

## Contexto

O Eduardo quer ouvir as playlists dele num card com a cara do quadro. O player embutido do Spotify é um iframe fechado, sem como estilizar. Com Premium, o Web Playback SDK toca no navegador e deixa a interface por nossa conta.

## Decisão

- A tela toca pelo SDK e usa a Web API para listar e para controlar outros aparelhos, sem passar pela API do quadro.
- O servidor guarda a conta: login por Authorization Code com PKCE (sem client secret) e renovação. À tela vai só o token de acesso, que dura uma hora. Assim um login vale para o PC e o celular, e só um lugar troca o token de renovação.
- O login fica em `spotify.json`, ao lado do banco. Não vai para o SQLite porque entraria nas cópias diárias, nem para as preferências porque elas vão para a tela.
- Tocar música não gera evento nem EXP, e não há ferramenta no MCP. A playlist escolhida é conteúdo do card; o volume é preferência de tela.
- Capa inteira, sem nada por cima, e o ícone do Spotify com link: são exigências da marca.

## Consequências

O navegador só toca em `localhost` ou HTTPS; no celular, pela rede Tailscale, isso pede `tailscale serve`. Sem HTTPS, o card continua como controle remoto. Quem alcança o quadro controla a música da conta, o mesmo nível de confiança do ADR 0007. O Spotify encerra a autorização 180 dias depois do login, e aí é preciso conectar de novo. O SDK não entrega o áudio, então as barras do visor são enfeite.

## Alternativa descartada

MP3 em pasta própria: som de verdade nas barras e nenhuma dependência, mas sem as playlists.
