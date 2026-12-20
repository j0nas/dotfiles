// Command stationary controls the Windows desktop from a Mac on the same network.
//
//	stationary wake    turn it on (wake-on-LAN) and wait until it can take work
//
// If that turned it on, it also starts the task there that shuts it down again once
// the work is over and nobody uses it (stationary/idle-off.ps1). A machine that was
// on already is left alone.
//
// Waking needs the same LAN, "Wake on Magic Packet" in Windows (stationary/setup.sh
// sets it) and the firmware's power-on by PCI-E. Windows then signs in by itself and
// starts WSL and the T3 Code server in it (stationary/WSL-Ubuntu-Keepalive.xml).
//
// The addresses are private: the "stationary" entry of ~/.claude/secrets/schedules.json,
// {"user": "...", "hosts": ["name.local", "ip"], "key": "~/.ssh/key", "mac": "aa:bb:..."},
// shared with the schedules command.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	sshPort = "22"
	timeout = 3 * time.Minute
	resend  = 10 * time.Second
	signIn  = 3 * time.Minute

	idleTask = "Stationary-Idle-Off"
)

type machine struct {
	User  string   `json:"user"`
	Key   string   `json:"key"`
	Hosts []string `json:"hosts"`
	MAC   string   `json:"mac"`
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != "wake" {
		fmt.Fprintln(os.Stderr, "usage: stationary wake")
		os.Exit(2)
	}
	if err := wake(); err != nil {
		fmt.Fprintln(os.Stderr, "stationary:", err)
		os.Exit(1)
	}
}

func wake() error {
	m, err := load()
	if err != nil {
		return err
	}
	if m.answering() != "" {
		fmt.Println("already on")
		return nil
	}
	mac, err := net.ParseMAC(m.MAC)
	if err != nil {
		return fmt.Errorf("no usable \"mac\" in schedules.json: %w", err)
	}
	start := time.Now()
	for time.Since(start) < timeout {
		if err := send(packet(mac)); err != nil {
			return err
		}
		for next := time.Now().Add(resend); time.Now().Before(next); time.Sleep(time.Second) {
			if h := m.answering(); h != "" {
				fmt.Printf("on after %d s\n", int(time.Since(start).Seconds()))
				return m.offWhenIdle(h)
			}
		}
	}
	return fmt.Errorf("no answer after %s: it may be unplugged, on another network, or not set to wake", timeout)
}

func load() (machine, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return machine{}, err
	}
	b, err := os.ReadFile(filepath.Join(home, ".claude/secrets/schedules.json"))
	if err != nil {
		return machine{}, fmt.Errorf("this Mac has no access to the desktop: %w", err)
	}
	var c struct {
		Stationary machine `json:"stationary"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return machine{}, err
	}
	return c.Stationary, nil
}

// offWhenIdle starts the task that shuts the machine down after use. The task runs in
// the owner's session, so it can't start before Windows has signed in.
func (m machine) offWhenIdle(host string) error {
	key := m.Key
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(key, "~/") {
		key = filepath.Join(home, key[2:])
	}
	ssh := func(cmd string) string {
		out, _ := exec.Command("ssh", "-i", key, "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", m.User+"@"+host, cmd).Output()
		return string(out)
	}
	for start := time.Now(); time.Since(start) < signIn; time.Sleep(5 * time.Second) {
		ssh("schtasks /run /tn " + idleTask)
		time.Sleep(2 * time.Second)
		if strings.Contains(ssh("schtasks /query /fo csv /nh /tn "+idleTask), `"Running"`) {
			fmt.Println("Windows has signed in; T3 Code is starting. It shuts down by itself once unused")
			return nil
		}
	}
	return fmt.Errorf("it is on, but %s didn't start, so it will stay on: tell its owner", idleTask)
}

// answering returns the first of the machine's addresses that accepts SSH, or "".
func (m machine) answering() string {
	res := make(chan string, len(m.Hosts))
	for _, h := range m.Hosts {
		go func() {
			c, err := net.DialTimeout("tcp", net.JoinHostPort(h, sshPort), 2*time.Second)
			if err != nil {
				res <- ""
				return
			}
			c.Close()
			res <- h
		}()
	}
	for range m.Hosts {
		if h := <-res; h != "" {
			return h
		}
	}
	return ""
}

// packet is the wake-on-LAN payload: six 0xFF bytes, then the address 16 times.
func packet(mac net.HardwareAddr) []byte {
	return append(bytes.Repeat([]byte{0xFF}, 6), bytes.Repeat(mac, 16)...)
}

// send broadcasts on every IPv4 network this Mac is on. 255.255.255.255 alone leaves
// by one interface, which may be the wrong one with both Wi-Fi and Ethernet up.
func send(p []byte) error {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	var sent bool
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || n.IP.IsLoopback() {
			continue
		}
		b := broadcast(n)
		c, err := net.Dial("udp4", net.JoinHostPort(b.String(), "9"))
		if err != nil {
			continue
		}
		if _, err := c.Write(p); err == nil {
			sent = true
		}
		c.Close()
	}
	if !sent {
		return fmt.Errorf("couldn't send the wake packet on any network")
	}
	return nil
}

func broadcast(n *net.IPNet) net.IP {
	ip := n.IP.To4()
	b := make(net.IP, len(ip))
	for i := range ip {
		b[i] = ip[i] | ^n.Mask[len(n.Mask)-len(ip)+i]
	}
	return b
}
