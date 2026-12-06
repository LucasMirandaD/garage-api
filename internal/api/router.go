package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/LucasMirandaD/garage-api/internal/expensesync"
	"github.com/LucasMirandaD/garage-api/internal/repo"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Server struct {
	store       *repo.Store
	expenseSync *expensesync.Client
}

func NewServer(store *repo.Store, syncClient *expensesync.Client) *Server {
	return &Server{store: store, expenseSync: syncClient}
}

func (s *Server) Router(mcpHandler http.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(corsMiddleware)

	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"service":   "garage-api",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	if mcpHandler != nil {
		r.Handle("/api/mcp", mcpHandler)
	}

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/vehicles", s.listVehicles)
		r.Post("/vehicles", s.createVehicle)
		r.Get("/vehicles/{id}", s.getVehicle)
		r.Patch("/vehicles/{id}", s.updateVehicle)
		r.Delete("/vehicles/{id}", s.deleteVehicle)
		r.Get("/vehicles/{id}/summary", s.getVehicleSummary)

		r.Get("/vehicles/{id}/odometer", s.listOdometer)
		r.Post("/vehicles/{id}/odometer", s.logOdometer)

		r.Get("/vehicles/{id}/maintenances", s.listMaintenances)
		r.Post("/vehicles/{id}/maintenances", s.createMaintenance)

		r.Get("/vehicles/{id}/fuel", s.listFuelLogs)
		r.Post("/vehicles/{id}/fuel", s.createFuelLog)

		r.Get("/vehicles/{id}/reminders", s.listVehicleReminders)
		r.Post("/vehicles/{id}/reminders", s.createReminder)

		r.Get("/vehicles/{id}/supplies", s.listSupplies)
		r.Post("/vehicles/{id}/supplies", s.createSupply)

		r.Get("/reminders/upcoming", s.listUpcomingReminders)
		r.Post("/reminders/{remId}/complete", s.completeReminder)
	})

	return r
}

func (s *Server) listVehicles(w http.ResponseWriter, r *http.Request) {
	inc := r.URL.Query().Get("include_archived") == "true"
	items, err := s.store.ListVehicles(r.Context(), inc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createVehicle(w http.ResponseWriter, r *http.Request) {
	var in repo.CreateVehicleInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if in.Make == "" || in.Model == "" || in.Year <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("make, model, and year are required"))
		return
	}
	v, err := s.store.CreateVehicle(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) getVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	v, err := s.store.GetVehicle(r.Context(), id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) updateVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var in repo.CreateVehicleInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	v, err := s.store.UpdateVehicle(r.Context(), id, in)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) deleteVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	if err := s.store.DeleteVehicle(r.Context(), id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) getVehicleSummary(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	sum, err := s.store.GetVehicleSummary(r.Context(), id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) listOdometer(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListOdometer(r.Context(), id, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) logOdometer(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var in struct {
		ReadingKm  int    `json:"reading_km"`
		RecordedAt string `json:"recorded_at"`
		Source     string `json:"source"`
		Notes      string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ReadingKm < 0 {
		writeErr(w, http.StatusBadRequest, errors.New("valid reading_km is required"))
		return
	}
	item, err := s.store.LogOdometer(r.Context(), id, in.ReadingKm, in.RecordedAt, in.Source, in.Notes)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) listMaintenances(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListMaintenances(r.Context(), id, r.URL.Query().Get("type"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var in repo.CreateMaintenanceInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Title == "" {
		writeErr(w, http.StatusBadRequest, errors.New("title is required"))
		return
	}
	linkedID := ""
	if in.SyncExpense && in.Cost > 0 && s.expenseSync != nil {
		v, _ := s.store.GetVehicle(r.Context(), id)
		vName := "Vehículo"
		if v != nil {
			vName = v.Name
		}
		merchant := in.ShopName
		if merchant == "" {
			merchant = vName
		}
		date := in.ServiceDate
		if date == "" {
			date = time.Now().Format("2006-01-02")
		}
		expID, syncErr := s.expenseSync.CreateExpense(r.Context(), expensesync.SyncRequest{
			Description:         fmt.Sprintf("%s — %s", vName, in.Title),
			MerchantName:        merchant,
			TotalAmount:         in.Cost,
			Currency:            in.Currency,
			ExpenseDate:         date,
			PaymentMethod:       in.PaymentMethod,
			Scope:               in.Scope,
			Category:            "TRANSPORTE",
			PaperlessDocumentID: in.PaperlessDocID,
			Metadata:            map[string]any{"source_service": "garage-api", "vehicle_id": id, "record_type": in.RecordType},
		})
		if syncErr == nil {
			linkedID = expID
		}
	}
	item, err := s.store.CreateMaintenance(r.Context(), id, in, linkedID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) listFuelLogs(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListFuelLogs(r.Context(), id, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createFuelLog(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var in repo.CreateFuelInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Liters <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("liters > 0 is required"))
		return
	}
	linkedID := ""
	if in.SyncExpense && in.TotalCost > 0 && s.expenseSync != nil {
		v, _ := s.store.GetVehicle(r.Context(), id)
		vName := "Vehículo"
		if v != nil {
			vName = v.Name
		}
		station := in.StationName
		if station == "" {
			station = "Estación de servicio"
		}
		date := in.FillDate
		if date == "" {
			date = time.Now().Format("2006-01-02")
		}
		expID, syncErr := s.expenseSync.CreateExpense(r.Context(), expensesync.SyncRequest{
			Description:   fmt.Sprintf("Combustible %s (%.1f L)", vName, in.Liters),
			MerchantName:  station,
			TotalAmount:   in.TotalCost,
			Currency:      in.Currency,
			ExpenseDate:   date,
			PaymentMethod: in.PaymentMethod,
			Scope:         in.Scope,
			Category:      "TRANSPORTE",
			Metadata:      map[string]any{"source_service": "garage-api", "vehicle_id": id, "liters": in.Liters},
		})
		if syncErr == nil {
			linkedID = expID
		}
	}
	item, err := s.store.CreateFuelLog(r.Context(), id, in, linkedID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) listVehicleReminders(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	inc := r.URL.Query().Get("include_done") == "true"
	items, err := s.store.ListReminders(r.Context(), id, inc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) listUpcomingReminders(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListReminders(r.Context(), "", false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createReminder(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var in repo.CreateReminderInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Title == "" {
		writeErr(w, http.StatusBadRequest, errors.New("title is required"))
		return
	}
	item, err := s.store.CreateReminder(r.Context(), id, in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) completeReminder(w http.ResponseWriter, r *http.Request) {
	remID := chi.URLParam(r, "remId")
	var in struct {
		AtKm *int `json:"at_km"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	item, err := s.store.CompleteReminder(r.Context(), remID, in.AtKm)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) listSupplies(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	items, err := s.store.ListSupplies(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createSupply(w http.ResponseWriter, r *http.Request) {
	id, err := s.store.ResolveVehicleID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var in repo.CreateSupplyInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	in.VehicleID = &id
	item, err := s.store.UpsertSupply(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func writeRepoErr(w http.ResponseWriter, err error) {
	if errors.Is(err, repo.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeErr(w, http.StatusInternalServerError, err)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, Mcp-Session-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
