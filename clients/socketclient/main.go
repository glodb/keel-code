// Serves the HTML Socket.IO test client on http://localhost:3000
//
// Usage:
//   go run ./clients/socketclient
//
// Then open http://localhost:3000 and start WEBSOCKETSERVICE on port 8090.
package main

import (
	"log"
	"net/http"
)

func main() {
	fs := http.FileServer(http.Dir("."))
	http.Handle("/", fs)
	addr := ":3000"
	log.Printf("Socket test client UI at http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
