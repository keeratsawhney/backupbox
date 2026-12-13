package api

import (
	"net"
	"net/http"
	"strings"
)

// Captive wraps h for the hotspot's port-80 listener: any request whose Host
// is not the device itself (connectivity checks such as
// connectivitycheck.gstatic.com or captive.apple.com, or any URL typed while
// on the hotspot) is redirected to the setup page.
func Captive(h http.Handler, ip, hostname string) http.Handler {
	own := map[string]bool{ip: true, hostname: true, hostname + ".local": true, "backupbox.local": true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if hh, _, err := net.SplitHostPort(host); err == nil {
			host = hh
		}
		if !own[strings.ToLower(host)] {
			http.Redirect(w, r, "http://"+ip+"/", http.StatusFound)
			return
		}
		h.ServeHTTP(w, r)
	})
}
