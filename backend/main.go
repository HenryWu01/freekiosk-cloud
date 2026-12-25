package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"freekiosk-cloud/app"
)

func main() {
	host := envOr("HOST", "0.0.0.0")
	port := envOr("PORT", "8787")
	dataDir := envOr("DATA_DIR", filepath.Join(".", "data"))
	dbPath := os.Getenv("DB_PATH")
	adminToken := os.Getenv("ADMIN_TOKEN")
	encryptionKey := os.Getenv("ENCRYPTION_KEY")
	orgName := envOr("ORG_NAME", "FreeKiosk Local Cloud")
	publicBaseURL := strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/")
	tlsCert := os.Getenv("TLS_CERT")
	tlsKey := os.Getenv("TLS_KEY")
	isNativeTLS := tlsCert != "" && tlsKey != ""

	frontendDist := os.Getenv("FRONTEND_DIST")
	if frontendDist == "" {
		// Default sibling ../frontend/dist when running from backend/
		candidates := []string{
			filepath.Join("..", "frontend", "dist"),
			filepath.Join(".", "frontend", "dist"),
			filepath.Join(".", "dist"),
		}
		for _, c := range candidates {
			if info, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !info.IsDir() {
				if abs, err := filepath.Abs(c); err == nil {
					frontendDist = abs
				} else {
					frontendDist = c
				}
				break
			}
		}
	} else if abs, err := filepath.Abs(frontendDist); err == nil {
		frontendDist = abs
	}

	srv, err := app.New(app.Options{
		DataDir:         dataDir,
		DBPath:          dbPath,
		AdminToken:      adminToken,
		EncryptionKey:   encryptionKey,
		OrgName:         orgName,
		PublicBaseURL:   publicBaseURL,
		IsNativeTLS:     isNativeTLS,
		FrontendDistDir: frontendDist,
	})
	if err != nil {
		log.Fatalf("Failed to initialize FreeKiosk Mock Cloud server: %v", err)
	}
	defer srv.Close()

	addr := fmt.Sprintf("%s:%s", host, port)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.App,
		ReadHeaderTimeout: 15 * time.Second,
	}

	proto := "http"
	if isNativeTLS {
		proto = "https"
	}
	displayHost := host
	if displayHost == "0.0.0.0" || displayHost == "" {
		displayHost = "localhost"
	}
	displayBase := publicBaseURL
	if displayBase == "" {
		displayBase = fmt.Sprintf("%s://%s:%s", proto, displayHost, port)
	}

	fmt.Println("")
	fmt.Println("=== FreeKiosk Lightweight Mock Cloud Server (Go + GORM + Laravel Go) ===")
	fmt.Printf("Listening:      %s://%s\n", proto, addr)
	fmt.Printf("Public URL:     %s\n", displayBase)
	fmt.Printf("SQLite DB:      %s\n", srv.Service.DBPath)
	fmt.Printf("APKs dir:       %s\n", srv.Service.APKsDir)
	if frontendDist != "" {
		fmt.Printf("Admin Console:  %s (serving %s)\n", displayBase, frontendDist)
	} else {
		fmt.Printf("Admin Console:  not built yet (run `npm run dev` or `npm run build` in ../frontend)\n")
	}
	fmt.Printf("Admin token:    %s\n", srv.Service.AdminToken)
	fmt.Printf("Config sync:    cloud-authoritative managed mode (automatic drift detection & remediation)\n")
	fmt.Printf("WebSocket:      /api/v1/devices/{id}/ws & /admin/ws (coder/websocket)\n")
	if !strings.HasPrefix(strings.ToLower(displayBase), "https://") {
		fmt.Println("")
		fmt.Println("NOTE: FreeKiosk ManagedAppInstaller requires HTTPS for APK downloads.")
		fmt.Println("      Put this server behind HTTPS (Caddy/Nginx/Cloudflare Tunnel) and set")
		fmt.Println("      PUBLIC_BASE_URL=https://your-host, or pass TLS_CERT & TLS_KEY.")
	}
	fmt.Println("")

	monitorCtx, cancelMonitor := context.WithCancel(context.Background())
	defer cancelMonitor()
	srv.Service.StartAlertMonitor(monitorCtx)

	errCh := make(chan error, 1)
	go func() {
		if isNativeTLS {
			errCh <- httpServer.ListenAndServeTLS(tlsCert, tlsKey)
		} else {
			errCh <- httpServer.ListenAndServe()
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("Received signal %s, shutting down...", sig)
		cancelMonitor()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("Graceful shutdown error: %v", err)
		}
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server error: %v", err)
		}
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
