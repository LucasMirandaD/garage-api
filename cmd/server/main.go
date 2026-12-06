package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LucasMirandaD/garage-api/internal/api"
	"github.com/LucasMirandaD/garage-api/internal/config"
	"github.com/LucasMirandaD/garage-api/internal/db"
	"github.com/LucasMirandaD/garage-api/internal/expensesync"
	"github.com/LucasMirandaD/garage-api/internal/mcp"
	"github.com/LucasMirandaD/garage-api/internal/repo"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("database migration failed: %v", err)
	}

	store := repo.NewStore(pool)
	syncClient := expensesync.NewClient(cfg.ExpensesAPIURL)
	mcpSrv := mcp.NewServer(store, syncClient)
	apiSrv := api.NewServer(store, syncClient)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiSrv.Router(mcpSrv),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("garage-api listening on :%s (REST /api/v1 + MCP /api/mcp)", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Println("garage-api stopped cleanly")
}
