package main

import "testing"

func TestWebEnabledFollowsTheListenAddress(t *testing.T) {
	t.Setenv(webEnvVar, "")
	if on, err := webEnabled("127.0.0.1:7317"); err != nil || !on {
		t.Fatalf("loopback = %v (err %v), want enabled", on, err)
	}
	if on, err := webEnabled("[::1]:7317"); err != nil || !on {
		t.Fatalf("ipv6 loopback = %v (err %v), want enabled", on, err)
	}
	// Um nó exposto na rede não serve o cliente Web sem a decisão explícita: o Web
	// espera um proxy com TLS na frente (DEV/WEB_PILOTO.md).
	if on, err := webEnabled("0.0.0.0:7317"); err != nil || on {
		t.Fatalf("public address = %v (err %v), want disabled", on, err)
	}
	if on, err := webEnabled(":7317"); err != nil || on {
		t.Fatalf("empty host = %v (err %v), want disabled", on, err)
	}
}

func TestWebEnabledHonoursTheExplicitOptIn(t *testing.T) {
	t.Setenv(webEnvVar, "1")
	if on, err := webEnabled("0.0.0.0:7317"); err != nil || !on {
		t.Fatalf("opt-in = %v (err %v), want enabled", on, err)
	}
	t.Setenv(webEnvVar, "maybe")
	if _, err := webEnabled("127.0.0.1:7317"); err == nil {
		t.Fatal("invalid value was accepted")
	}
}
