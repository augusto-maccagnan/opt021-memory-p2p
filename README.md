# Jogo da Memória P2P

Trabalho da disciplina de Sistemas Distribuídos (UTFPR - Campo Mourão).

## Ideia

Este trabalho é um jogo da memória para um grupo de jogadores pela rede. 
- Um jogador cria a sala e vira o **Host**, e os outros entram nela;
- Se o Host cair no meio da partida, os jogadores que sobraram elegem um novo Host e o jogo continua de onde parou;
- Quem acerta o par ganha 1 ponto e pode jogar novamente;
- Quem erra passa a vez.

## Equipe

- Augusto Maccagnna Mendes
- Victórya Carolina Guimarães da Luz

## Relação com conteúdos da Disciplina

- Comunicação entre processos
  - Uso de sockets (TPC/UDP)
- Tolerância à falhas
  - Replicação de estado
  - Eleição de novo host

## Tecnologias

- **Go**: linguagem do peer
- **Sockets TCP**: comunicação entre os peers, com mensagens em JSON
- **UDP broadcast**: busca de salas na rede local
- **WebSocket** ([gorilla/websocket](https://github.com/gorilla/websocket)): comunicação entre o peer e o navegador
- **HTML, CSS e JavaScript**: interface

## Arquitetura

Todos os jogadores rodam o mesmo programa (peer). Um deles faz o papel de Host (também chamado de Super-Peer no código): ele valida as jogadas, controla a vez e envia o estado do jogo para os outros.

![Arquitetura: cada navegador fala com o peer da própria máquina por WebSocket, e os peers falam com o Host por TCP](docs/arquitetura.png)

- Cada peer guarda uma cópia completa do estado (cartas, pontos, vez e lista de jogadores). Por isso qualquer um pode virar Host.
- Todos os peers já ficam escutando em uma porta TCP, mesmo sem ser Host. A porta é escolhida pelo sistema.
- O Host também escuta na porta UDP 9999 para responder a quem está procurando salas.
- Cada navegador conversa só com o peer da própria máquina.

### Organização do código

| Arquivo | O que faz |
|---|---|
| `cmd/peer/main.go` | Lê a porta da página e inicia o servidor web |
| `internal/game/board.go` | Cartas e tabuleiro |
| `internal/game/state.go` | Estado do jogo, jogadores e vez |
| `internal/protocol/messages.go` | Mensagens trocadas entre os peers |
| `internal/network/peer.go` | Dados do peer e regras da jogada |
| `internal/network/tcp_server.go` | Lado Host: recebe conexões e envia o estado |
| `internal/network/tcp_client.go` | Lado cliente: conecta no Host e envia jogadas |
| `internal/network/discovery.go` | Busca de salas na rede local por UDP |
| `internal/network/election.go` | Eleição do novo Host |
| `internal/web/ws_server.go` | Serve a página, recebe os comandos dela e cria o peer |
| `web/` | Página HTML |

## Protocolo

As mensagens entre os peers são JSON, uma por linha, sobre TCP:

```json
{"type": "FLIP_CARD", "sender_id": "Beto-4821", "payload": {"card_index": 3}}
```

| Mensagem | Direção | Payload | Uso |
|---|---|---|---|
| `JOIN` | peer → Host | `name`, `tcp_addr` | Entrar na sala |
| `FLIP_CARD` | peer → Host | `card_index` | Virar uma carta |
| `STATE_SYNC` | Host → peers | estado completo do jogo | Enviada a cada mudança |
| `ERROR` | Host → peer | `message` | Jogada inválida ou fora da vez |
| `RECONNECT` | peer → novo Host | nenhum | Voltar para o jogo depois da eleição |

### Busca de salas (UDP)

Quem procura envia o texto `MEMORY_P2P_DISCOVER` por broadcast para a porta UDP 9999. Cada Host responde com os dados da sua sala:

```json
{"host_name": "Ana", "tcp_addr": "192.168.0.10:52344", "players_count": 1, "status": "LOBBY"}
```

### Navegador e peer (WebSocket em `/ws`)

O navegador envia:

| Ação | Campos | Uso |
|---|---|---|
| `scan` | nenhum | Buscar salas |
| `create` | `name` | Criar uma sala |
| `join` | `name`, `host_addr` | Entrar em uma sala |
| `start` | nenhum | Iniciar a partida (só Host) |
| `flip` | `index` | Virar uma carta |
| `leave` | nenhum | Sair da sala |

O peer responde com `state` (estado do jogo, com as cartas fechadas sem o valor), `rooms` (salas encontradas), `left` (saiu da sala) ou `error`.

## Fluxos principais

### Entrar na sala e iniciar

1. Um jogador clica em "Criar sala" e o peer dele vira o Host.
2. Os outros clicam em "Buscar salas". O peer envia o broadcast UDP e mostra as salas que responderem em 1,5 segundo.
3. Ao escolher uma sala, o peer conecta por TCP no Host e envia `JOIN`.
4. O Host adiciona o jogador e envia `STATE_SYNC` para todos.
5. O Host inicia a partida: embaralha as cartas e envia o estado.

### Jogada

1. O jogador clica em uma carta e o peer dele envia `FLIP_CARD` para o Host.
2. O Host confere se é a vez do jogador e se a carta pode ser virada.
3. Se formar par, o jogador ganha 1 ponto e joga de novo. Se errar, as cartas ficam abertas por 2 segundos e a vez passa.
4. A cada mudança o Host envia `STATE_SYNC` para todos.

### Queda do Host e eleição

1. Os peers percebem a queda quando a conexão TCP com o Host fecha. Isso vale também quando o Host clica em "Sair da sala".
2. Cada um remove o Host antigo da lista. O novo Host é o **primeiro jogador que sobrou**, por ordem de entrada. Como a lista é igual em todos, todos escolhem o mesmo.
3. O eleito assume com a cópia do estado que já tinha, passa a responder às buscas de salas, e os outros enviam `RECONNECT` para ele.
4. Se o eleito também caiu, os peers passam para o próximo da lista depois de 3 tentativas.
5. Depois de 5 segundos, o novo Host remove quem não reconectou.

## Interface

- **Tela inicial:** campo para o nome, botões "Criar sala" e "Buscar salas", a lista de salas encontradas e um campo para digitar o endereço (`IP:porta`) manualmente.
- **Tela do jogo:** último evento, de quem é a vez, tabuleiro 4x4 e pontuação. O botão "Iniciar partida" só aparece para o Host, e "Sair da sala" aparece para todos.

O terminal só mostra o andamento do jogo. Todos os comandos são feitos pela página.

## Como executar

É preciso ter o [Go](https://go.dev/dl/) 1.27.2 ou mais novo. Rode os comandos na pasta raiz do projeto.

```bash
go run ./cmd/peer
```

Depois abra http://localhost:8080 no navegador.

1. Digite o seu nome.
2. Um jogador clica em **Criar sala**.
3. Os outros clicam em **Buscar salas** e depois em **Entrar**.
4. O Host clica em **Iniciar partida**.

Para testar a eleição, o Host clica em **Sair da sala** ou fecha o terminal (Ctrl+C) durante a partida.

### Na mesma máquina

Abra um terminal para cada jogador, com uma porta de página diferente em cada um:

```bash
go run ./cmd/peer -web 8080
go run ./cmd/peer -web 8081
go run ./cmd/peer -web 8082
```

As páginas ficam em http://localhost:8080, http://localhost:8081 e http://localhost:8082.

### Em máquinas diferentes

As máquinas precisam estar na mesma rede local. O firewall precisa permitir o programa, porque ele usa a porta UDP 9999 e uma porta TCP que muda a cada sala.

Se a busca não encontrar a sala, digite o endereço do Host manualmente. Ele aparece no terminal do Host, na linha `[REDE] Escutando TCP em ...`.

| Parâmetro | Padrão | Descrição |
|---|---|---|
| `-web` | 8080 | Porta da página |

## Limitações

- Só uma sala por máquina aparece na busca, porque a porta UDP 9999 é fixa. As outras podem ser acessadas pelo endereço.
- A eleição considera que o Host realmente caiu. Se só a rede de um jogador falhar, ele pode se separar do grupo e precisará entrar na sala novamente.
- Se a máquina do Host perder a rede sem fechar a conexão, a queda pode demorar para ser percebida.
- Quem sai da partida perde os pontos e não volta para o mesmo lugar.