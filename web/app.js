const ws = new WebSocket("ws://" + location.host + "/ws");

const inicio = document.getElementById("inicio");
const jogo = document.getElementById("jogo");
const nome = document.getElementById("nome");
const salas = document.getElementById("salas");
const enderecoManual = document.getElementById("endereco-manual");

const evento = document.getElementById("evento");
const vez = document.getElementById("vez");
const iniciar = document.getElementById("iniciar");
const tabuleiro = document.getElementById("tabuleiro");
const jogadores = document.getElementById("jogadores");
const erro = document.getElementById("erro");
const sair = document.getElementById("sair");

document.getElementById("criar").onclick = function () {
  erro.textContent = "";
  ws.send(JSON.stringify({ action: "create", name: nome.value.trim() }));
};

document.getElementById("buscar").onclick = function () {
  erro.textContent = "";
  salas.innerHTML = "<li>Buscando salas na rede local...</li>";
  ws.send(JSON.stringify({ action: "scan" }));
};

document.getElementById("entrar-manual").onclick = function () {
  erro.textContent = "";
  ws.send(JSON.stringify({
    action: "join",
    name: nome.value.trim(),
    host_addr: enderecoManual.value.trim()
  }));
};

iniciar.onclick = function () {
  ws.send(JSON.stringify({ action: "start" }));
};

sair.onclick = function () {
  ws.send(JSON.stringify({ action: "leave" }));
};

ws.onmessage = function (e) {
  const msg = JSON.parse(e.data);
  if (msg.left) {
    erro.textContent = "";
    tabuleiro.innerHTML = "";
    jogadores.innerHTML = "";
    jogo.hidden = true;
    inicio.hidden = false;
    return;
  }
  if (msg.error) {
    erro.textContent = msg.error;
    return;
  }
  if (msg.rooms !== undefined) {
    desenharSalas(msg.rooms);
    return;
  }
  if (msg.state) {
    erro.textContent = "";
    inicio.hidden = true;
    jogo.hidden = false;
    desenhar(msg.state, msg.my_id);
  }
};

ws.onclose = function () {
  erro.textContent = "Conexão com o peer local perdida.";
};

function desenharSalas(lista) {
  salas.innerHTML = "";
  if (lista.length === 0) {
    salas.innerHTML = "<li>Nenhuma sala encontrada na rede local.</li>";
    return;
  }
  for (const sala of lista) {
    const item = document.createElement("li");
    item.className = "sala";
    item.textContent = sala.host_name + " (" + sala.tcp_addr + ") - " + sala.players_count + " jog. ";

    const btn = document.createElement("button");
    btn.textContent = "Entrar";
    btn.onclick = function () {
      ws.send(JSON.stringify({
        action: "join",
        name: nome.value.trim(),
        host_addr: sala.tcp_addr
      }));
    };
    item.appendChild(btn);
    salas.appendChild(item);
  }
}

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
  for (const carta of estado.cards || []) {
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