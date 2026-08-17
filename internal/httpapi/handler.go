package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"germplasm-service/internal/domain"
	"germplasm-service/internal/service"
)

type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) http.Handler {
	return &Handler{svc: svc}
}

func pathID(path, prefix, suffix string) (string, bool) {
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		return "", false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
	return id, id != "" && !strings.Contains(id, "/")
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && path == "/freezers":
		h.createFreezer(w, r)
	case r.Method == http.MethodGet && path == "/freezers":
		h.listFreezers(w, r)
	case r.Method == http.MethodPost && path == "/storage-positions":
		h.createStoragePosition(w, r)
	case r.Method == http.MethodGet && path == "/storage-positions":
		h.listStoragePositions(w, r)
	case r.Method == http.MethodPost && path == "/batches":
		h.createBatch(w, r)
	case r.Method == http.MethodGet && path == "/batches":
		h.listBatches(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/batches/") && strings.HasSuffix(path, "/viability-tests"):
		h.listViabilityTests(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/batches/"):
		h.getBatch(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/place"):
		h.placeBatch(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/viability-tests"):
		h.addViabilityTest(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/rotation-plans"):
		h.createRotationPlan(w, r)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/rotation-plans/") && strings.HasSuffix(path, "/execute"):
		h.executeRotationPlan(w, r)
	case r.Method == http.MethodGet && path == "/risk-items":
		h.listRiskItems(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrPreconditionFailed):
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func decodeJSON(r *http.Request, dst interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

func (h *Handler) createFreezer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Zone string `json:"zone"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	f, err := h.svc.CreateFreezer(req.ID, req.Name, req.Zone)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (h *Handler) listFreezers(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListFreezers()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) createStoragePosition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID        string `json:"id"`
		FreezerID string `json:"freezer_id"`
		Label     string `json:"label"`
		Capacity  int    `json:"capacity"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	p, err := h.svc.CreateStoragePosition(req.ID, req.FreezerID, req.Label, req.Capacity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) listStoragePositions(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListStoragePositions()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) createBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID           string `json:"id"`
		Species      string `json:"species"`
		RequiredZone string `json:"required_zone"`
		Quantity     int    `json:"quantity"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	b, err := h.svc.CreateBatch(req.ID, req.Species, req.RequiredZone, req.Quantity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (h *Handler) listBatches(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListBatches()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) getBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/batches/", "")
	if !ok {
		writeError(w, domain.ErrNotFound)
		return
	}
	b, err := h.svc.GetBatch(id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) placeBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/batches/", "/place")
	if !ok {
		writeError(w, domain.ErrNotFound)
		return
	}
	var req struct {
		StorageID string `json:"storage_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	if err := h.svc.PlaceBatch(id, req.StorageID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "placed"})
}

func (h *Handler) addViabilityTest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/batches/", "/viability-tests")
	if !ok {
		writeError(w, domain.ErrNotFound)
		return
	}
	var req struct {
		SampleCount   int     `json:"sample_count"`
		ConsumedCount int     `json:"consumed_count"`
		RetainedCount int     `json:"retained_count"`
		Viability     float64 `json:"viability"`
		Notes         string  `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	v, err := h.svc.AddViabilityTest(id, req.SampleCount, req.ConsumedCount, req.RetainedCount, req.Viability, req.Notes)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (h *Handler) listViabilityTests(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/batches/", "/viability-tests")
	if !ok {
		writeError(w, domain.ErrNotFound)
		return
	}
	// 该查询仅用于测试和调试
	tests, err := h.svc.ListViabilityTestsByBatch(id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tests)
}

func (h *Handler) createRotationPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/batches/", "/rotation-plans")
	if !ok {
		writeError(w, domain.ErrNotFound)
		return
	}
	var req struct {
		TargetStorageID string    `json:"target_storage_id"`
		PlannedAt       time.Time `json:"planned_at"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	rp, err := h.svc.CreateRotationPlan(id, req.TargetStorageID, req.PlannedAt)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rp)
}

func (h *Handler) executeRotationPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/rotation-plans/", "/execute")
	if !ok {
		writeError(w, domain.ErrNotFound)
		return
	}
	if err := h.svc.ExecuteRotationPlan(id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "completed"})
}

func (h *Handler) listRiskItems(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListRiskItems()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}
