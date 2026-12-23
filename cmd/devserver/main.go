// Command devserver shows the window of NabuClean in a browser, with the real engine behind it.
// It is only for building and testing the app and listens on this computer alone.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"path"
	"sync"

	"nabuclean/internal/engine"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:7788", "address")
	ui := flag.String("ui", "ui/dist", "built interface")
	dir := flag.String("data", "data", "folder of the engine")
	flag.Parse()

	var mu sync.Mutex
	ears := map[chan []byte]bool{}
	e := engine.New(*dir, func(ev engine.Event) {
		b, err := json.Marshal(ev)
		if err != nil {
			log.Print(err)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for c := range ears {
			select {
			case c <- b:
			default:
				if ev.Type != "progress" { // an end must arrive
					go func() { c <- b }()
				}
			}
		}
	})

	http.HandleFunc("POST /api/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 32<<20))
		method := path.Base(r.URL.Path)
		var res any
		var err error
		switch method {
		case "Ready", "WindowMax":
			res = struct{}{}
		case "Elevate", "PickFolder":
			err = fmt.Errorf("%s works only in the app", method)
		default:
			res, err = e.Call(method, body)
		}
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})
	http.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		c := make(chan []byte, 256)
		mu.Lock()
		ears[c] = true
		mu.Unlock()
		defer func() { mu.Lock(); delete(ears, c); mu.Unlock() }()
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		for {
			select {
			case b := <-c:
				fmt.Fprintf(w, "data: %s\n\n", b)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	http.Handle("GET /", http.FileServer(http.Dir(*ui)))
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Print("listening on ", l.Addr())
	log.Fatal(http.Serve(l, nil))
}
