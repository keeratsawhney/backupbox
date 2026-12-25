// Command cloudfake is the stand-in for OneDrive, Google Drive and Dropbox, for the page test (tests/cloud.e2e.js).
// It prints its address for BBX_CLOUD_TEST. GET /approve stands for the person who types the code in. Never on the box.
package main

import (
	"fmt"
	"net/http"

	"bbxd/internal/cloud/cloudtest"
)

func main() {
	f := cloudtest.New()
	fmt.Println(f.URL)
	http.HandleFunc("/approve", func(w http.ResponseWriter, _ *http.Request) {
		f.Set(func(f *cloudtest.Fake) { f.Approved = true })
	})
	http.HandleFunc("/files", func(w http.ResponseWriter, _ *http.Request) {
		for n, d := range f.Snapshot() {
			fmt.Fprintln(w, n, len(d))
		}
	})
	if err := http.ListenAndServe("127.0.0.1:18155", nil); err != nil {
		panic(err)
	}
}
