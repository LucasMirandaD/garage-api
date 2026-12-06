package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LucasMirandaD/garage-api/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) ResolveVehicleID(ctx context.Context, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", ErrNotFound
	}
	var id string
	err := s.pool.QueryRow(ctx, `
		SELECT id::text FROM vehicles
		WHERE id::text = $1
		   OR LOWER(name) = LOWER($1)
		   OR LOWER(license_plate) = LOWER($1)
		   OR LOWER(make || ' ' || model) LIKE '%' || LOWER($1) || '%'
		ORDER BY archived ASC, created_at ASC
		LIMIT 1`, ref).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Store) ListVehicles(ctx context.Context, includeArchived bool) ([]domain.Vehicle, error) {
	query := `
		SELECT v.id::text, v.name, v.make, v.model, v.year, v.license_plate, v.vin,
		       v.owner_name, v.insurer, v.policy_number, v.fuel_type, v.odometer_unit,
		       v.notes, v.archived,
		       COALESCE((SELECT MAX(o.reading_km) FROM odometer_logs o WHERE o.vehicle_id = v.id), 0) AS current_km,
		       v.created_at, v.updated_at
		FROM vehicles v
		WHERE ($1 OR v.archived = FALSE)
		ORDER BY v.created_at ASC`
	rows, err := s.pool.Query(ctx, query, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Vehicle{}
	for rows.Next() {
		var v domain.Vehicle
		if err := rows.Scan(
			&v.ID, &v.Name, &v.Make, &v.Model, &v.Year, &v.LicensePlate, &v.VIN,
			&v.OwnerName, &v.Insurer, &v.PolicyNumber, &v.FuelType, &v.OdometerUnit,
			&v.Notes, &v.Archived, &v.CurrentKm, &v.CreatedAt, &v.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) GetVehicle(ctx context.Context, id string) (*domain.Vehicle, error) {
	var v domain.Vehicle
	err := s.pool.QueryRow(ctx, `
		SELECT v.id::text, v.name, v.make, v.model, v.year, v.license_plate, v.vin,
		       v.owner_name, v.insurer, v.policy_number, v.fuel_type, v.odometer_unit,
		       v.notes, v.archived,
		       COALESCE((SELECT MAX(o.reading_km) FROM odometer_logs o WHERE o.vehicle_id = v.id), 0) AS current_km,
		       v.created_at, v.updated_at
		FROM vehicles v WHERE v.id = $1::uuid`, id).Scan(
		&v.ID, &v.Name, &v.Make, &v.Model, &v.Year, &v.LicensePlate, &v.VIN,
		&v.OwnerName, &v.Insurer, &v.PolicyNumber, &v.FuelType, &v.OdometerUnit,
		&v.Notes, &v.Archived, &v.CurrentKm, &v.CreatedAt, &v.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &v, err
}

type CreateVehicleInput struct {
	Name         string `json:"name"`
	Make         string `json:"make"`
	Model        string `json:"model"`
	Year         int    `json:"year"`
	LicensePlate string `json:"license_plate"`
	VIN          string `json:"vin"`
	OwnerName    string `json:"owner_name"`
	Insurer      string `json:"insurer"`
	PolicyNumber string `json:"policy_number"`
	FuelType     string `json:"fuel_type"`
	Notes        string `json:"notes"`
	InitialKm    int    `json:"initial_km"`
}

func (s *Store) CreateVehicle(ctx context.Context, in CreateVehicleInput) (*domain.Vehicle, error) {
	if in.Name == "" {
		in.Name = strings.TrimSpace(fmt.Sprintf("%s %s", in.Make, in.Model))
	}
	if in.OwnerName == "" {
		in.OwnerName = "Lucas"
	}
	if in.FuelType == "" {
		in.FuelType = "nafta"
	}
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO vehicles (name, make, model, year, license_plate, vin, owner_name, insurer, policy_number, fuel_type, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id::text`,
		in.Name, in.Make, in.Model, in.Year, strings.ToUpper(strings.TrimSpace(in.LicensePlate)),
		strings.TrimSpace(in.VIN), in.OwnerName, in.Insurer, in.PolicyNumber, in.FuelType, in.Notes,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	if in.InitialKm > 0 {
		_, _ = s.LogOdometer(ctx, id, in.InitialKm, "", "initial", "Kilometraje inicial")
	}
	return s.GetVehicle(ctx, id)
}

func (s *Store) UpdateVehicle(ctx context.Context, id string, in CreateVehicleInput) (*domain.Vehicle, error) {
	ct, err := s.pool.Exec(ctx, `
		UPDATE vehicles
		SET name = COALESCE(NULLIF($2,''), name),
		    make = COALESCE(NULLIF($3,''), make),
		    model = COALESCE(NULLIF($4,''), model),
		    year = CASE WHEN $5 > 0 THEN $5 ELSE year END,
		    license_plate = COALESCE(NULLIF($6,''), license_plate),
		    vin = COALESCE(NULLIF($7,''), vin),
		    owner_name = COALESCE(NULLIF($8,''), owner_name),
		    insurer = COALESCE(NULLIF($9,''), insurer),
		    policy_number = COALESCE(NULLIF($10,''), policy_number),
		    fuel_type = COALESCE(NULLIF($11,''), fuel_type),
		    notes = CASE WHEN $12 <> '' THEN $12 ELSE notes END,
		    updated_at = NOW()
		WHERE id = $1::uuid`,
		id, in.Name, in.Make, in.Model, in.Year, strings.ToUpper(strings.TrimSpace(in.LicensePlate)),
		in.VIN, in.OwnerName, in.Insurer, in.PolicyNumber, in.FuelType, in.Notes,
	)
	if err != nil {
		return nil, err
	}
	if ct.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetVehicle(ctx, id)
}

func (s *Store) DeleteVehicle(ctx context.Context, id string) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM vehicles WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) LogOdometer(ctx context.Context, vehicleID string, readingKm int, recordedAt, source, notes string) (*domain.OdometerLog, error) {
	if recordedAt == "" {
		recordedAt = time.Now().Format("2006-01-02")
	}
	if source == "" {
		source = "manual"
	}
	var out domain.OdometerLog
	err := s.pool.QueryRow(ctx, `
		INSERT INTO odometer_logs (vehicle_id, reading_km, recorded_at, source, notes)
		VALUES ($1::uuid, $2, $3::date, $4, $5)
		RETURNING id::text, vehicle_id::text, reading_km, to_char(recorded_at, 'YYYY-MM-DD'), source, notes, created_at`,
		vehicleID, readingKm, recordedAt, source, notes,
	).Scan(&out.ID, &out.VehicleID, &out.ReadingKm, &out.RecordedAt, &out.Source, &out.Notes, &out.CreatedAt)
	return &out, err
}

func (s *Store) ListOdometer(ctx context.Context, vehicleID string, limit int) ([]domain.OdometerLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, vehicle_id::text, reading_km, to_char(recorded_at, 'YYYY-MM-DD'), source, notes, created_at
		FROM odometer_logs WHERE vehicle_id = $1::uuid
		ORDER BY recorded_at DESC, reading_km DESC LIMIT $2`, vehicleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.OdometerLog{}
	for rows.Next() {
		var r domain.OdometerLog
		if err := rows.Scan(&r.ID, &r.VehicleID, &r.ReadingKm, &r.RecordedAt, &r.Source, &r.Notes, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type CreateMaintenanceInput struct {
	RecordType     string  `json:"record_type"`
	Title          string  `json:"title"`
	Description    string  `json:"description"`
	ShopName       string  `json:"shop_name"`
	ServiceDate    string  `json:"service_date"`
	OdometerKm     *int    `json:"odometer_km"`
	Cost           float64 `json:"cost"`
	Currency       string  `json:"currency"`
	PaperlessDocID *int    `json:"paperless_doc_id"`
	SyncExpense    bool    `json:"sync_expense"`
	PaymentMethod  string  `json:"payment_method"`
	Scope          string  `json:"scope"`
}

func (s *Store) CreateMaintenance(ctx context.Context, vehicleID string, in CreateMaintenanceInput, linkedExpenseID string) (*domain.MaintenanceRecord, error) {
	if in.RecordType == "" {
		in.RecordType = "service"
	}
	if in.ServiceDate == "" {
		in.ServiceDate = time.Now().Format("2006-01-02")
	}
	if in.Currency == "" {
		in.Currency = "ARS"
	}
	var out domain.MaintenanceRecord
	err := s.pool.QueryRow(ctx, `
		INSERT INTO maintenance_records (vehicle_id, record_type, title, description, shop_name, service_date, odometer_km, cost, currency, paperless_doc_id, linked_expense_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::date, $7, $8, $9, $10, $11)
		RETURNING id::text, vehicle_id::text, record_type, title, description, shop_name,
		          to_char(service_date, 'YYYY-MM-DD'), odometer_km, cost::float8, currency,
		          paperless_doc_id, linked_expense_id, created_at`,
		vehicleID, in.RecordType, in.Title, in.Description, in.ShopName, in.ServiceDate,
		in.OdometerKm, in.Cost, in.Currency, in.PaperlessDocID, linkedExpenseID,
	).Scan(
		&out.ID, &out.VehicleID, &out.RecordType, &out.Title, &out.Description, &out.ShopName,
		&out.ServiceDate, &out.OdometerKm, &out.Cost, &out.Currency,
		&out.PaperlessDocID, &out.LinkedExpenseID, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if in.OdometerKm != nil && *in.OdometerKm > 0 {
		_, _ = s.LogOdometer(ctx, vehicleID, *in.OdometerKm, in.ServiceDate, "maintenance", in.Title)
	}
	return &out, nil
}

func (s *Store) ListMaintenances(ctx context.Context, vehicleID string, recordType string, limit int) ([]domain.MaintenanceRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, vehicle_id::text, record_type, title, description, shop_name,
		       to_char(service_date, 'YYYY-MM-DD'), odometer_km, cost::float8, currency,
		       paperless_doc_id, linked_expense_id, created_at
		FROM maintenance_records
		WHERE vehicle_id = $1::uuid AND ($2 = '' OR record_type = $2)
		ORDER BY service_date DESC, created_at DESC LIMIT $3`, vehicleID, recordType, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MaintenanceRecord{}
	for rows.Next() {
		var r domain.MaintenanceRecord
		if err := rows.Scan(
			&r.ID, &r.VehicleID, &r.RecordType, &r.Title, &r.Description, &r.ShopName,
			&r.ServiceDate, &r.OdometerKm, &r.Cost, &r.Currency,
			&r.PaperlessDocID, &r.LinkedExpenseID, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type CreateFuelInput struct {
	FillDate      string  `json:"fill_date"`
	OdometerKm    int     `json:"odometer_km"`
	Liters        float64 `json:"liters"`
	FuelType      string  `json:"fuel_type"`
	TotalCost     float64 `json:"total_cost"`
	Currency      string  `json:"currency"`
	IsFullTank    *bool   `json:"is_full_tank"`
	StationName   string  `json:"station_name"`
	Notes         string  `json:"notes"`
	SyncExpense   bool    `json:"sync_expense"`
	PaymentMethod string  `json:"payment_method"`
	Scope         string  `json:"scope"`
}

func (s *Store) CreateFuelLog(ctx context.Context, vehicleID string, in CreateFuelInput, linkedExpenseID string) (*domain.FuelLog, error) {
	if in.FillDate == "" {
		in.FillDate = time.Now().Format("2006-01-02")
	}
	if in.FuelType == "" {
		in.FuelType = "nafta_super"
	}
	if in.Currency == "" {
		in.Currency = "ARS"
	}
	fullTank := true
	if in.IsFullTank != nil {
		fullTank = *in.IsFullTank
	}

	var kmPerL, lPer100 *float64
	if fullTank && in.OdometerKm > 0 {
		var prevKm int
		err := s.pool.QueryRow(ctx, `
			SELECT odometer_km FROM fuel_logs
			WHERE vehicle_id = $1::uuid AND is_full_tank = TRUE AND odometer_km < $2
			ORDER BY odometer_km DESC LIMIT 1`, vehicleID, in.OdometerKm).Scan(&prevKm)
		if err == nil {
			kmPerL, lPer100 = domain.ComputeFuelEconomy(prevKm, in.OdometerKm, in.Liters)
		}
	}

	var out domain.FuelLog
	err := s.pool.QueryRow(ctx, `
		INSERT INTO fuel_logs (vehicle_id, fill_date, odometer_km, liters, fuel_type, total_cost, currency, is_full_tank, km_per_liter, l_per_100km, station_name, linked_expense_id, notes)
		VALUES ($1::uuid, $2::date, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id::text, vehicle_id::text, to_char(fill_date, 'YYYY-MM-DD'), odometer_km,
		          liters::float8, fuel_type, total_cost::float8, currency, is_full_tank,
		          km_per_liter::float8, l_per_100km::float8, station_name, linked_expense_id, notes, created_at`,
		vehicleID, in.FillDate, in.OdometerKm, in.Liters, in.FuelType, in.TotalCost,
		in.Currency, fullTank, kmPerL, lPer100, in.StationName, linkedExpenseID, in.Notes,
	).Scan(
		&out.ID, &out.VehicleID, &out.FillDate, &out.OdometerKm,
		&out.Liters, &out.FuelType, &out.TotalCost, &out.Currency, &out.IsFullTank,
		&out.KmPerLiter, &out.LPer100Km, &out.StationName, &out.LinkedExpenseID, &out.Notes, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if in.OdometerKm > 0 {
		_, _ = s.LogOdometer(ctx, vehicleID, in.OdometerKm, in.FillDate, "fuel", in.StationName)
	}
	return &out, nil
}

func (s *Store) ListFuelLogs(ctx context.Context, vehicleID string, limit int) ([]domain.FuelLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, vehicle_id::text, to_char(fill_date, 'YYYY-MM-DD'), odometer_km,
		       liters::float8, fuel_type, total_cost::float8, currency, is_full_tank,
		       km_per_liter::float8, l_per_100km::float8, station_name, linked_expense_id, notes, created_at
		FROM fuel_logs WHERE vehicle_id = $1::uuid
		ORDER BY fill_date DESC, odometer_km DESC LIMIT $2`, vehicleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.FuelLog{}
	for rows.Next() {
		var r domain.FuelLog
		if err := rows.Scan(
			&r.ID, &r.VehicleID, &r.FillDate, &r.OdometerKm,
			&r.Liters, &r.FuelType, &r.TotalCost, &r.Currency, &r.IsFullTank,
			&r.KmPerLiter, &r.LPer100Km, &r.StationName, &r.LinkedExpenseID, &r.Notes, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type CreateReminderInput struct {
	Title         string  `json:"title"`
	Category      string  `json:"category"`
	DueDate       *string `json:"due_date"`
	DueOdometerKm *int    `json:"due_odometer_km"`
	RepeatMonths  int     `json:"repeat_months"`
	RepeatKm      int     `json:"repeat_km"`
	Notes         string  `json:"notes"`
}

func (s *Store) CreateReminder(ctx context.Context, vehicleID string, in CreateReminderInput) (*domain.Reminder, error) {
	if in.Category == "" {
		in.Category = "service"
	}
	var out domain.Reminder
	err := s.pool.QueryRow(ctx, `
		INSERT INTO reminders (vehicle_id, title, category, due_date, due_odometer_km, repeat_months, repeat_km, notes)
		VALUES ($1::uuid, $2, $3, NULLIF($4,'')::date, $5, $6, $7, $8)
		RETURNING id::text, vehicle_id::text, title, category, to_char(due_date, 'YYYY-MM-DD'),
		          due_odometer_km, repeat_months, repeat_km, notes, done, completed_at, created_at`,
		vehicleID, in.Title, in.Category, derefStr(in.DueDate), in.DueOdometerKm,
		in.RepeatMonths, in.RepeatKm, in.Notes,
	).Scan(
		&out.ID, &out.VehicleID, &out.Title, &out.Category, &out.DueDate,
		&out.DueOdometerKm, &out.RepeatMonths, &out.RepeatKm, &out.Notes, &out.Done, &out.CompletedAt, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	v, _ := s.GetVehicle(ctx, vehicleID)
	km := 0
	if v != nil {
		km = v.CurrentKm
		out.VehicleName = v.Name
	}
	domain.EvaluateReminder(&out, time.Now(), km)
	return &out, nil
}

func (s *Store) ListReminders(ctx context.Context, vehicleID string, includeDone bool) ([]domain.Reminder, error) {
	query := `
		SELECT r.id::text, r.vehicle_id::text, v.name, r.title, r.category,
		       to_char(r.due_date, 'YYYY-MM-DD'), r.due_odometer_km,
		       r.repeat_months, r.repeat_km, r.notes, r.done, r.completed_at, r.created_at,
		       COALESCE((SELECT MAX(o.reading_km) FROM odometer_logs o WHERE o.vehicle_id = v.id), 0) AS current_km
		FROM reminders r
		JOIN vehicles v ON v.id = r.vehicle_id
		WHERE ($1 = '' OR r.vehicle_id = $1::uuid)
		  AND ($2 OR r.done = FALSE)
		ORDER BY r.done ASC, r.due_date ASC NULLS LAST, r.due_odometer_km ASC NULLS LAST`
	rows, err := s.pool.Query(ctx, query, vehicleID, includeDone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now()
	out := []domain.Reminder{}
	for rows.Next() {
		var r domain.Reminder
		var curKm int
		if err := rows.Scan(
			&r.ID, &r.VehicleID, &r.VehicleName, &r.Title, &r.Category,
			&r.DueDate, &r.DueOdometerKm, &r.RepeatMonths, &r.RepeatKm,
			&r.Notes, &r.Done, &r.CompletedAt, &r.CreatedAt, &curKm,
		); err != nil {
			return nil, err
		}
		domain.EvaluateReminder(&r, now, curKm)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CompleteReminder(ctx context.Context, reminderID string, atKm *int) (*domain.Reminder, error) {
	var r domain.Reminder
	var curKm int
	err := s.pool.QueryRow(ctx, `
		SELECT r.id::text, r.vehicle_id::text, v.name, r.title, r.category,
		       to_char(r.due_date, 'YYYY-MM-DD'), r.due_odometer_km,
		       r.repeat_months, r.repeat_km, r.notes, r.done, r.completed_at, r.created_at,
		       COALESCE((SELECT MAX(o.reading_km) FROM odometer_logs o WHERE o.vehicle_id = v.id), 0)
		FROM reminders r JOIN vehicles v ON v.id = r.vehicle_id
		WHERE r.id = $1::uuid`, reminderID).Scan(
		&r.ID, &r.VehicleID, &r.VehicleName, &r.Title, &r.Category,
		&r.DueDate, &r.DueOdometerKm, &r.RepeatMonths, &r.RepeatKm,
		&r.Notes, &r.Done, &r.CompletedAt, &r.CreatedAt, &curKm,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if atKm != nil && *atKm > curKm {
		curKm = *atKm
	}

	if r.RepeatMonths > 0 || r.RepeatKm > 0 {
		var nextDate *string
		if r.RepeatMonths > 0 {
			d := time.Now().AddDate(0, r.RepeatMonths, 0).Format("2006-01-02")
			nextDate = &d
		}
		var nextKm *int
		if r.RepeatKm > 0 {
			nk := curKm + r.RepeatKm
			nextKm = &nk
		}
		err = s.pool.QueryRow(ctx, `
			UPDATE reminders
			SET due_date = NULLIF($2,'')::date, due_odometer_km = $3, completed_at = NOW()
			WHERE id = $1::uuid
			RETURNING to_char(due_date, 'YYYY-MM-DD'), due_odometer_km, completed_at`,
			reminderID, derefStr(nextDate), nextKm,
		).Scan(&r.DueDate, &r.DueOdometerKm, &r.CompletedAt)
		if err != nil {
			return nil, err
		}
		domain.EvaluateReminder(&r, time.Now(), curKm)
		return &r, nil
	}

	err = s.pool.QueryRow(ctx, `
		UPDATE reminders SET done = TRUE, completed_at = NOW()
		WHERE id = $1::uuid RETURNING done, completed_at`, reminderID).Scan(&r.Done, &r.CompletedAt)
	if err != nil {
		return nil, err
	}
	r.Status = "done"
	return &r, nil
}

func (s *Store) GetVehicleSummary(ctx context.Context, vehicleID string) (*domain.VehicleSummary, error) {
	v, err := s.GetVehicle(ctx, vehicleID)
	if err != nil {
		return nil, err
	}
	sum := &domain.VehicleSummary{
		Vehicle:   *v,
		CurrentKm: v.CurrentKm,
	}
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(cost),0)::float8, COUNT(*)
		FROM maintenance_records WHERE vehicle_id = $1::uuid`, vehicleID).
		Scan(&sum.TotalMaintenance, &sum.MaintenanceCount)

	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(total_cost),0)::float8, COUNT(*),
		       AVG(km_per_liter)::float8, AVG(l_per_100km)::float8
		FROM fuel_logs WHERE vehicle_id = $1::uuid`, vehicleID).
		Scan(&sum.TotalFuel, &sum.FuelFillCount, &sum.AvgKmPerLiter, &sum.AvgLPer100Km)

	sum.TotalCost = sum.TotalMaintenance + sum.TotalFuel

	rems, _ := s.ListReminders(ctx, vehicleID, false)
	sum.UrgentReminders = []domain.Reminder{}
	for _, r := range rems {
		if r.Status == "overdue" || r.Status == "due_soon" {
			sum.UrgentReminders = append(sum.UrgentReminders, r)
		}
	}
	return sum, nil
}

type CreateSupplyInput struct {
	VehicleID  *string `json:"vehicle_id"`
	Name       string  `json:"name"`
	PartNumber string  `json:"part_number"`
	Quantity   float64 `json:"quantity"`
	Unit       string  `json:"unit"`
	Notes      string  `json:"notes"`
}

func (s *Store) UpsertSupply(ctx context.Context, in CreateSupplyInput) (*domain.Supply, error) {
	if in.Quantity <= 0 {
		in.Quantity = 1
	}
	if in.Unit == "" {
		in.Unit = "unidad"
	}
	var out domain.Supply
	err := s.pool.QueryRow(ctx, `
		INSERT INTO supplies (vehicle_id, name, part_number, quantity, unit, notes)
		VALUES (NULLIF($1,'')::uuid, $2, $3, $4, $5, $6)
		RETURNING id::text, vehicle_id::text, name, part_number, quantity::float8, unit, notes, created_at, updated_at`,
		derefStr(in.VehicleID), in.Name, in.PartNumber, in.Quantity, in.Unit, in.Notes,
	).Scan(&out.ID, &out.VehicleID, &out.Name, &out.PartNumber, &out.Quantity, &out.Unit, &out.Notes, &out.CreatedAt, &out.UpdatedAt)
	return &out, err
}

func (s *Store) ListSupplies(ctx context.Context, vehicleID string) ([]domain.Supply, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, vehicle_id::text, name, part_number, quantity::float8, unit, notes, created_at, updated_at
		FROM supplies
		WHERE ($1 = '' OR vehicle_id = $1::uuid OR vehicle_id IS NULL)
		ORDER BY name ASC`, vehicleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Supply{}
	for rows.Next() {
		var item domain.Supply
		if err := rows.Scan(&item.ID, &item.VehicleID, &item.Name, &item.PartNumber, &item.Quantity, &item.Unit, &item.Notes, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
