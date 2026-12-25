package middleware

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"freekiosk-cloud/app/models"
	"freekiosk-cloud/app/services"
)

type deviceContextKey struct{}

// DeviceFrom returns the authenticated FreeKiosk device stored by RequireDevice or RequireAnyDevice.
func DeviceFrom(ctx context.Context) *models.Device {
	dev, _ := ctx.Value(deviceContextKey{}).(*models.Device)
	return dev
}

// NormalizeTrailingSlash strips trailing slashes on /api/* and /admin/* paths before routing
// so FreeKiosk's trailing-slash endpoints (e.g. POST /api/v1/devices/enroll/) match directly
// without HTTP 301 redirects.
type NormalizeTrailingSlash struct{}

func (NormalizeTrailingSlash) Handle(r *web.Request, next web.Next) *web.Response {
	p := r.URL.Path
	if len(p) > 1 && strings.HasSuffix(p, "/") && (strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/admin/")) {
		trimmed := strings.TrimRight(p, "/")
		if trimmed == "" {
			trimmed = "/"
		}
		r.URL.Path = trimmed
		if r.URL.RawPath != "" {
			r.URL.RawPath = strings.TrimRight(r.URL.RawPath, "/")
		}
	}
	return next(r)
}

// RequireAdmin guards /admin/* routes with Bearer ADMIN_TOKEN authentication.
type RequireAdmin struct{}

func (RequireAdmin) Handle(r *web.Request, next web.Next) *web.Response {
	svc := services.From(r)
	if !svc.IsAdminToken(r.BearerToken()) {
		return web.JSON(map[string]any{
			"error": "Admin token required (Authorization: Bearer <ADMIN_TOKEN>)",
		}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
	}
	return next(r)
}

// RequireDevice guards /api/v1/devices/{deviceId}/* routes against the matching device's API key.
type RequireDevice struct{}

func (RequireDevice) Handle(r *web.Request, next web.Next) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")
	dev := svc.AuthenticateDevice(deviceID, r.BearerToken())
	if dev == nil {
		return web.JSON(map[string]any{
			"error": "Unauthorized device",
		}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
	}
	return next(r.WithContext(context.WithValue(r.Context(), deviceContextKey{}, dev)))
}

// RequireAnyDevice guards /api/v1/commands/{commandId}/result against any enrolled device's API key.
type RequireAnyDevice struct{}

func (RequireAnyDevice) Handle(r *web.Request, next web.Next) *web.Response {
	svc := services.From(r)
	dev := svc.AuthenticateAnyDevice(r.BearerToken())
	if dev == nil {
		return web.JSON(map[string]any{
			"error": "Unauthorized device",
		}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
	}
	return next(r.WithContext(context.WithValue(r.Context(), deviceContextKey{}, dev)))
}

// RequireDeviceOrAdmin guards /api/v1/apks/{filename} for enrolled devices, admin downloads,
// or signed time-limited Android Setup Wizard Provisioning QR URLs (?exp=...&sig=...).
type RequireDeviceOrAdmin struct{}

func (RequireDeviceOrAdmin) Handle(r *web.Request, next web.Next) *web.Response {
	svc := services.From(r)
	token := r.BearerToken()
	if svc.IsAdminToken(token) {
		return next(r)
	}
	if dev := svc.AuthenticateAnyDevice(token); dev != nil {
		return next(r.WithContext(context.WithValue(r.Context(), deviceContextKey{}, dev)))
	}
	filename := r.PathValue("filename")
	q := r.URL.Query()
	if svc.VerifyAPKDownloadSignature(filename, q.Get("exp"), q.Get("sig")) {
		return next(r)
	}
	return web.JSON(map[string]any{
		"error": "Unauthorized",
	}).WithStatus(http.StatusUnauthorized).WithHeader("Cache-Control", "no-store")
}
