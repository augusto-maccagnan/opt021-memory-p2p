# Jogo da Memória P2P

Trabalho da disciplina de Sistemas Distribuídos (UTFPR - Campo Mourão).

É um jogo da memória para um grupo de jogadores. Um jogador cria a sala e vira o **Host**, e os outros entram nela. Se o Host cair no meio da partida, os jogadores que sobraram elegem um novo Host e o jogo continua de onde parou.

## Equipe

- Augusto Maccagnna Mendes
- Victórya Carolina Guimarães da Luz

## Tecnologias

- **Go**: linguagem do peer
- **Sockets TCP**: comunicação entre os peers, com mensagens em JSON
- **WebSocket** ([gorilla/websocket](https://github.com/gorilla/websocket)): comunicação entre o peer e o navegador
- **HTML, CSS e JavaScript**: interface

## Arquitetura

Todos os jogadores rodam o mesmo programa (peer). Um deles faz o papel de Host (também chamado de Super-Peer no código): ele valida as jogadas, controla a vez e envia o estado do jogo para os outros.

```
 navegador            navegador            navegador
     | WebSocket          | WebSocket          | WebSocket
  Peer B  ---- TCP ---- Peer A (Host) ---- TCP ---- Peer C
```

- Cada peer guarda uma cópia completa do estado (cartas, pontos, vez e lista de jogadores). Por isso qualquer um pode virar Host.
- Todos os peers já ficam escutando em uma porta TCP, mesmo sem ser Host.
- Cada navegador conversa só com o peer da própria máquina.

### Organização do código

| Arquivo | O que faz |
|---|---|
| `cmd/peer/main.go` | Lê os parâmetros e os comandos do terminal |
| `internal/game/board.go` | Cartas e tabuleiro |
| `internal/game/state.go` | Estado do jogo, jogadores e vez |
| `internal/protocol/messages.go` | Mensagens trocadas entre os peers |
| `internal/network/peer.go` | Dados do peer e regras da jogada |
| `internal/network/tcp_server.go` | Lado Host: recebe conexões e envia o estado |
| `internal/network/tcp_client.go` | Lado cliente: conecta no Host e envia jogadas |
| `internal/network/election.go` | Eleição do novo Host |
| `internal/web/ws_server.go` | Serve a página e o WebSocket |
| `web/` | Página HTML |

## Protocolo

As mensagens entre os peers são JSON, uma por linha, sobre TCP:

```json
{"type": "FLIP_CARD", "sender_id": "Beto-127.0.0.1:9001", "payload": {"card_index": 3}}
```

| Mensagem | Direção | Payload | Uso |
|---|---|---|---|
| `JOIN` | peer → Host | `name`, `tcp_addr` | Entrar na sala |
| `FLIP_CARD` | peer → Host | `card_index` | Virar uma carta |
| `STATE_SYNC` | Host → peers | estado completo do jogo | Enviada a cada mudança |
| `ERROR` | Host → peer | `message` | Jogada inválida ou fora da vez |
| `RECONNECT` | peer → novo Host | nenhum | Voltar para o jogo depois da eleição |

Entre o navegador e o peer (WebSocket em `/ws`):

- navegador → peer: `{"action": "start"}` ou `{"action": "flip", "index": 3}`
- peer → navegador: `{"my_id": ..., "state": ...}` ou `{"my_id": ..., "error": ...}`. As cartas fechadas vão sem o valor.

## Fluxos principais

### Entrar na sala e iniciar

1. O primeiro peer abre sem informar um Host e cria a sala.
2. Os outros conectam no endereço dele e enviam `JOIN`.
3. O Host adiciona o jogador e envia `STATE_SYNC` para todos.
4. O Host inicia a partida: embaralha as cartas e envia o estado.

### Jogada

1. O jogador clica em uma carta e o peer dele envia `FLIP_CARD` para o Host.
2. O Host confere se é a vez do jogador e se a carta pode ser virada.
3. Se formar par, o jogador ganha 1 ponto e joga de novo. Se errar, as cartas ficam abertas por 2 segundos e a vez passa.
4. A cada mudança o Host envia `STATE_SYNC` para todos.

### Queda do Host e eleição

1. Os peers percebem a queda quando a conexão TCP com o Host fecha.
2. Cada um remove o Host antigo da lista. O novo Host é o **primeiro jogador que sobrou**, por ordem de entrada. Como a lista é igual em todos, todos escolhem o mesmo.
3. O eleito assume com a cópia do estado que já tinha, e os outros enviam `RECONNECT` para ele.
4. Se o eleito também caiu, os peers passam para o próximo da lista depois de 3 tentativas.
5. Depois de 5 segundos, o novo Host remove quem não reconectou.

## Interface

A página mostra o último evento, de quem é a vez, o tabuleiro 4x4 e a pontuação. O botão "Iniciar partida" só aparece para o Host.

Também dá para jogar pelo terminal com os comandos `start` (só Host), `flip <indice>` e `quit`.

## Como executar

É preciso ter o [Go](https://go.dev/dl/) 1.27.2 ou mais novo. Rode os comandos na pasta raiz do projeto, um em cada terminal.

```bash

go run ./cmd/peer
go run ./cmd/peer -web 8081 (especificar outro servidor local caso seja utilizado na memsa máquina)
```

Depois abra no navegador a página de cada um: http://localhost:8080 (padrão), http://localhost:8081, http://localhost:8082...
Conforme definido pelo flag `-web`

Informe o Nome do jogador no campo.

Busque salas já existentes na rede local.
Caso tenham disponíveis é possível entrar em uma sala já existente.

Criar sala para jogar.

Iniciar partida.

Para testar a eleição, como Host, clique em `Sair da sala`, feche o terminal, ou digite `quit` nele durante a partida.

### Em máquinas diferentes

Não é necessário informar a porta para web, pois estão rodando em locais diferentes. O firewall precisa liberar a porta TCP:

```bash
go run ./cmd/peer
```

| Parâmetro | Padrão | Descrição |
|---|---|---|
| `-name` | Jogador | Nome do jogador |
| `-ip` | 127.0.0.1 | IP desta máquina |
| `-port` | 9000 | Porta TCP do peer |
| `-web` | 8080 | Porta da página |
| `-host` | vazio | Endereço do Host. Vazio cria uma sala nova |

## Limitações

- A eleição considera que o Host realmente caiu. Se só a rede de um jogador falhar, ele pode se separar do grupo e precisará entrar na sala novamente.
- Se a máquina do Host perder a rede sem fechar a conexão, a queda pode demorar para ser percebida.
- Quem sai da partida perde os pontos e não volta para o mesmo lugar.