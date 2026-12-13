package network

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	DiscoveryPort = 9999
	discoverMagic = "MEMORY_P2P_DISCOVER"
)

// RoomInfo descreve uma sala encontrada na rede local.
type RoomInfo struct {
	HostName     string `json:"host_name"`
	TCPAddr      string `json:"tcp_addr"`
	PlayersCount int    `json:"players_count"`
	Status       string `json:"status"`
}

// GetLocalLANIP retorna o IPv4 da rede local, priorizando 192.168.*.*.
func GetLocalLANIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}

	var fallback string
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() {
			continue
		}
		ipv4 := ipNet.IP.To4()
		if ipv4 == nil {
			continue
		}
		ipStr := ipv4.String()
		if strings.HasPrefix(ipStr, "192.168.") {
			return ipStr
		}
		if fallback == "" {
			fallback = ipStr
		}
	}
	if fallback != "" {
		return fallback
	}
	return "127.0.0.1"
}

// StartDiscoveryResponder faz o Host escutar broadcasts UDP na porta 9999
// e responder com os dados da sala.
func (p *Peer) StartDiscoveryResponder() {
	// addr := &net.UDPAddr{IP: net.IPv4zero, Port: DiscoveryPort}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: DiscoveryPort})
	if err != nil {
		fmt.Printf("[REDE] Aviso: descoberta UDP indisponível na porta %d: %v\n", DiscoveryPort, err)
		return
	}

	fmt.Println("[REDE] Descoberta UDP ativa em", conn.LocalAddr().String())

	go func() {
		defer conn.Close()
		buf := make([]byte, 512)
		for {
			n, remoteAddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}

			fmt.Printf("From %s: %s\n", remoteAddr.String(), string(buf[:n]))

			if strings.TrimSpace(string(buf[:n])) != discoverMagic {
				fmt.Println("[REDE] Ignorando pacote UDP inválido de", remoteAddr.String())
				continue
			}

			fmt.Println("[REDE] Descoberta UDP recebida de", remoteAddr.String())

			p.mu.Lock()
			if !p.IsHost || p.state == nil {
				p.mu.Unlock()
				continue
			}
			info := RoomInfo{
				HostName:     p.Name,
				TCPAddr:      p.TCPAddr,
				PlayersCount: len(p.state.Players),
				Status:       p.state.Status,
			}
			p.mu.Unlock()

			if data, err := json.Marshal(info); err == nil {
				_, _ = conn.WriteToUDP(data, remoteAddr)
			}
		}
	}()
}

// ScanRooms envia um UDP Broadcast na rede local (192.168.*.*) e coleta as respostas.
func ScanRooms(timeout time.Duration) []RoomInfo {

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(GetLocalLANIP()), Port: 0})
	if err != nil {
		return []RoomInfo{}
	}
	defer conn.Close()

	// // Broadcast para a rede local e loopback (facilita testes na mesma máquina)
	_, err = conn.WriteToUDP([]byte(discoverMagic), &net.UDPAddr{IP: net.IPv4bcast, Port: DiscoveryPort})
	if err != nil {
		fmt.Println("[REDE] Erro ao enviar broadcast UDP:", err)
	}
	_, err = conn.WriteToUDP([]byte(discoverMagic), &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: DiscoveryPort})
	if err != nil {
		fmt.Println("[REDE] Erro ao enviar broadcast UDP:", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	seen := make(map[string]bool)
	rooms := make([]RoomInfo, 0)
	buf := make([]byte, 1024)

	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		var info RoomInfo
		if err := json.Unmarshal(buf[:n], &info); err == nil && !seen[info.TCPAddr] {
			seen[info.TCPAddr] = true
			rooms = append(rooms, info)
		}
	}
	return rooms
}
