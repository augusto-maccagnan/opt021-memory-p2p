// Conecta no peer que está rodando nesta máquina
const ws = new WebSocket("ws://" + location.host + "/ws");

const evento = document.getElementById("evento");
const vez = document.getElementById("vez");
const iniciar = document.getElementById("iniciar");
const tabuleiro = document.getElementById("tabuleiro");
const jogadores = document.getElementById("jogadores");
const erro = document.getElementById("erro");

iniciar.onclick = function () {
  ws.send(JSON.stringify({ action: "start" }));
};

ws.onmessage = function (e) {
  const msg = JSON.parse(e.data);
  if (msg.error) {
    erro.textContent = msg.error;
    return;
  }
  erro.textContent = "";
  desenhar(msg.state, msg.my_id);
};

ws.onclose = function () {
  erro.textContent = "Conexão com o peer local perdida.";
};

// Redesenha a tela inteira a cada estado recebido
function desenhar(estado, meuId) {
  const jogando = estado.status === "PLAYING";
  const jogadorAtual = estado.players[estado.turn_index];
  const minhaVez = jogando && jogadorAtual.id === meuId;

  evento.textContent = estado.last_event;
  iniciar.hidden = jogando || estado.host_id !== meuId;

  if (minhaVez) {
    vez.textContent = "Sua vez!";
  } else if (jogando) {
    vez.textContent = "Vez de " + jogadorAtual.name;
  } else if (estado.status === "LOBBY") {
    vez.textContent = "Esperando o host iniciar a partida";
  } else {
    vez.textContent = "Partida encerrada";
  }

  tabuleiro.innerHTML = "";
  for (const carta of estado.cards) {
    const botao = document.createElement("button");
    botao.className = "carta";
    botao.textContent = carta.value || "?";
    if (carta.matched) {
      botao.classList.add("par");
    } else if (carta.flipped) {
      botao.classList.add("virada");
    }
    botao.disabled = !minhaVez || carta.flipped || carta.matched;
    botao.onclick = function () {
      ws.send(JSON.stringify({ action: "flip", index: carta.index }));
    };
    tabuleiro.appendChild(botao);
  }

  jogadores.innerHTML = "";
  for (const jogador of estado.players) {
    const item = document.createElement("li");
    item.textContent = jogador.name + ": " + jogador.score + " ponto(s)";
    if (jogador.id === estado.host_id) {
      item.textContent += " [HOST]";
    }
    if (jogando && jogador.id === jogadorAtual.id) {
      item.className = "atual";
    }
    jogadores.appendChild(item);
  }
}
