package models

import (
	"time"

	"gorm.io/gorm"
)

// Setting persists server-level metadata such as generated admin token and organization name.
type Setting struct {
	Key       string    `gorm:"primaryKey;size:128" json:"key"`
	Value     string    `gorm:"type:text;not null" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// EnrollmentToken authorizes new FreeKiosk devices to enroll via POST /api/v1/devices/enroll/.
type EnrollmentToken struct {
	Token      string     `gorm:"primaryKey;size:64" json:"token"`
	Reusable   bool       `gorm:"not null;default:false" json:"reusable"`
	Note       string     `gorm:"size:255;not null;default:''" json:"note"`
	UsedCount  int        `gorm:"not null;default:0" json:"used_count"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `gorm:"index" json:"created_at"`
}

// Device represents an enrolled FreeKiosk tablet/device.
// By default PendingConfigJSON is empty so /heartbeat/ always returns sync_action: "none"
// and never overwrites local or ADB configuration.
type Device struct {
	DeviceID             string     `gorm:"primaryKey;size:64" json:"device_id"`
	APIKeyHash           string     `gorm:"uniqueIndex;size:64;not null" json:"-"`
	DeviceInfoJSON            string     `gorm:"type:text;not null;default:'{}'" json:"-"`
	TelemetryJSON             string     `gorm:"type:text;not null;default:'{}'" json:"-"`
	ConfigJSON                string     `gorm:"type:text;not null;default:''" json:"-"`
	SensitiveConfigEnc        string     `gorm:"type:text;not null;default:''" json:"-"`
	ConfigVersion             int        `gorm:"not null;default:0" json:"config_version"`
	ConfigUpdatedAt           *string    `gorm:"size:64" json:"config_updated_at"`
	PendingConfigJSON         string     `gorm:"type:text;not null;default:''" json:"-"`
	PendingSensitiveConfigEnc string     `gorm:"type:text;not null;default:''" json:"-"`
	PendingConfigVersion      int        `gorm:"not null;default:0" json:"-"`
	ForceUnenroll        bool       `gorm:"not null;default:false" json:"force_unenroll"`
	LastSeenAt           *time.Time `gorm:"index" json:"last_seen_at"`
	LastScreenshotAt     *time.Time `json:"last_screenshot_at"`
	UnenrolledAt         *time.Time `gorm:"index" json:"unenrolled_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// ApkUpdate represents a queued or executed silent OTA APK installation (FreeKiosk self-update or managed app).
type ApkUpdate struct {
	CommandID           string     `gorm:"primaryKey;size:64" json:"command_id"`
	DeviceID            string     `gorm:"index;size:64;not null" json:"device_id"`
	PackageName         string     `gorm:"size:255;not null" json:"package_name"`
	VersionName         *string    `gorm:"size:128" json:"version_name"`
	ApkFilename         *string    `gorm:"size:255" json:"apk_filename"`
	DownloadURL         *string    `gorm:"type:text" json:"download_url"`
	ResolvedDownloadURL string     `gorm:"type:text;not null;default:''" json:"resolved_download_url,omitempty"`
	Status              string     `gorm:"index;size:32;not null" json:"status"`
	ResultJSON          string     `gorm:"type:text;not null;default:''" json:"-"`
	ErrorMessage        string     `gorm:"type:text;not null;default:''" json:"error_message"`
	CreatedAt           time.Time  `gorm:"index" json:"created_at"`
	SentAt              *time.Time `json:"sent_at"`
	CompletedAt         *time.Time `json:"completed_at"`
}

// DeviceCommand represents a remote command queued for a device via GET /api/v1/devices/{deviceId}/commands/.
type DeviceCommand struct {
	ID           string     `gorm:"primaryKey;size:64" json:"id"`
	DeviceID     string     `gorm:"index;size:64;not null" json:"device_id"`
	Type         string     `gorm:"size:64;not null" json:"type"`
	ParamsJSON   string     `gorm:"type:text;not null;default:'{}'" json:"-"`
	Status       string     `gorm:"index;size:32;not null" json:"status"`
	ResultJSON   string     `gorm:"type:text;not null;default:''" json:"-"`
	ErrorMessage string     `gorm:"type:text;not null;default:''" json:"error_message"`
	CreatedAt    time.Time  `gorm:"index" json:"created_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	SentAt       *time.Time `json:"sent_at"`
	CompletedAt  *time.Time `json:"completed_at"`
}

// AutoMigrate initializes or upgrades all GORM database tables.
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&Setting{},
		&EnrollmentToken{},
		&Device{},
		&ApkUpdate{},
		&DeviceCommand{},
	)
}
