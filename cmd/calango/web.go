package main

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
)

// webEnvVar liga o cliente Web servido pelo daemon (#204).
const webEnvVar = "CALANGO_WEB"

// webEnabled decides se o daemon serve o cliente Web.
//
// Por padrão, só quando o daemon escuta no loopback: o Web foi desenhado para uma
// terminação TLS com proxy na frente (DEV/WEB_PILOTO.md), e um nó exposto na rede não
// deve publicar a tela de login sem essa decisão explícita. Quem quiser servir o Web em
// outro endereço define CALANGO_WEB=1 (ou true/yes), assumindo o proxy e o TLS.
func webEnabled(addr string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(webEnvVar))) {
	case "", "0", "false", "no":
	case "1", "true", "yes":
		return true, nil
	default:
		return false, fmt.Errorf("%s: use 1/true/yes para ligar o cliente Web", webEnvVar)
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false, fmt.Errorf("%s: %w", webEnvVar, err)
	}
	if host == "" {
		return false, nil
	}
	addrPort, err := netip.ParseAddr(host)
	if err != nil {
		return false, nil
	}
	return addrPort.IsLoopback(), nil
}
