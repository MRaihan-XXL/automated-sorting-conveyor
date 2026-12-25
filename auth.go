package main

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
)

const loginCookieName = "conveyor_session"

func randomToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", bytes), nil
}

func setLoginCookie(c fiber.Ctx, value string, maxAge int) {
	c.Cookie(&fiber.Cookie{
		Name:        loginCookieName,
		Value:       value,
		Path:        "/",
		MaxAge:      maxAge,
		HTTPOnly:    true,
		SameSite:    "Lax",
		SessionOnly: maxAge == 0,
	})
}

func loginHandler(database *Database) fiber.Handler {
	return func(c fiber.Ctx) error {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := c.Bind().JSON(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Payload tidak valid"})
		}
		userID, err := database.Authenticate(req.Username, req.Password)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Username atau password salah"})
		}
		token, err := randomToken()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal membuat sesi"})
		}
		if err := database.CreateLoginSession(token, userID, 8*time.Hour); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal menyimpan sesi"})
		}
		setLoginCookie(c, token, 28800)
		return c.JSON(fiber.Map{"ok": true})
	}
}

func logoutHandler(database *Database) fiber.Handler {
	return func(c fiber.Ctx) error {
		_ = database.DeleteLoginSession(c.Cookies(loginCookieName))
		setLoginCookie(c, "", -1)
		return c.JSON(fiber.Map{"ok": true})
	}
}

func authMiddleware(database *Database) fiber.Handler {
	return func(c fiber.Ctx) error {
		if database.ValidLoginSession(c.Cookies(loginCookieName)) {
			return c.Next()
		}
		if c.Path() == "/login" || c.Path() == "/api/login" || c.Path() == "/api/logout" {
			return c.Next()
		}
		if strings.HasPrefix(c.Path(), "/api") || c.Get("Accept") == "application/json" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Silakan login terlebih dahulu"})
		}
		return c.Redirect().To("/login")
	}
}
