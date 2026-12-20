package main

import (
	"bytes"
	"net"
	"testing"
)

func TestPacket(t *testing.T) {
	mac, _ := net.ParseMAC("01:02:03:04:05:06")
	p := packet(mac)
	if len(p) != 102 {
		t.Fatalf("got %d bytes, want 102", len(p))
	}
	if !bytes.Equal(p[:6], []byte{255, 255, 255, 255, 255, 255}) || !bytes.Equal(p[6:12], mac) || !bytes.Equal(p[96:], mac) {
		t.Errorf("got % x", p)
	}
}

func TestBroadcast(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.50.7/24": "192.168.50.255",
		"10.1.2.3/20":     "10.1.15.255",
	} {
		ip, n, _ := net.ParseCIDR(in)
		n.IP = ip
		if got := broadcast(n).String(); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}
