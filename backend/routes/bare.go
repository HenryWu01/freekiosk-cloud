package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"freekiosk-cloud/app/http/controllers"
	appmw "freekiosk-cloud/app/middleware"
	"freekiosk-cloud/app/services"
)

// Bare registers health checks, the Bearer-authenticated Admin REST API (/admin/*),
// and the compiled React SPA fallback.
func Bare(route *routing.Router, _ *config.Config) {
	route.Get("/health", controllers.Health).Name("health")

	jsonLimits := web.Limits{
		Body:   services.MaxJSONBytes,
		Fields: 20_000,
	}
	apkUploadLimits := web.Limits{
		Body:    services.MaxUploadBytes,
		Uploads: services.MaxUploadBytes,
		Files:   2,
	}

	admin := route.Prefix("/admin").Middleware(appmw.RequireAdmin{}).JSON()
	admin.Get("/overview", controllers.Overview).Name("admin.overview")

	admin.Limits(jsonLimits).Post("/tokens", controllers.CreateToken).Name("admin.tokens.create")
	admin.Delete("/tokens/{token}", controllers.DeleteToken).Name("admin.tokens.delete")

	admin.Get("/devices", controllers.ListDevices).Name("admin.devices.index")
	admin.Get("/devices/{deviceId}/config", controllers.GetDeviceConfig).Name("admin.devices.config.show")
	admin.Limits(jsonLimits).Post("/devices/{deviceId}/config", controllers.PushDeviceConfig).Name("admin.devices.config.push")
	admin.Post("/devices/{deviceId}/force-unenroll", controllers.ForceUnenrollDevice).Name("admin.devices.force_unenroll")
	admin.Delete("/devices/{deviceId}", controllers.DeleteDevice).Name("admin.devices.delete")
	admin.Get("/devices/{deviceId}/screenshot", controllers.GetDeviceScreenshot).Name("admin.devices.screenshot")

	admin.Get("/apks", controllers.ListAPKs).Name("admin.apks.index")
	admin.Limits(apkUploadLimits).Put("/apks/{filename}", controllers.UploadAPK).Name("admin.apks.upload")
	admin.Delete("/apks/{filename}", controllers.DeleteAPK).Name("admin.apks.delete")

	admin.Limits(jsonLimits).Post("/updates", controllers.QueueUpdates).Name("admin.updates.create")
	admin.Limits(jsonLimits).Post("/commands", controllers.QueueCommands).Name("admin.commands.create")

	// Serve built React Admin Console at / and any SPA sub-route
	route.Get("/", controllers.ServeSPA).Name("spa.index")
	route.Fallback(controllers.ServeSPA).Name("spa.fallback")
}
