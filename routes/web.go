package routes

import (
	"net/http"

	"route-maneuvers/app/http/controllers"
)

func Web() http.Handler {
	c := controllers.New()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/maneuvers/health", c.Health)
	mux.HandleFunc("POST /api/maneuvers", c.Maneuvers)
	return mux
}
