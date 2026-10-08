package weighing

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"pengepul.local/backend/internal/platform/dbgen"
)

func (s Service) Register(mux *http.ServeMux) {
	mux.Handle("/v1/weighing/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || len(token) < 32 || len(token) > 256 {
			replyError(w, &Fault{"UNAUTHORIZED", "Hubungkan ulang perangkat melalui pengelola."})
			return
		}
		scope, err := s.Authenticate(r.Context(), token)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				replyError(w, &Fault{"UNAUTHORIZED", "Akses perangkat tidak tersedia. Hubungi pengelola."})
			} else {
				replyError(w, err)
			}
			return
		}
		q := dbgen.New(s.Pool)
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/weighing/bootstrap":
			reply(w, 200, scope)
		case r.Method == "POST" && r.URL.Path == "/v1/weighing/operations":
			r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			var op Operation
			if err := decoder.Decode(&op); err != nil {
				replyError(w, invalid("Permintaan tidak valid atau terlalu besar."))
				return
			}
			if err := decoder.Decode(&struct{}{}); err != io.EOF {
				replyError(w, invalid("Permintaan tidak valid."))
				return
			}
			result, err := s.Apply(r.Context(), scope, op)
			if err != nil {
				replyError(w, err)
				return
			}
			reply(w, 200, result)
		case r.Method == "GET" && r.URL.Path == "/v1/weighing/catalog":
			after := r.URL.Query().Get("after")
			if after == "" {
				after = "00000000-0000-0000-0000-000000000000"
			} else if !ValidID(after) {
				replyError(w, invalid("Penanda halaman tidak valid."))
				return
			}
			rows, err := q.ListWeighingCatalog(r.Context(), dbgen.ListWeighingCatalogParams{BusinessID: UUID(scope.BusinessID), AfterID: UUID(after)})
			if err != nil {
				replyError(w, err)
				return
			}
			reply(w, 200, rows)
		case r.Method == "GET" && r.URL.Path == "/v1/weighing/sessions":
			after := r.URL.Query().Get("after")
			if after == "" {
				after = "00000000-0000-0000-0000-000000000000"
			} else if !ValidID(after) {
				replyError(w, invalid("Penanda halaman tidak valid."))
				return
			}
			rows, err := q.ListWeighingSessions(r.Context(), dbgen.ListWeighingSessionsParams{BusinessID: UUID(scope.BusinessID), AfterID: UUID(after)})
			if err != nil {
				replyError(w, err)
				return
			}
			reply(w, 200, rows)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v1/weighing/sessions/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/weighing/sessions/")
			if !ValidID(id) {
				replyError(w, invalid("Identitas sesi tidak valid."))
				return
			}
			result, err := s.Snapshot(r.Context(), scope, id)
			if err != nil {
				replyError(w, err)
				return
			}
			reply(w, 200, result)
		default:
			http.NotFound(w, r)
		}
	}))
}
func reply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func replyError(w http.ResponseWriter, err error) {
	code, message, status := "UNAVAILABLE", "Data tetap aman di HP. Pengiriman akan dicoba lagi.", 500
	var f *Fault
	if errors.As(err, &f) {
		code, message = f.Code, f.Message
		switch code {
		case "UNAUTHORIZED":
			status = 401
		case "FORBIDDEN":
			status = 403
		case "CONFLICT", "DEPENDENCY":
			status = 409
		default:
			status = 422
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		code, message, status = "NOT_FOUND", "Data tidak ditemukan.", 404
	}
	reply(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
