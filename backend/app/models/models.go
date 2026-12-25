package models

import (
	"time"

	"gorm.io/gorm"
)

// Setting persists server-level metadata such as generated admin token, encryption key,
// organization name, and alert rule thresholds.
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

// ConfigProfile stores a reusable FreeKiosk configuration template (nested general/display/security/advanced JSON)
// plus optional AES-256-GCM encrypted sensitive_config secrets.
type ConfigProfile struct {
	ID                 string    `gorm:"primaryKey;size:64" json:"id"`
	Name               string    `gorm:"size:128;not null" json:"name"`
	Description        string    `gorm:"size:512;not null;default:''" json:"description"`
	ConfigJSON         string    `gorm:"type:text;not null;default:'{}'" json:"-"`
	SensitiveConfigEnc string    `gorm:"type:text;not null;default:''" json:"-"`
	Version            int       `gorm:"not null;default:1" json:"version"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// DeviceGroup organizes kiosks by site/floor/line for bulk OTA, bulk commands, and shared ConfigProfile binding.
// SyncMode defaults to "managed" (official Cloud behavior: auto-apply bound Profile & remediate local drift)
// or "monitor_only" (sync_action: "none").
type DeviceGroup struct {
	ID          string    `gorm:"primaryKey;size:64" json:"id"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	Description string    `gorm:"size:512;not null;default:''" json:"description"`
	ProfileID   *string   `gorm:"index;size:64" json:"profile_id"`
	SyncMode    string    `gorm:"size:32;not null;default:'managed'" json:"sync_mode"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Device represents an enrolled FreeKiosk tablet/TV.
// SyncMode: "inherit" (inherits Group SyncMode; or "managed" if a profile is directly bound), "managed", or "monitor_only".
type Device struct {
	DeviceID                  string     `gorm:"primaryKey;size:64" json:"device_id"`
	Name                      string     `gorm:"size:128;not null;default:''" json:"name"`
	GroupID                   *string    `gorm:"index;size:64" json:"group_id"`
	ProfileID                 *string    `gorm:"index;size:64" json:"profile_id"`
	SyncMode                  string     `gorm:"size:32;not null;default:'inherit'" json:"sync_mode"`
	AppliedProfileID          string     `gorm:"size:64;not null;default:''" json:"applied_profile_id"`
	AppliedProfileVersion     int        `gorm:"not null;default:0" json:"applied_profile_version"`
	PendingProfileID          string     `gorm:"size:64;not null;default:''" json:"-"`
	PendingProfileVersion     int        `gorm:"not null;default:0" json:"-"`
	ConfigDrifted             bool       `gorm:"not null;default:false" json:"config_drifted"`
	DriftCount                int        `gorm:"not null;default:0" json:"drift_count"`
	DriftSummaryJSON          string     `gorm:"type:text;not null;default:'[]'" json:"-"`
	LastConfigHash            string     `gorm:"size:64;not null;default:''" json:"-"`
	DriftRemediationAttempts  int        `gorm:"not null;default:0" json:"-"`
	LastOnlineState           string     `gorm:"size:16;not null;default:'online'" json:"-"`
	APIKeyHash                string     `gorm:"uniqueIndex;size:64;not null" json:"-"`
	DeviceInfoJSON            string     `gorm:"type:text;not null;default:'{}'" json:"-"`
	TelemetryJSON             string     `gorm:"type:text;not null;default:'{}'" json:"-"`
	ConfigJSON                string     `gorm:"type:text;not null;default:''" json:"-"`
	SensitiveConfigEnc        string     `gorm:"type:text;not null;default:''" json:"-"`
	ConfigVersion             int        `gorm:"not null;default:0" json:"config_version"`
	ConfigUpdatedAt           *string    `gorm:"size:64" json:"config_updated_at"`
	PendingConfigJSON         string     `gorm:"type:text;not null;default:''" json:"-"`
	PendingSensitiveConfigEnc string     `gorm:"type:text;not null;default:''" json:"-"`
	PendingConfigVersion      int        `gorm:"not null;default:0" json:"-"`
	ForceUnenroll             bool       `gorm:"not null;default:false" json:"force_unenroll"`
	LastSeenAt                *time.Time `gorm:"index" json:"last_seen_at"`
	LastScreenshotAt          *time.Time `json:"last_screenshot_at"`
	UnenrolledAt              *time.Time `gorm:"index" json:"unenrolled_at"`
	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 time.Time  `json:"updated_at"`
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

// ConfigPush tracks every one-shot config push, sensitive credential push (e.g. remote PIN),
// and managed profile sync so they appear in Recent History with pending -> sent -> success status.
type ConfigPush struct {
	ID            string     `gorm:"primaryKey;size:64" json:"id"`
	DeviceID      string     `gorm:"index;size:64;not null" json:"device_id"`
	Kind          string     `gorm:"size:32;not null" json:"kind"` // config_push | sensitive_push | profile_sync
	ConfigVersion int        `gorm:"not null;default:0" json:"config_version"`
	Summary       string     `gorm:"size:255;not null" json:"summary"`
	Detail        string     `gorm:"type:text;not null;default:''" json:"detail"`
	Status        string     `gorm:"index;size:32;not null" json:"status"` // pending | sent | success | error
	CreatedAt     time.Time  `gorm:"index" json:"created_at"`
	SentAt        *time.Time `json:"sent_at"`
	CompletedAt   *time.Time `json:"completed_at"`
}

// ConfigRevision records deduplicated historical snapshots of a device's configuration
// along with field-level diffs for inspection and one-click rollback.
type ConfigRevision struct {
	ID            uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	DeviceID      string    `gorm:"index:idx_cfgrev_dev;size:64;not null" json:"device_id"`
	CreatedAt     time.Time `gorm:"index;not null" json:"created_at"`
	Source        string    `gorm:"size:32;not null" json:"source"`
	ConfigVersion int       `gorm:"not null;default:0" json:"config_version"`
	ConfigHash    string    `gorm:"size:64;not null" json:"config_hash"`
	ConfigJSON    string    `gorm:"type:text;not null" json:"-"`
	DiffJSON      string    `gorm:"type:text;not null;default:'[]'" json:"-"`
	Summary       string    `gorm:"size:255;not null" json:"summary"`
}

// TelemetrySnapshot records periodic historical telemetry samples for diagnosing battery/network/storage issues.
type TelemetrySnapshot struct {
	ID              uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	DeviceID        string    `gorm:"index:idx_tel_dev_time;size:64;not null" json:"device_id"`
	RecordedAt      time.Time `gorm:"index:idx_tel_dev_time;not null" json:"recorded_at"`
	Online          bool      `gorm:"not null;default:true" json:"online"`
	BatteryLevel    *int      `json:"battery_level"`
	BatteryCharging *bool     `json:"battery_charging"`
	WifiSignalDbm   *int      `json:"wifi_signal_dbm"`
	FreeStorageMB   *int      `json:"free_storage_mb"`
	FreeMemoryMB    *int      `json:"free_memory_mb"`
	ScreenOn        *bool     `json:"screen_on"`
	NetworkType     string    `gorm:"size:32;not null;default:''" json:"network_type"`
}

// AuditLog records fleet and operator events for search and CSV export.
type AuditLog struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt  time.Time `gorm:"index;not null" json:"created_at"`
	Actor      string    `gorm:"size:64;not null" json:"actor"`
	Category   string    `gorm:"index;size:32;not null" json:"category"`
	Action     string    `gorm:"index;size:64;not null" json:"action"`
	DeviceID   string    `gorm:"index;size:64;not null;default:''" json:"device_id"`
	Summary    string    `gorm:"size:255;not null" json:"summary"`
	DetailJSON string    `gorm:"type:text;not null;default:''" json:"detail"`
}

// AlertChannel configures an outbound notification target (Webhook, Feishu, WeCom, Slack, Discord, ntfy, Email).
// Secrets/credentials are stored AES-256-GCM encrypted in ConfigEnc.
type AlertChannel struct {
	ID        string    `gorm:"primaryKey;size:64" json:"id"`
	Name      string    `gorm:"size:128;not null" json:"name"`
	Type      string    `gorm:"size:32;not null" json:"type"`
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	ConfigEnc string    `gorm:"type:text;not null" json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AlertEvent logs triggered alerts and cooldown state per device and rule.
type AlertEvent struct {
	ID             uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt      time.Time `gorm:"index;not null" json:"created_at"`
	DeviceID       string    `gorm:"index:idx_alert_dev_rule;size:64;not null" json:"device_id"`
	DeviceName     string    `gorm:"size:128;not null" json:"device_name"`
	RuleType       string    `gorm:"index:idx_alert_dev_rule;size:32;not null" json:"rule_type"`
	Severity       string    `gorm:"size:16;not null" json:"severity"`
	Message        string    `gorm:"size:512;not null" json:"message"`
	DeliveredCount int       `gorm:"not null;default:0" json:"delivered_count"`
	FailedCount    int       `gorm:"not null;default:0" json:"failed_count"`
	DeliveryError  string    `gorm:"type:text;not null;default:''" json:"delivery_error"`
}

// AutoMigrate initializes or upgrades all GORM database tables.
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&Setting{},
		&EnrollmentToken{},
		&ConfigProfile{},
		&DeviceGroup{},
		&Device{},
		&ApkUpdate{},
		&DeviceCommand{},
		&ConfigPush{},
		&ConfigRevision{},
		&TelemetrySnapshot{},
		&AuditLog{},
		&AlertChannel{},
		&AlertEvent{},
	)
}
