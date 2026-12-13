package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Nvnvgh/screen-manager/internal/auth"
	"github.com/Nvnvgh/screen-manager/internal/screen"
)

type server struct {
	users auth.Users
	store *screen.Store
}

func New(users auth.Users, store *screen.Store) http.Handler {
	s := server{users: users, store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/register", s.register)
	mux.HandleFunc("GET /api/v1/layouts/{slug}", s.published)

	mux.HandleFunc("GET /api/v1/screens", s.editor(s.list))
	mux.HandleFunc("POST /api/v1/screens", s.editor(s.create))
	mux.HandleFunc("GET /api/v1/screens/{id}", s.editor(s.get))
	mux.HandleFunc("GET /api/v1/screens/{id}/versions", s.editor(s.versions))
	mux.HandleFunc("PUT /api/v1/screens/{id}", s.editor(s.edit))
	mux.HandleFunc("POST /api/v1/screens/{id}/publish", s.editor(s.publish))
	mux.HandleFunc("POST /api/v1/screens/{id}/restore/{version}", s.editor(s.restore))
	mux.HandleFunc("DELETE /api/v1/screens/{id}", s.editor(s.remove))
	return mux
}

func (s server) editor(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if !ok {
			fail(w, auth.ErrUnauthorized)
			return
		}
		owner, err := s.users.Check(r.Context(), username, password)
		if err != nil {
			fail(w, err)
			return
		}
		next(w, r, owner)
	}
}

func (s server) register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.users.Register(r.Context(), req.Username, req.Password); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return false
	}
	return true
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("encode response", "error", err)
	}
}

func etag(revision int64) string {
	return strconv.Quote(strconv.FormatInt(revision, 10))
}

var errMissingRevision = errors.New("If-Match header required")

func fail(w http.ResponseWriter, err error) {
	var status int
	switch {
	case errors.Is(err, auth.ErrInvalid), errors.Is(err, screen.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, auth.ErrUnauthorized):
		w.Header().Set("WWW-Authenticate", `Basic realm="screens"`)
		status = http.StatusUnauthorized
	case errors.Is(err, screen.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, screen.ErrSlugTaken), errors.Is(err, auth.ErrTaken):
		status = http.StatusConflict
	case errors.Is(err, screen.ErrConflict):
		status = http.StatusPreconditionFailed
	case errors.Is(err, errMissingRevision):
		status = http.StatusPreconditionRequired
	default:
		slog.Error("request failed", "error", err)
		status = http.StatusInternalServerError
		err = errors.New("internal server error")
	}
	send(w, status, map[string]string{"error": err.Error()})
}
