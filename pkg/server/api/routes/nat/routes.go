package nat

import "github.com/go-chi/chi/v5"

func Routes(r chi.Router) {
	r.Get("/api/nat/config", GetSettings)
	r.Put("/api/nat/config", PutSettings)
	r.Get("/api/nat", List)
	r.Put("/api/nat", Replace)
}
