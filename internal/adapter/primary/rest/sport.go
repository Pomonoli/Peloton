package rest

import (
	"net/http"
	"strings"

	"github.com/opencairn-org/cairn-core/internal/domain"
	"github.com/opencairn-org/cairn-core/internal/port"
)

// WithSportScope applies the requested sport to the entire read, including
// its facets and aggregates. It does not authorize access to any data.
func WithSportScope(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/cairn.v1.GearService/") &&
			path != "/cairn.v1.StatsService/GetStats" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "X-Peloton-Sport")
		values, requested := r.URL.Query()["sport"]
		if !requested {
			values = r.Header.Values("X-Peloton-Sport")
			requested = len(values) != 0
		}
		if !requested {
			next.ServeHTTP(w, r)
			return
		}
		if len(values) != 1 || (values[0] != string(domain.ActivityTypeRide) && values[0] != string(domain.ActivityTypeRun)) {
			http.Error(w, "invalid sport", http.StatusBadRequest)
			return
		}
		next.ServeHTTP(w, r.WithContext(port.WithSport(r.Context(), domain.ActivityType(values[0]))))
	})
}
