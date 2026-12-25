package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/static"
)

func startServer(hub *Hub, database *Database, mqttClient mqtt.Client) error {
	app := fiber.New()
	app.Use(cors.New())

	app.Get("/login", func(c fiber.Ctx) error {
		return c.SendFile("./public/login.html")
	})
	app.Post("/api/login", loginHandler(database))
	app.Post("/api/logout", logoutHandler(database))
	app.Use(authMiddleware(database))
	app.Use(static.New("./public"))

	app.Get("/api/state", func(c fiber.Ctx) error {
		hub.mu.RLock()
		defer hub.mu.RUnlock()
		return c.JSON(fiber.Map{
			"data":   hub.data,
			"status": hub.status,
			"serial": hub.serialLogs,
		})
	})

	app.Get("/api/sessions", func(c fiber.Ctx) error {
		sessions, err := database.ListConveyorSessions()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal membaca sesi"})
		}
		return c.JSON(sessions)
	})

	app.Get("/api/sessions/:id/readings", func(c fiber.Ctx) error {
		sessionID, err := strconv.ParseInt(c.Params("id"), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID sesi tidak valid"})
		}
		readings, err := database.ListConveyorReadings(sessionID)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal membaca data sesi"})
		}
		return c.JSON(readings)
	})

	app.Post("/api/control", func(c fiber.Ctx) error {
		var req struct {
			State string `json:"state"`
		}
		if err := c.Bind().JSON(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Payload tidak valid"})
		}
		if req.State != "on" && req.State != "off" {
			req.State = "off"
		}

		if req.State == "on" {
			if _, active := database.ActiveConveyorSessionID(); !active {
				if _, err := database.StartConveyorSession(fmt.Sprintf("Sesi %s", time.Now().Format("2006-01-02 15:04:05"))); err != nil {
					return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal memulai sesi conveyor"})
				}
			}
		}

		command := ControlCommand{Cmd: "conveyor", State: req.State}
		payload, _ := json.Marshal(command)
		token := mqttClient.Publish(TopicCtrl, 0, false, payload)
		token.Wait()
		if token.Error() != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal publish MQTT"})
		}
		if req.State == "off" {
			if err := database.StopConveyorSession(); err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal menutup sesi conveyor"})
			}
		}
		return c.JSON(fiber.Map{"message": "Perintah terkirim", "command": command})
	})

	app.Get("/events", func(c fiber.Ctx) error {
		c.Set("Content-Type", "text/event-stream")
		c.Set("Cache-Control", "no-cache")
		c.Set("Connection", "keep-alive")

		clientChan := make(chan string, 10)
		hub.mu.Lock()
		hub.clients[clientChan] = true
		hub.mu.Unlock()
		return c.SendStreamWriter(func(writer *bufio.Writer) {
			defer func() {
				hub.mu.Lock()
				delete(hub.clients, clientChan)
				hub.mu.Unlock()
				close(clientChan)
			}()
			fmt.Fprint(writer, ": connected\n\n")
			writer.Flush()
			for message := range clientChan {
				if _, err := fmt.Fprint(writer, message); err != nil {
					return
				}
				if err := writer.Flush(); err != nil {
					return
				}
			}
		})
	})

	log.Println("Dashboard berjalan di http://localhost:3000")
	return app.Listen(":3000")
}
