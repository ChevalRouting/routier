package reports

import "github.com/go-chi/chi/v5"

func Routes(r chi.Router) {
	r.Get("/api/reports", List)
	r.Get("/api/reports/watches", Watches)
	r.Get("/api/reports/{id}", Get)
	r.Get("/api/reports/{id}/email", Email)
	r.Post("/api/reports/{id}/send", Send)
	r.Post("/api/reports/generate", Generate)
	r.Post("/api/notifications/test", TestMail)
}
