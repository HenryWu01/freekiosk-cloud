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
	route.Get("/admin/ws", controllers.AdminWebSocket).Name("admin.ws")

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
	admin.Limits(jsonLimits).Put("/devices/{deviceId}", controllers.UpdateDeviceSettings).Name("admin.devices.update")
	admin.Get("/devices/{deviceId}/telemetry", controllers.GetDeviceTelemetryHistory).Name("admin.devices.telemetry")
	admin.Get("/devices/{deviceId}/config", controllers.GetDeviceConfig).Name("admin.devices.config.show")
	admin.Limits(jsonLimits).Post("/devices/{deviceId}/config", controllers.PushDeviceConfig).Name("admin.devices.config.push")
	admin.Get("/devices/{deviceId}/config/revisions", controllers.ListDeviceConfigRevisions).Name("admin.devices.config.revisions")
	admin.Post("/devices/{deviceId}/config/revisions/{revisionId}/rollback", controllers.RollbackDeviceConfigRevision).Name("admin.devices.config.rollback")
	admin.Post("/devices/{deviceId}/remediate-drift", controllers.RemediateDeviceDrift).Name("admin.devices.remediate_drift")
	admin.Limits(jsonLimits).Post("/devices/{deviceId}/save-as-profile", controllers.SaveDeviceAsProfile).Name("admin.devices.save_as_profile")
	admin.Post("/devices/{deviceId}/force-unenroll", controllers.ForceUnenrollDevice).Name("admin.devices.force_unenroll")
	admin.Delete("/devices/{deviceId}", controllers.DeleteDevice).Name("admin.devices.delete")
	admin.Get("/devices/{deviceId}/screenshot", controllers.GetDeviceScreenshot).Name("admin.devices.screenshot")

	// Fleet Groups & Config Profiles
	admin.Get("/groups", controllers.ListGroups).Name("admin.groups.index")
	admin.Limits(jsonLimits).Post("/groups", controllers.CreateGroup).Name("admin.groups.create")
	admin.Limits(jsonLimits).Put("/groups/{groupId}", controllers.UpdateGroup).Name("admin.groups.update")
	admin.Delete("/groups/{groupId}", controllers.DeleteGroup).Name("admin.groups.delete")

	admin.Get("/profiles", controllers.ListProfiles).Name("admin.profiles.index")
	admin.Limits(jsonLimits).Post("/profiles", controllers.CreateProfile).Name("admin.profiles.create")
	admin.Limits(jsonLimits).Put("/profiles/{profileId}", controllers.UpdateProfile).Name("admin.profiles.update")
	admin.Delete("/profiles/{profileId}", controllers.DeleteProfile).Name("admin.profiles.delete")

	// Zero-touch Android Device Owner Provisioning QR
	admin.Limits(jsonLimits).Post("/provisioning-qr", controllers.GenerateProvisioningQR).Name("admin.provisioning_qr.create")

	// Alerts & Notification Channels
	admin.Get("/alerts", controllers.GetAlertsOverview).Name("admin.alerts.index")
	admin.Limits(jsonLimits).Put("/alerts/rules", controllers.UpdateAlertRules).Name("admin.alerts.rules.update")
	admin.Limits(jsonLimits).Post("/alerts/channels", controllers.CreateAlertChannel).Name("admin.alerts.channels.create")
	admin.Limits(jsonLimits).Put("/alerts/channels/{channelId}", controllers.UpdateAlertChannel).Name("admin.alerts.channels.update")
	admin.Delete("/alerts/channels/{channelId}", controllers.DeleteAlertChannel).Name("admin.alerts.channels.delete")
	admin.Post("/alerts/channels/{channelId}/test", controllers.TestAlertChannel).Name("admin.alerts.channels.test")
	admin.Post("/alerts/evaluate", controllers.EvaluateAlertsNow).Name("admin.alerts.evaluate")

	// Audit Logs & CSV Export
	admin.Get("/audit-logs", controllers.ListAuditLogs).Name("admin.audit_logs.index")
	admin.Get("/audit-logs/export.csv", controllers.ExportAuditLogsCSV).Name("admin.audit_logs.export")

	admin.Get("/apks", controllers.ListAPKs).Name("admin.apks.index")
	admin.Limits(apkUploadLimits).Put("/apks/{filename}", controllers.UploadAPK).Name("admin.apks.upload")
	admin.Delete("/apks/{filename}", controllers.DeleteAPK).Name("admin.apks.delete")

	admin.Limits(jsonLimits).Post("/updates", controllers.QueueUpdates).Name("admin.updates.create")
	admin.Limits(jsonLimits).Post("/commands", controllers.QueueCommands).Name("admin.commands.create")

	// Serve built React Admin Console at / and any SPA sub-route
	route.Get("/", controllers.ServeSPA).Name("spa.index")
	route.Fallback(controllers.ServeSPA).Name("spa.fallback")
}
