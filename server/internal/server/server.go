package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	c "github.com/JValtteri/note-light/server/internal/config"
)

func Server() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer stop()

	c.LoadConfig(c.CONFIG_FILE)
	mux := http.NewServeMux() // Init server mux
	setupHandlers(mux)
	go start(newServer(mux, c.CONFIG.SERVER_PORT))

	<-ctx.Done() // Wait for Ctrl+C or other stop signal
}

func setupHandlers(mux *http.ServeMux) {
	fileHandler(mux, "/css/", "/css")
	fileHandler(mux, "/js/", "/js")
	fileHandler(mux, "/img/", "/img")
	fileHandler(mux, "/assets/", "/assets")
	fileHandler(mux, "/", "")
}

func fileHandler(mux *http.ServeMux, route string, filePath string) {
	fileDir := fmt.Sprintf("%s%s", c.CONFIG.SOURCE_DIR, filePath)
	fileServer := http.FileServer(http.Dir(fileDir))
	mux.Handle(route, http.StripPrefix(route, fileServer)) // Strip the route prefix and attach the file server
}

func start(srv *http.Server) {
	log.Println("Server UP")
	if c.CONFIG.ENABLE_TLS {
		err := startTLS(srv)
		log.Fatal(err)
	} else {
		err := startNonTLS(srv)
		log.Fatal(err)
	}
}

func startTLS(srv *http.Server) error {
	err := srv.ListenAndServeTLS(
		c.CONFIG.CERT_FILE,
		c.CONFIG.PRIVATE_KEY_FILE,
	)
	return err
}

func startNonTLS(srv *http.Server) error {
	err := srv.ListenAndServe()
	return err
}

func newServer(mux *http.ServeMux, port string) *http.Server {
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%v", port),
		Handler:      mux,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 3 * time.Second,
		IdleTimeout:  5 * time.Second,
		ErrorLog:     nil, // nil = uses standard log package
	}
	return srv
}
