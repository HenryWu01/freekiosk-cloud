package app

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"

	appmw "freekiosk-cloud/app/middleware"
	"freekiosk-cloud/app/services"
	"freekiosk-cloud/routes"
)

// Server bundles the Laravel Go HTTP application with the GORM-backed CloudService.
type Server struct {
	App     *laravel.App
	Service *services.CloudService
}

// Options configures the Open FreeKiosk Cloud application.
type Options struct {
	DataDir         string
	DBPath          string
	AdminToken      string
	EncryptionKey   string
	OrgName         string
	PublicBaseURL   string
	IsNativeTLS     bool
	FrontendDistDir string
	QuietLogs       bool
}

// Close releases both the Laravel Go application and the GORM database handle.
func (s *Server) Close() error {
	var firstErr error
	if s.App != nil {
		if err := s.App.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if s.Service != nil {
		if err := s.Service.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// New constructs a fully wired Official Laravel Go + GORM Open FreeKiosk Cloud server.
func New(opts Options) (*Server, error) {
	svc, err := services.NewCloudService(services.Options{
		DataDir:         opts.DataDir,
		DBPath:          opts.DBPath,
		AdminToken:      opts.AdminToken,
		EncryptionKey:   opts.EncryptionKey,
		OrgName:         opts.OrgName,
		PublicBaseURL:   opts.PublicBaseURL,
		IsNativeTLS:     opts.IsNativeTLS,
		FrontendDistDir: opts.FrontendDistDir,
	})
	if err != nil {
		return nil, err
	}

	cfg := config.Default()
	cfg.App.Name = svc.OrgName
	cfg.App.Env = config.Production
	cfg.App.Debug = false
	cfg.App.Key = generateAppKey()
	cfg.App.BasePath = svc.DataDir
	cfg.Cache.Store = "memory"
	cfg.Session.Driver = "memory"

	var logger *slog.Logger
	if opts.QuietLogs {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	} else {
		logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}

	laravelApp, err := laravel.New(laravel.Options{
		Config: cfg,
		Logger: logger,
		Services: func(*config.Env, *laravel.App) any {
			return svc
		},
		Routes: laravel.Routes{
			APIPrefix: "/api/v1",
			API:       routes.API,
			Bare:      routes.Bare,
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			// Preserve FreeKiosk device JSON configs losslessly and allow LAN/IP/tunnel hosts
			m.Remove(
				middleware.TrustHosts{},
				middleware.TrimStrings{},
				middleware.ConvertEmptyStrings{},
				middleware.SpoofMethods{},
				middleware.EncryptCookies{},
				middleware.StartSession{},
				middleware.ValidateCSRFToken{},
			)
			// Enable CORS across both device API and Admin REST API (for Vite dev server & tools)
			m.Replace(middleware.HandleCORS{
				Paths:          []string{"api/*", "admin/*", "health"},
				AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
				AllowedHeaders: []string{"Content-Type", "Authorization"},
			})
			// Normalize FreeKiosk's trailing-slash URLs (e.g. /api/v1/devices/enroll/) before routing
			m.Global.Prepend(appmw.NormalizeTrailingSlash{})
			// Trust reverse proxies (Caddy / Nginx / Cloudflare Tunnel) for X-Forwarded-* headers
			m.Proxies = []string{"*"}
		},
	})
	if err != nil {
		_ = svc.Close()
		return nil, fmt.Errorf("boot laravel app: %w", err)
	}

	return &Server{
		App:     laravelApp,
		Service: svc,
	}, nil
}

func generateAppKey() string {
	var key [32]byte
	_, _ = rand.Read(key[:])
	return "base64:" + base64.StdEncoding.EncodeToString(key[:])
}
