package ingestion

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/biostream/biostream/pkg/domain"
	"github.com/biostream/biostream/pkg/httpx"
	"github.com/biostream/biostream/pkg/store"
	"github.com/go-chi/chi/v5"
)

// Handler exposes the ingestion HTTP API.
type Handler struct{ svc *Service }

// NewHandler builds the HTTP handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes mounts the public API on r.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/v1/samples", func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Get("/{id}", h.get)
		r.Get("/{id}/result", h.result)
	})
}

type sampleView struct {
	domain.Sample
	Progress   float64    `json:"progress"`
	ShardStats shardStats `json:"shard_stats"`
}

type shardStats struct {
	Total     int `json:"total"`
	Pending   int `json:"pending"`
	Running   int `json:"running"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	ref := r.URL.Query().Get("ref")
	defer r.Body.Close()

	sample, err := h.svc.Create(r.Context(), name, ref, r.Body)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, sample)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	samples, err := h.svc.List(r.Context(), limit)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"samples": samples})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	sample, shards, err := h.svc.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "sample not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sampleView{
		Sample:     *sample,
		Progress:   domain.SampleProgress(shards),
		ShardStats: computeStats(shards),
	})
}

func (h *Handler) result(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	url, err := h.svc.ResultURL(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "sample not found")
		return
	case errors.Is(err, ErrNotReady):
		httpx.WriteError(w, http.StatusConflict, "result not ready")
		return
	case err != nil:
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if r.URL.Query().Get("redirect") == "1" {
		http.Redirect(w, r, url, http.StatusFound)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": url})
}

func computeStats(shards []domain.Shard) shardStats {
	st := shardStats{Total: len(shards)}
	for _, s := range shards {
		switch s.Status {
		case domain.ShardPending:
			st.Pending++
		case domain.ShardRunning:
			st.Running++
		case domain.ShardCompleted:
			st.Completed++
		case domain.ShardFailed:
			st.Failed++
		}
	}
	return st
}
