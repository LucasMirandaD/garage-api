CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS vehicles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    make TEXT NOT NULL,
    model TEXT NOT NULL,
    year INT NOT NULL,
    license_plate TEXT NOT NULL DEFAULT '',
    vin TEXT NOT NULL DEFAULT '',
    owner_name TEXT NOT NULL DEFAULT 'Lucas',
    insurer TEXT NOT NULL DEFAULT '',
    policy_number TEXT NOT NULL DEFAULT '',
    fuel_type TEXT NOT NULL DEFAULT 'nafta',
    odometer_unit TEXT NOT NULL DEFAULT 'km',
    notes TEXT NOT NULL DEFAULT '',
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS odometer_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vehicle_id UUID NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    reading_km INT NOT NULL CHECK (reading_km >= 0),
    recorded_at DATE NOT NULL DEFAULT CURRENT_DATE,
    source TEXT NOT NULL DEFAULT 'manual',
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_odometer_vehicle_date ON odometer_logs(vehicle_id, recorded_at DESC, reading_km DESC);

CREATE TABLE IF NOT EXISTS maintenance_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vehicle_id UUID NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    record_type TEXT NOT NULL DEFAULT 'service'
        CHECK (record_type IN ('service', 'repair', 'upgrade', 'inspection', 'tax_insurance')),
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    shop_name TEXT NOT NULL DEFAULT '',
    service_date DATE NOT NULL DEFAULT CURRENT_DATE,
    odometer_km INT,
    cost NUMERIC(14, 2) NOT NULL DEFAULT 0,
    currency TEXT NOT NULL DEFAULT 'ARS',
    paperless_doc_id INT,
    linked_expense_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_maint_vehicle_date ON maintenance_records(vehicle_id, service_date DESC);

CREATE TABLE IF NOT EXISTS fuel_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vehicle_id UUID NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    fill_date DATE NOT NULL DEFAULT CURRENT_DATE,
    odometer_km INT NOT NULL CHECK (odometer_km >= 0),
    liters NUMERIC(10, 3) NOT NULL CHECK (liters > 0),
    fuel_type TEXT NOT NULL DEFAULT 'nafta_super',
    total_cost NUMERIC(14, 2) NOT NULL DEFAULT 0,
    currency TEXT NOT NULL DEFAULT 'ARS',
    is_full_tank BOOLEAN NOT NULL DEFAULT TRUE,
    km_per_liter NUMERIC(8, 3),
    l_per_100km NUMERIC(8, 3),
    station_name TEXT NOT NULL DEFAULT '',
    linked_expense_id TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_fuel_vehicle_date ON fuel_logs(vehicle_id, fill_date DESC, odometer_km DESC);

CREATE TABLE IF NOT EXISTS reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vehicle_id UUID NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT 'service',
    due_date DATE,
    due_odometer_km INT,
    repeat_months INT NOT NULL DEFAULT 0,
    repeat_km INT NOT NULL DEFAULT 0,
    notes TEXT NOT NULL DEFAULT '',
    done BOOLEAN NOT NULL DEFAULT FALSE,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_reminders_vehicle_done ON reminders(vehicle_id, done);

CREATE TABLE IF NOT EXISTS supplies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vehicle_id UUID REFERENCES vehicles(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    part_number TEXT NOT NULL DEFAULT '',
    quantity NUMERIC(10, 2) NOT NULL DEFAULT 1,
    unit TEXT NOT NULL DEFAULT 'unidad',
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
