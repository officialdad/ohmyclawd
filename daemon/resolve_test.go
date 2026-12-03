package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A Linux daemon must resolve a ".local" name that the system resolver (NSS)
// resolves. The pure Go resolver sends unicast DNS and fails with
// "server misbehaving". The oracle is getent, which is independent of Go.
func TestResolvesNSSLocalName(t *testing.T) {
	if _, err := exec.LookPath("getent"); err != nil {
		t.Skip("getent not available")
	}
	host, err := os.Hostname()
	if err != nil {
		t.Skip("no hostname")
	}
	name := strings.SplitN(host, ".", 2)[0] + ".local"
	if err := exec.Command("getent", "hosts", name).Run(); err != nil {
		t.Skipf("system resolver cannot resolve %s", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := net.DefaultResolver.LookupHost(ctx, name); err != nil {
		t.Fatalf("lookup %s: %v", name, err)
	}
}
