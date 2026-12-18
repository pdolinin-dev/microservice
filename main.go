package main

import (
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"

	"highload-service/handlers"
	"highload-service/services"
)

func newRouter() *mux.Router {
	router := mux.NewRouter()
	users := handlers.NewUserHandler(services.NewUserService())
	users.RegisterRoutes(router)
	return router
}

func main() {
	server := &http.Server{
		Addr:              ":8080",
		Handler:           newRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("HTTP server listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
