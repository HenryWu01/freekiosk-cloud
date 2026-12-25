package controllers

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/web"

	"freekiosk-cloud/app/services"
)

// Health handles GET /health
func Health(r *web.Request) *web.Response {
	return jsonRes(http.StatusOK, map[string]any{
		"status":      "ok",
		"server_time": services.FormatTime(time.Now().UTC()),
	})
}

// ServeSPA serves the compiled React frontend bundle when present, with client-side route fallback.
func ServeSPA(r *web.Request) *web.Response {
	svc := services.From(r)
	distDir := svc.FrontendDistDir
	if distDir == "" {
		return jsonRes(http.StatusOK, map[string]any{
			"name":   svc.OrgName,
			"status": "running",
			"hint":   "Build frontend (cd frontend && npm run build) or run Vite dev server to open the Admin Console.",
		})
	}

	absDist, err := filepath.Abs(distDir)
	if err != nil {
		absDist = distDir
	}
	indexPath := filepath.Join(absDist, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		return jsonRes(http.StatusOK, map[string]any{
			"name":   svc.OrgName,
			"status": "running",
			"hint":   "Frontend dist/index.html not built yet. Run `npm run build` in frontend/.",
		})
	}

	reqPath := strings.TrimPrefix(filepath.Clean(r.URL.Path), string(filepath.Separator))
	if reqPath != "" && reqPath != "." && !strings.HasPrefix(reqPath, "..") {
		candidate := filepath.Join(absDist, reqPath)
		absCand, err := filepath.Abs(candidate)
		if err == nil && strings.HasPrefix(absCand, absDist+string(filepath.Separator)) {
			if info, err := os.Stat(absCand); err == nil && !info.IsDir() {
				res := web.File(absCand)
				if strings.HasPrefix(r.URL.Path, "/assets/") {
					res = res.WithHeader("Cache-Control", "public, max-age=31536000, immutable")
				}
				return res
			}
		}
	}

	return web.File(indexPath).WithHeader("Cache-Control", "no-store")
}
