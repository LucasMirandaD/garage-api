package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/LucasMirandaD/garage-api/internal/expensesync"
	"github.com/LucasMirandaD/garage-api/internal/repo"
)

type Server struct {
	store       *repo.Store
	expenseSync *expensesync.Client
}

func NewServer(store *repo.Store, syncClient *expensesync.Client) *Server {
	return &Server{store: store, expenseSync: syncClient}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "invalid JSON"}})
		return
	}

	if req.ID == nil && (req.Method == "notifications/initialized" || req.Method == "notifications/cancelled") {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch req.Method {
	case "initialize":
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "garage-api", "version": "1.0.0"},
			},
		})
	case "ping":
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
	case "tools/list":
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": s.tools()}})
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: err.Error()}})
			return
		}
		out, err := s.dispatch(r.Context(), params.Name, params.Arguments)
		if err != nil {
			writeRPC(w, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": err.Error()}},
				},
			})
			return
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(b)}},
			},
		})
	default:
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}})
	}
}

func (s *Server) dispatch(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	switch name {
	case "list_vehicles":
		var a struct {
			IncludeArchived bool `json:"include_archived"`
		}
		_ = json.Unmarshal(raw, &a)
		return s.store.ListVehicles(ctx, a.IncludeArchived)

	case "create_vehicle":
		var in repo.CreateVehicleInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		if in.Make == "" || in.Model == "" || in.Year <= 0 {
			return nil, fmt.Errorf("make, model y year son obligatorios")
		}
		return s.store.CreateVehicle(ctx, in)

	case "get_vehicle_summary":
		var a struct {
			Vehicle string `json:"vehicle"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
		if err != nil {
			return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
		}
		return s.store.GetVehicleSummary(ctx, id)

	case "log_odometer":
		var a struct {
			Vehicle    string `json:"vehicle"`
			ReadingKm  int    `json:"reading_km"`
			RecordedAt string `json:"recorded_at"`
			Notes      string `json:"notes"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
		if err != nil {
			return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
		}
		return s.store.LogOdometer(ctx, id, a.ReadingKm, a.RecordedAt, "hermes", a.Notes)

	case "log_maintenance":
		var a struct {
			Vehicle string `json:"vehicle"`
			repo.CreateMaintenanceInput
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
		if err != nil {
			return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
		}
		linkedID := ""
		if a.SyncExpense && a.Cost > 0 && s.expenseSync != nil {
			v, _ := s.store.GetVehicle(ctx, id)
			vName := a.Vehicle
			if v != nil {
				vName = v.Name
			}
			merchant := a.ShopName
			if merchant == "" {
				merchant = vName
			}
			date := a.ServiceDate
			if date == "" {
				date = time.Now().Format("2006-01-02")
			}
			expID, syncErr := s.expenseSync.CreateExpense(ctx, expensesync.SyncRequest{
				Description:         fmt.Sprintf("%s — %s", vName, a.Title),
				MerchantName:        merchant,
				TotalAmount:         a.Cost,
				Currency:            a.Currency,
				ExpenseDate:         date,
				PaymentMethod:       a.PaymentMethod,
				Scope:               a.Scope,
				Category:            "TRANSPORTE",
				PaperlessDocumentID: a.PaperlessDocID,
				Metadata:            map[string]any{"source_service": "garage-api", "vehicle_id": id},
			})
			if syncErr == nil {
				linkedID = expID
			}
		}
		return s.store.CreateMaintenance(ctx, id, a.CreateMaintenanceInput, linkedID)

	case "list_maintenances":
		var a struct {
			Vehicle    string `json:"vehicle"`
			RecordType string `json:"record_type"`
			Limit      int    `json:"limit"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
		if err != nil {
			return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
		}
		return s.store.ListMaintenances(ctx, id, a.RecordType, a.Limit)

	case "log_fuel":
		var a struct {
			Vehicle string `json:"vehicle"`
			repo.CreateFuelInput
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
		if err != nil {
			return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
		}
		linkedID := ""
		if a.SyncExpense && a.TotalCost > 0 && s.expenseSync != nil {
			v, _ := s.store.GetVehicle(ctx, id)
			vName := a.Vehicle
			if v != nil {
				vName = v.Name
			}
			station := a.StationName
			if station == "" {
				station = "Estación de servicio"
			}
			date := a.FillDate
			if date == "" {
				date = time.Now().Format("2006-01-02")
			}
			expID, syncErr := s.expenseSync.CreateExpense(ctx, expensesync.SyncRequest{
				Description:   fmt.Sprintf("Combustible %s (%.1f L)", vName, a.Liters),
				MerchantName:  station,
				TotalAmount:   a.TotalCost,
				Currency:      a.Currency,
				ExpenseDate:   date,
				PaymentMethod: a.PaymentMethod,
				Scope:         a.Scope,
				Category:      "TRANSPORTE",
				Metadata:      map[string]any{"source_service": "garage-api", "vehicle_id": id, "liters": a.Liters},
			})
			if syncErr == nil {
				linkedID = expID
			}
		}
		return s.store.CreateFuelLog(ctx, id, a.CreateFuelInput, linkedID)

	case "list_fuel_logs":
		var a struct {
			Vehicle string `json:"vehicle"`
			Limit   int    `json:"limit"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
		if err != nil {
			return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
		}
		return s.store.ListFuelLogs(ctx, id, a.Limit)

	case "create_reminder":
		var a struct {
			Vehicle string `json:"vehicle"`
			repo.CreateReminderInput
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
		if err != nil {
			return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
		}
		return s.store.CreateReminder(ctx, id, a.CreateReminderInput)

	case "list_upcoming_reminders":
		var a struct {
			Vehicle string `json:"vehicle"`
		}
		_ = json.Unmarshal(raw, &a)
		vid := ""
		if a.Vehicle != "" {
			id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
			if err != nil {
				return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
			}
			vid = id
		}
		return s.store.ListReminders(ctx, vid, false)

	case "complete_reminder":
		var a struct {
			ReminderID string `json:"reminder_id"`
			AtKm       *int   `json:"at_km"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return s.store.CompleteReminder(ctx, a.ReminderID, a.AtKm)

	case "manage_supplies":
		var a struct {
			Action     string  `json:"action"`
			Vehicle    string  `json:"vehicle"`
			Name       string  `json:"name"`
			PartNumber string  `json:"part_number"`
			Quantity   float64 `json:"quantity"`
			Unit       string  `json:"unit"`
			Notes      string  `json:"notes"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		vid := ""
		if a.Vehicle != "" {
			id, err := s.store.ResolveVehicleID(ctx, a.Vehicle)
			if err != nil {
				return nil, fmt.Errorf("vehículo no encontrado: %s", a.Vehicle)
			}
			vid = id
		}
		if a.Action == "add" {
			var vidPtr *string
			if vid != "" {
				vidPtr = &vid
			}
			return s.store.UpsertSupply(ctx, repo.CreateSupplyInput{
				VehicleID:  vidPtr,
				Name:       a.Name,
				PartNumber: a.PartNumber,
				Quantity:   a.Quantity,
				Unit:       a.Unit,
				Notes:      a.Notes,
			})
		}
		return s.store.ListSupplies(ctx, vid)

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func (s *Server) tools() []toolDef {
	return []toolDef{
		{
			Name:        "list_vehicles",
			Description: "Lista los vehículos registrados en el garaje con su kilometraje actual.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"include_archived": map[string]any{"type": "boolean"}}},
		},
		{
			Name:        "create_vehicle",
			Description: "Registra un nuevo auto o moto en el garaje (marca, modelo, año, patente, seguro, km iniciales).",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"make", "model", "year"},
				"properties": map[string]any{
					"name":          map[string]any{"type": "string", "description": "Apodo o nombre corto (ej. Corolla)"},
					"make":          map[string]any{"type": "string"},
					"model":         map[string]any{"type": "string"},
					"year":          map[string]any{"type": "integer"},
					"license_plate": map[string]any{"type": "string"},
					"vin":           map[string]any{"type": "string"},
					"owner_name":    map[string]any{"type": "string"},
					"insurer":       map[string]any{"type": "string"},
					"policy_number": map[string]any{"type": "string"},
					"fuel_type":     map[string]any{"type": "string"},
					"initial_km":    map[string]any{"type": "integer"},
					"notes":         map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "get_vehicle_summary",
			Description: "Devuelve resumen completo de un vehículo: km actuales, gasto total (TCO), consumo promedio km/L y recordatorios urgentes.",
			InputSchema: map[string]any{"type": "object", "required": []string{"vehicle"}, "properties": map[string]any{"vehicle": map[string]any{"type": "string", "description": "Nombre, patente o UUID del vehículo"}}},
		},
		{
			Name:        "log_odometer",
			Description: "Registra una lectura de kilometraje para un vehículo.",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"vehicle", "reading_km"},
				"properties": map[string]any{
					"vehicle":     map[string]any{"type": "string"},
					"reading_km":  map[string]any{"type": "integer"},
					"recorded_at": map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"notes":       map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "log_maintenance",
			Description: "Registra un service, reparación, mejora, VTV o seguro/patente. Si sync_expense=true y cost>0, también crea el gasto en nest-expenses-api.",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"vehicle", "title"},
				"properties": map[string]any{
					"vehicle":          map[string]any{"type": "string"},
					"record_type":      map[string]any{"type": "string", "enum": []string{"service", "repair", "upgrade", "inspection", "tax_insurance"}},
					"title":            map[string]any{"type": "string"},
					"description":      map[string]any{"type": "string"},
					"shop_name":        map[string]any{"type": "string"},
					"service_date":     map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"odometer_km":      map[string]any{"type": "integer"},
					"cost":             map[string]any{"type": "number"},
					"currency":         map[string]any{"type": "string"},
					"paperless_doc_id": map[string]any{"type": "integer"},
					"sync_expense":     map[string]any{"type": "boolean"},
					"payment_method":   map[string]any{"type": "string"},
					"scope":            map[string]any{"type": "string", "enum": []string{"PERSONAL", "SHARED"}},
				},
			},
		},
		{
			Name:        "list_maintenances",
			Description: "Lista el historial de mantenimientos y reparaciones de un vehículo.",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"vehicle"},
				"properties": map[string]any{
					"vehicle":     map[string]any{"type": "string"},
					"record_type": map[string]any{"type": "string"},
					"limit":       map[string]any{"type": "integer"},
				},
			},
		},
		{
			Name:        "log_fuel",
			Description: "Registra una carga de combustible y calcula automáticamente consumo km/L y L/100km. Soporta sync_expense=true.",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"vehicle", "odometer_km", "liters"},
				"properties": map[string]any{
					"vehicle":        map[string]any{"type": "string"},
					"fill_date":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"odometer_km":    map[string]any{"type": "integer"},
					"liters":         map[string]any{"type": "number"},
					"fuel_type":      map[string]any{"type": "string"},
					"total_cost":     map[string]any{"type": "number"},
					"currency":       map[string]any{"type": "string"},
					"is_full_tank":   map[string]any{"type": "boolean"},
					"station_name":   map[string]any{"type": "string"},
					"notes":          map[string]any{"type": "string"},
					"sync_expense":   map[string]any{"type": "boolean"},
					"payment_method": map[string]any{"type": "string"},
					"scope":          map[string]any{"type": "string", "enum": []string{"PERSONAL", "SHARED"}},
				},
			},
		},
		{
			Name:        "list_fuel_logs",
			Description: "Lista las últimas cargas de combustible y consumos de un vehículo.",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"vehicle"},
				"properties": map[string]any{
					"vehicle": map[string]any{"type": "string"},
					"limit":   map[string]any{"type": "integer"},
				},
			},
		},
		{
			Name:        "create_reminder",
			Description: "Crea un recordatorio híbrido por fecha, kilometraje o ambos (lo que ocurra primero), con repetición opcional por meses y/o km.",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"vehicle", "title"},
				"properties": map[string]any{
					"vehicle":         map[string]any{"type": "string"},
					"title":           map[string]any{"type": "string"},
					"category":        map[string]any{"type": "string"},
					"due_date":        map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"due_odometer_km": map[string]any{"type": "integer"},
					"repeat_months":   map[string]any{"type": "integer"},
					"repeat_km":       map[string]any{"type": "integer"},
					"notes":           map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "list_upcoming_reminders",
			Description: "Lista recordatorios activos de uno o todos los vehículos con estado calculado (ok, due_soon, overdue).",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"vehicle": map[string]any{"type": "string"}}},
		},
		{
			Name:        "complete_reminder",
			Description: "Marca un recordatorio como cumplido. Si es recurrente, reprograma automáticamente la próxima fecha y/o kilometraje.",
			InputSchema: map[string]any{
				"type": "object", "required": []string{"reminder_id"},
				"properties": map[string]any{
					"reminder_id": map[string]any{"type": "string"},
					"at_km":       map[string]any{"type": "integer"},
				},
			},
		},
		{
			Name:        "manage_supplies",
			Description: "Lista o agrega repuestos/insumos en stock (aceite, filtros, lámparas, etc.).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":      map[string]any{"type": "string", "enum": []string{"list", "add"}},
					"vehicle":     map[string]any{"type": "string"},
					"name":        map[string]any{"type": "string"},
					"part_number": map[string]any{"type": "string"},
					"quantity":    map[string]any{"type": "number"},
					"unit":        map[string]any{"type": "string"},
					"notes":       map[string]any{"type": "string"},
				},
			},
		},
	}
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
