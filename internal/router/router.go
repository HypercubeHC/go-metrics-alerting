package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/handler"
)

func NewRouter(gaugeStorage, counterStorage handler.Repository, db handler.Pinger) http.Handler {
	router := chi.NewRouter()

	router.Route("/", func(router chi.Router) {
		router.Post("/update", handler.UpdatePostHandler(gaugeStorage, counterStorage))
		router.Route("/update", func(router chi.Router) {
			router.Post("/", handler.UpdatePostHandler(gaugeStorage, counterStorage))
			router.Post("/gauge/{name}/{value}", handler.GaugePostHandler(gaugeStorage))
			router.Post("/counter/{name}/{value}", handler.CounterPostHandler(counterStorage))
			router.Post("/{another_type}/{name}/{value}", handler.FailPostHandler())
		})
		router.Post("/updates", handler.MetricsBatchUpdatePostHandler(gaugeStorage, counterStorage))
		router.Route("/updates", func(router chi.Router) {
			router.Post("/", handler.MetricsBatchUpdatePostHandler(gaugeStorage, counterStorage))
		})
		router.Post("/value", handler.ValuePostHandler(gaugeStorage, counterStorage))
		router.Route("/value", func(router chi.Router) {
			router.Post("/", handler.ValuePostHandler(gaugeStorage, counterStorage))
			router.Get("/gauge/{name}", handler.GaugeGetHandler(gaugeStorage))
			router.Get("/counter/{name}", handler.CounterGetHandler(counterStorage))
		})
		router.Post("/", handler.FailPostHandler())
		router.Get("/", handler.GetAllMetricsHandler(gaugeStorage, counterStorage))
		router.Get("/ping", handler.PingDatabaseGetHandler(db))
	})

	return router
}
