package main

import (
	"ARBITRAGE_ENGINE/internal/handler"
	"context"
	"fmt"
	"github.com/delete-ui/NATS_TIRE_LIBRARY/shared/config"
	"github.com/delete-ui/NATS_TIRE_LIBRARY/shared/nats"
	"github.com/delete-ui/NATS_TIRE_LIBRARY/shared/utils"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg := config.LoadFromEnv()
	cfg.ServiceName = "arbitrage-service"
	cfg.ConsumerName = "arbitrage-consumer"
	cfg.LogLevel = "debug"

	fmt.Println(`
	╔══════════════════════════════════════╗
	║        ARBITRAGE SERVICE             ║
	║    Searching for profitable forks    ║
	╚══════════════════════════════════════╝
	`)

	fmt.Printf("📡 NATS URL: %s\n", cfg.NATSURL)
	fmt.Printf("🔧 Service: %s\n", cfg.ServiceName)
	fmt.Printf("👂 Consumer: %s\n", cfg.ConsumerName)
	fmt.Println()

	publisher, consumer, err := nats.Factory(cfg)
	if err != nil {
		log.Fatalf("❌ Failed to create NATS client: %v", err)
	}

	logger, err := utils.NewLogger(cfg.ServiceName, cfg.Environment, cfg.LogLevel)
	if err != nil {
		log.Fatalf("❌ Failed to create logger: %v", err)
	}

	monitoringHandler := handler.NewMonitoringHandler(publisher, logger)

	if err := consumer.SubscribeToMatchMonitoring(monitoringHandler); err != nil {
		log.Fatalf("❌ Failed to subscribe: %v", err)
	}

	fmt.Println("✅ Service started!")
	fmt.Println("⏳ Waiting for match monitoring...")
	fmt.Println("(Press Ctrl+C to stop)")

	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stop()

	<-ctx.Done()

	fmt.Println("\n👋 Shutting down...")
	time.Sleep(2 * time.Second)

	if c, ok := consumer.(interface{ Close() error }); ok {
		c.Close()
	}
	fmt.Println("✅ Done!")
}
