package main

import (
	"fmt"
	"io"
)

// localCommands lists the subcommands main answers itself, without the HTTP API client.
var localCommands = map[string]bool{"remote-provision": true, "print-token": true, "usage-pending": true, "healthcheck": true}

const usageText = `uso: calango [comando]

Sem comando, inicia o daemon: abre a pasta de dados, atualiza o banco e atende a API.

Comandos no próprio computador:
  remote-provision  cria ou lê a identidade e mostra os dados públicos de cadastro
  print-token     mostra o token local (trate como senha)
  usage-pending   lista consumos ainda sem confirmação
  healthcheck     confere se o daemon responde

Comandos que falam com o daemon em execução:
  agents list                      lista os agentes
  conversations list [--q texto]   lista as conversas
  ask             envia uma mensagem a um agente
  run             consulta, espera ou para uma execução
  pairing-code    gera o código para outro dispositivo entrar
  mcp-control     serve as ferramentas de controle por MCP

  help            mostra esta ajuda
`

// answerWithoutDaemon handles help and refuses what is not a command. Only a call without
// arguments may start the daemon, because starting it migrates the database.
func answerWithoutDaemon(args []string, stdout, stderr io.Writer) (code int, done bool) {
	if len(args) > 1 && args[0] == "remote-provision" {
		fmt.Fprintln(stderr, "remote-provision não aceita argumentos")
		return exitError, true
	}
	if len(args) == 0 || localCommands[args[0]] || headlessCommands[args[0]] {
		return exitOK, false
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return exitOK, true
	}
	fmt.Fprintf(stderr, "calango: comando desconhecido: %q\n\n%s", args[0], usageText)
	return exitError, true
}
