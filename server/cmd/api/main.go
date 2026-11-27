package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"goshortner/server/internal/auth"
	"goshortner/server/internal/shortener"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	shortBaseURL := os.Getenv("SHORT_BASE_URL")
	if shortBaseURL == "" {
		shortBaseURL = "http://localhost:" + port
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL must be set")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	startupContext, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()
	if err := db.PingContext(startupContext); err != nil {
		log.Fatalf("connect to database: %v", err)
	}
	mailer, err := auth.NewMailerFromEnv()
	if err != nil {
		log.Fatalf("configure email: %v", err)
	}
	authService := auth.NewService(db, mailer, strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true"))
	if err := authService.EnsureSchema(startupContext); err != nil {
		log.Fatalf("initialize authentication schema: %v", err)
	}
	store := shortener.NewStore(db, shortBaseURL)
	if err := store.EnsureSchema(startupContext); err != nil {
		log.Fatalf("initialize database schema: %v", err)
	}
	authHandlers := auth.NewHandler(authService)

	allowedOrigin := os.Getenv("CORS_ALLOW_ORIGIN")
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:5173"
	}

	e := echo.New()
	e.HideBanner = true
	e.Use(middleware.Logger())
	e.Use(middleware.Recover())
	e.Use(middleware.BodyLimit("1M"))
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{allowedOrigin},
		AllowMethods: []string{echo.GET, echo.POST, echo.OPTIONS},
		AllowHeaders: []string{echo.HeaderContentType},
	}))

	api := e.Group("/api/v1")
	api.GET("/health", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	api.POST("/auth/register/code", authHandlers.RequestRegistrationCode)
	api.POST("/auth/register/code/verify", authHandlers.VerifyRegistrationCode)
	api.POST("/auth/register", authHandlers.Register)
	api.POST("/auth/login/password", authHandlers.PasswordLogin)
	api.POST("/auth/login/code", authHandlers.RequestLoginCode)
	api.POST("/auth/login/code/verify", authHandlers.VerifyLoginCode)
	api.POST("/auth/password/forgot", authHandlers.ForgotPassword)
	api.POST("/auth/password/reset", authHandlers.ResetPassword)
	api.POST("/contact", authService.ContactHandler())

	protected := e.Group("/api/v1")
	protected.Use(authService.RequireAuth)
	protected.GET("/auth/me", authHandlers.Me)
	protected.PATCH("/auth/profile", authHandlers.Rename)
	protected.POST("/auth/password/change", authHandlers.ChangePassword)
	protected.POST("/auth/logout", authHandlers.Logout)
	protected.GET("/urls", shortener.ListHandler(store))
	protected.POST("/urls", shortener.CreateHandler(store))
	protected.PUT("/urls/:code", shortener.UpdateHandler(store))
	protected.PUT("/urls/:code/star", shortener.StarHandler(store))
	admin := protected.Group("/admin", auth.RequireAdmin(strings.Split(os.Getenv("ADMIN_EMAILS"), ",")))
	admin.GET("/dashboard", shortener.AdminDashboardHandler(store))
	e.GET("/s/:code", shortener.RedirectHandler(store))

	log.Printf("URL shortener listening on :%s", port)
	if err := e.Start(":" + port); err != nil {
		log.Fatal(err)
	}
}
