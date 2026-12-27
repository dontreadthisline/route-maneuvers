package bootstrap

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"route-maneuvers/config"
	"route-maneuvers/routes"
)

func Serve(ctx context.Context, cfg config.Config) error {
	server := &http.Server{
		Addr: cfg.Listen, Handler: routes.Web(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("route-maneuvers listening on %s", cfg.Listen)
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			return err
		}
		if err := <-stopped; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
