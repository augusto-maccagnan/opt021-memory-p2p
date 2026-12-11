/*
Rotina Principal

Descrição.: Loop prinicpal do Peer. Permite criar um Host ou conectar-se a um Host existente, e enviar comandos para o jogo de memória.
Autor.....: Augusto Maccagnna Mendes
Criado em.: 08/12/2026
*/
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"memory-p2p/internal/network"
)

// Função principal do Peer. Recebe os parâmetros de linha de comando para configuração
func main() {
	name := flag.String("name", "Jogador", "Nome do jogador")
	port := flag.String("port", "9000", "Porta TCP local")
	hostAddr := flag.String("host", "", "Endereço do Super-Peer (ex: localhost:9000). Vazio = criar sala como Host")
	flag.Parse()

	isHost := *hostAddr == ""
	id := fmt.Sprintf("%s-%s", *name, *port)
	localAddr := "127.0.0.1:" + *port
	peer := network.NewPeer(id, *name, localAddr, isHost)

	// Todos os peers escutam TCP para poderem virar Host em caso de falha
	if err := peer.StartServer(); err != nil {
		panic(err)
	}

	if isHost {
		fmt.Println("Sala criada como HOST! Comandos: start | flip <indice> | quit")
	} else {
		if err := peer.ConnectToHost(*hostAddr); err != nil {
			panic(err)
		}
		fmt.Println("Conectado ao Host! Comandos: flip <indice> | quit")
	}

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		if err := scanner.Err(); err != nil {
			fmt.Println("Erro ao ler entrada:", err)
			continue
		}
		parts := strings.Fields(scanner.Text())
		if len(parts) == 0 {
			continue
		}

		switch parts[0] {
		case "start":
			peer.StartGame()
		case "flip":
			if len(parts) < 2 {
				fmt.Println("Uso: flip <indice>")
				continue
			}
			idx, err := strconv.Atoi(parts[1])
			if err != nil {
				fmt.Println("Índice inválido.")
				continue
			}
			peer.SendFlip(idx)
		case "quit":
			os.Exit(0)
		default:
			fmt.Println("Comando desconhecido. Use: start, flip <indice>, quit")
		}
	}
}
