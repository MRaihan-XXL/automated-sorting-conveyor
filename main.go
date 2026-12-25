package main

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	if err := godotenv.Load(".env"); err != nil && !os.IsNotExist(err) {
		log.Fatalf("Gagal membaca file .env: %v", err)
	}

	databaseConfig, err := loadDatabaseConfig("config/database.json")
	if err != nil {
		log.Fatalf("Gagal membaca konfigurasi database: %v", err)
	}
	database, err := OpenDatabase(databaseConfig)
	if err != nil {
		log.Fatalf("Gagal membuka database: %v", err)
	}
	defer database.Close()

	username := envOrDefault("CONVEYOR_USER", "admin")
	password := envOrDefault("CONVEYOR_PASSWORD", "admin123")
	if _, err := database.EnsureUser(username, password); err != nil {
		log.Fatalf("Gagal menyiapkan kredensial: %v", err)
	}

	hub := NewHub()
	mqttClient := setupMQTT(hub, database)
	if err := startServer(hub, database, mqttClient); err != nil {
		log.Fatal(err)
	}
}
