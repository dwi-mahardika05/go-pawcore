package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"
)

// Server wraps the HTTP server so the lifecycle manager can start and stop it.
type Server struct {
	srv               *http.Server
	certFile, keyFile string
}

func NewServer(r Router, addr string) *Server {
	var h http.Handler = r
	return &Server{srv: &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}}
}

// UseTLS makes Serve use HTTPS when both files are given. Restart to load a renewed certificate.
func (s *Server) UseTLS(certFile, keyFile string) { s.certFile, s.keyFile = certFile, keyFile }

// Serve blocks until the server stops and returns nil after a graceful shutdown.
func (s *Server) Serve() error {
	log.Printf("http server listening on %s", s.srv.Addr)
	serve := s.srv.ListenAndServe
	if s.certFile != "" || s.keyFile != "" {
		serve = func() error { return s.srv.ListenAndServeTLS(s.certFile, s.keyFile) }
	}
	if err := serve(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown waits for in-flight requests, then force-closes when ctx expires.
// Hijacked connections (WebSocket) are not tracked by net/http and are closed with the process.
func (s *Server) Shutdown(ctx context.Context) error {
	err := s.srv.Shutdown(ctx)
	if err != nil {
		_ = s.srv.Close()
	}
	return err
}
