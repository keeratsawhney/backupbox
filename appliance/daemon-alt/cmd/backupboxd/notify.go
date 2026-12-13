package main

import (
	"log"
	"net"
	"os"
	"strings"
)

// notifyReady tells systemd (Type=notify) that the daemon is serving, and
// logs the uptime so boot time can be measured from the journal.
func notifyReady() {
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			log.Printf("ready at uptime %ss", f[0])
		}
	}
	sock := os.Getenv("NOTIFY_SOCKET")
	if sock == "" {
		return
	}
	c, err := net.Dial("unixgram", sock)
	if err != nil {
		return
	}
	defer c.Close()
	c.Write([]byte("READY=1"))
}
