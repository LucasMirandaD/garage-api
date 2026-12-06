# garage-api

Microservicio en **Go** para gestión de vehículos, odómetro, mantenimientos, cargas de combustible (`km/L` y `L/100km`), recordatorios híbridos (*fecha o kilometraje, lo que ocurra primero*) y stock de repuestos.

Incluye:
- **REST API** (`/api/v1/...`) para consumo desde PWA/Metabase.
- **MCP Streamable HTTP nativo** (`/api/mcp`, 12 tools tipadas) para integración directa con **Hermes Agent**.
- **Sincronización opcional de gastos** hacia `nest-expenses-api` (`sync_expense: true`).
- **PostgreSQL (`garage_db`)** con migraciones automáticas embebidas.

## Desarrollo local

```bash
go test ./...
go run ./cmd/server
```
