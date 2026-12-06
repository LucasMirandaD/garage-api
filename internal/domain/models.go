package domain

import (
	"math"
	"time"
)

type Vehicle struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Make         string    `json:"make"`
	Model        string    `json:"model"`
	Year         int       `json:"year"`
	LicensePlate string    `json:"license_plate"`
	VIN          string    `json:"vin"`
	OwnerName    string    `json:"owner_name"`
	Insurer      string    `json:"insurer"`
	PolicyNumber string    `json:"policy_number"`
	FuelType     string    `json:"fuel_type"`
	OdometerUnit string    `json:"odometer_unit"`
	Notes        string    `json:"notes"`
	Archived     bool      `json:"archived"`
	CurrentKm    int       `json:"current_km"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type OdometerLog struct {
	ID         string    `json:"id"`
	VehicleID  string    `json:"vehicle_id"`
	ReadingKm  int       `json:"reading_km"`
	RecordedAt string    `json:"recorded_at"`
	Source     string    `json:"source"`
	Notes      string    `json:"notes"`
	CreatedAt  time.Time `json:"created_at"`
}

type MaintenanceRecord struct {
	ID              string    `json:"id"`
	VehicleID       string    `json:"vehicle_id"`
	RecordType      string    `json:"record_type"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	ShopName        string    `json:"shop_name"`
	ServiceDate     string    `json:"service_date"`
	OdometerKm      *int      `json:"odometer_km,omitempty"`
	Cost            float64   `json:"cost"`
	Currency        string    `json:"currency"`
	PaperlessDocID  *int      `json:"paperless_doc_id,omitempty"`
	LinkedExpenseID string    `json:"linked_expense_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type FuelLog struct {
	ID              string    `json:"id"`
	VehicleID       string    `json:"vehicle_id"`
	FillDate        string    `json:"fill_date"`
	OdometerKm      int       `json:"odometer_km"`
	Liters          float64   `json:"liters"`
	FuelType        string    `json:"fuel_type"`
	TotalCost       float64   `json:"total_cost"`
	Currency        string    `json:"currency"`
	IsFullTank      bool      `json:"is_full_tank"`
	KmPerLiter      *float64  `json:"km_per_liter,omitempty"`
	LPer100Km       *float64  `json:"l_per_100km,omitempty"`
	StationName     string    `json:"station_name"`
	LinkedExpenseID string    `json:"linked_expense_id,omitempty"`
	Notes           string    `json:"notes"`
	CreatedAt       time.Time `json:"created_at"`
}

type Reminder struct {
	ID            string     `json:"id"`
	VehicleID     string     `json:"vehicle_id"`
	VehicleName   string     `json:"vehicle_name,omitempty"`
	Title         string     `json:"title"`
	Category      string     `json:"category"`
	DueDate       *string    `json:"due_date,omitempty"`
	DueOdometerKm *int       `json:"due_odometer_km,omitempty"`
	RepeatMonths  int        `json:"repeat_months"`
	RepeatKm      int        `json:"repeat_km"`
	Notes         string     `json:"notes"`
	Done          bool       `json:"done"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	Status        string     `json:"status"`
	DaysRemaining *int       `json:"days_remaining,omitempty"`
	KmRemaining   *int       `json:"km_remaining,omitempty"`
}

type Supply struct {
	ID         string    `json:"id"`
	VehicleID  *string   `json:"vehicle_id,omitempty"`
	Name       string    `json:"name"`
	PartNumber string    `json:"part_number"`
	Quantity   float64   `json:"quantity"`
	Unit       string    `json:"unit"`
	Notes      string    `json:"notes"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type VehicleSummary struct {
	Vehicle          Vehicle    `json:"vehicle"`
	CurrentKm        int        `json:"current_km"`
	TotalMaintenance float64    `json:"total_maintenance_cost"`
	TotalFuel        float64    `json:"total_fuel_cost"`
	TotalCost        float64    `json:"total_cost"`
	MaintenanceCount int        `json:"maintenance_count"`
	FuelFillCount    int        `json:"fuel_fill_count"`
	AvgKmPerLiter    *float64   `json:"avg_km_per_liter,omitempty"`
	AvgLPer100Km     *float64   `json:"avg_l_per_100km,omitempty"`
	UrgentReminders  []Reminder `json:"urgent_reminders"`
}

func ComputeFuelEconomy(prevOdometerKm, currentOdometerKm int, liters float64) (*float64, *float64) {
	deltaKm := currentOdometerKm - prevOdometerKm
	if deltaKm <= 0 || liters <= 0 {
		return nil, nil
	}
	kmPerL := math.Round((float64(deltaKm)/liters)*1000) / 1000
	lPer100 := math.Round(((liters/float64(deltaKm))*100)*1000) / 1000
	return &kmPerL, &lPer100
}

func EvaluateReminder(r *Reminder, now time.Time, currentKm int) {
	if r.Done {
		r.Status = "done"
		return
	}
	statusRank := 0
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	if r.DueDate != nil && *r.DueDate != "" {
		if due, err := time.Parse("2006-01-02", *r.DueDate); err == nil {
			days := int(due.Sub(today).Hours() / 24)
			r.DaysRemaining = &days
			if days < 0 {
				statusRank = 2
			} else if days <= 30 && statusRank < 1 {
				statusRank = 1
			}
		}
	}

	if r.DueOdometerKm != nil && *r.DueOdometerKm > 0 {
		kmLeft := *r.DueOdometerKm - currentKm
		r.KmRemaining = &kmLeft
		if kmLeft <= 0 {
			statusRank = 2
		} else if kmLeft <= 1000 && statusRank < 1 {
			statusRank = 1
		}
	}

	switch statusRank {
	case 2:
		r.Status = "overdue"
	case 1:
		r.Status = "due_soon"
	default:
		r.Status = "ok"
	}
}
