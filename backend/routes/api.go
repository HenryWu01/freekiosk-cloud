package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"freekiosk-cloud/app/http/controllers"
	appmw "freekiosk-cloud/app/middleware"
	"freekiosk-cloud/app/services"
)

// API registers the FreeKiosk Cloud Device Protocol under /api/v1
// (matching src/utils/CloudSyncService.ts & CloudCommandService.ts).
// Trailing slashes are normalized globally by appmw.NormalizeTrailingSlash.
func API(route *routing.Router, _ *config.Config) {
	jsonLimits := web.Limits{
		Body:   services.MaxJSONBytes,
		Fields: 20_000,
	}

	// 1. Device enrollment (token-authenticated in request body)
	route.Limits(jsonLimits).Post("/devices/enroll", controllers.Enroll).Name("api.devices.enroll")

	// 2. Per-device Bearer-authenticated endpoints
	device := route.Prefix("/devices/{deviceId}").Middleware(appmw.RequireDevice{})
	device.Get("/ws", controllers.DeviceWebSocket).Name("api.devices.ws")
	device.Limits(jsonLimits).Post("/heartbeat", controllers.Heartbeat).Name("api.devices.heartbeat")
	device.Get("/updates", controllers.Updates).Name("api.devices.updates")
	device.Get("/commands", controllers.Commands).Name("api.devices.commands")
	device.Limits(web.Limits{
		Body:    services.MaxScreenshotBytes,
		Uploads: services.MaxScreenshotBytes,
		Files:   4,
	}).Post("/screenshot", controllers.UploadScreenshot).Name("api.devices.screenshot")
	device.Post("/unenroll", controllers.Unenroll).Name("api.devices.unenroll")

	// 3. Command & OTA update result reporting (any active device)
	route.Middleware(appmw.RequireAnyDevice{}).
		Limits(jsonLimits).
		Post("/commands/{commandId}/result", controllers.CommandResult).
		Name("api.commands.result")

	// 4. Authenticated APK binary download (device API key or admin token)
	route.Middleware(appmw.RequireDeviceOrAdmin{}).
		Get("/apks/{filename}", controllers.DownloadAPK).
		Name("api.apks.download")
}
