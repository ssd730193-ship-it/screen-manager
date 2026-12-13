package api

import (
	"net/http"
	"strconv"

	"github.com/Nvnvgh/screen-manager/internal/screen"
)

func (s server) create(w http.ResponseWriter, r *http.Request, owner string) {
	var req struct {
		Slug       string             `json:"slug"`
		Components []screen.Component `json:"components"`
	}
	if !decode(w, r, &req) {
		return
	}
	draft, err := screen.New(owner, req.Slug, req.Components)
	if err == nil {
		err = s.store.Create(r.Context(), draft)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/screens/"+draft.ID)
	w.Header().Set("ETag", etag(draft.Revision))
	send(w, http.StatusCreated, draft)
}

func (s server) list(w http.ResponseWriter, r *http.Request, owner string) {
	list, err := s.store.List(r.Context(), owner, r.URL.Query().Get("after"))
	if err != nil {
		fail(w, err)
		return
	}
	send(w, http.StatusOK, list)
}

func (s server) get(w http.ResponseWriter, r *http.Request, owner string) {
	draft, err := s.store.Get(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("ETag", etag(draft.Revision))
	send(w, http.StatusOK, draft)
}

func (s server) versions(w http.ResponseWriter, r *http.Request, owner string) {
	draft, err := s.store.Get(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	send(w, http.StatusOK, draft.Versions)
}

func (s server) published(w http.ResponseWriter, r *http.Request) {
	v, err := s.store.Published(r.Context(), r.PathValue("slug"))
	if err != nil {
		fail(w, err)
		return
	}
	send(w, http.StatusOK, v)
}

func (s server) editable(r *http.Request, owner string) (*screen.Screen, error) {
	expected := r.Header.Get("If-Match")
	if expected == "" {
		return nil, errMissingRevision
	}
	draft, err := s.store.Get(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if expected != etag(draft.Revision) {
		return nil, screen.ErrConflict
	}
	return draft, nil
}

func (s server) change(w http.ResponseWriter, r *http.Request, owner string, apply func(*screen.Screen) error) {
	draft, err := s.editable(r, owner)
	if err == nil {
		err = apply(draft)
	}
	if err == nil {
		err = s.store.Save(r.Context(), draft)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("ETag", etag(draft.Revision))
	send(w, http.StatusOK, draft)
}

func (s server) edit(w http.ResponseWriter, r *http.Request, owner string) {
	var req struct {
		Components []screen.Component `json:"components"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.change(w, r, owner, func(d *screen.Screen) error {
		return d.Edit(req.Components)
	})
}

func (s server) publish(w http.ResponseWriter, r *http.Request, owner string) {
	s.change(w, r, owner, func(d *screen.Screen) error {
		d.Publish()
		return nil
	})
}

func (s server) restore(w http.ResponseWriter, r *http.Request, owner string) {
	number, err := strconv.ParseInt(r.PathValue("version"), 10, 64)
	if err != nil || number < 1 {
		fail(w, screen.ErrNotFound)
		return
	}
	s.change(w, r, owner, func(d *screen.Screen) error {
		return d.Restore(number)
	})
}

func (s server) remove(w http.ResponseWriter, r *http.Request, owner string) {
	draft, err := s.editable(r, owner)
	if err == nil {
		err = s.store.Delete(r.Context(), draft)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
