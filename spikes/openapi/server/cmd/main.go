package main

import (
	"log"
	"net/http"

	server "area/spikes/openapi"
	"area/spikes/openapi/api"
)

func main() {
	log.Fatal(http.ListenAndServe("127.0.0.1:18090", api.Handler(api.NewStrictHandler(server.Server{}, nil))))
}
