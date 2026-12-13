package main

import (
	"flag"
	"fmt"

	"memory-p2p/internal/web"
)

func main() {
	webPort := flag.String("web", "8080", "Porta da interface web")
	flag.Parse()

	// url := "http://localhost:" + *webPort
	// openBrowser(url)

	webServer := web.NewServer()
	if err := webServer.Start(*webPort); err != nil {
		fmt.Println("[WEB] Erro ao iniciar a interface web:", err)
	}
}

// func openBrowser(url string) {
// 	var cmd *exec.Cmd
// 	switch runtime.GOOS {
// 	case "windows":
// 		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
// 	case "darwin":
// 		cmd = exec.Command("open", url)
// 	default:
// 		cmd = exec.Command("xdg-open", url)
// 	}
// 	_ = cmd.Start()
// }
