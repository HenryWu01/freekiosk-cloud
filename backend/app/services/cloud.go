package services

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	laravel "go.laravel.com"
	"go.laravel.com/web"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"freekiosk-cloud/app/models"
)

const (
	MaxJSONBytes       = 5 * 1024 * 1024
	MaxUploadBytes     = 250 * 1024 * 1024
	MaxScreenshotBytes = 20 * 1024 * 1024
	MinAPKBytes        = 50_000
	OnlineThreshold    = 90 * time.Second
)

var (
	safeFilenameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+\.apk$`)
	packageNameRe  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)+$`)

	AllowedCommands = map[string]bool{
		"screen_on":        true,
		"screen_off":       true,
		"reload":           true,
		"screensaver_on":   true,
		"screensaver_off":  true,
		"wake":             true,
		"speak":            true,
		"play_sound":       true,
		"audio_stop":       true,
		"reboot":           true,
		"clear_cache":      true,
		"toast":            true,
		"execute_js":       true,
		"launch_app":       true,
		"screenshot":       true,
		"add_wifi_network": true,
	}
)

// Options configures the CloudService.
type Options struct {
	DataDir         string
	DBPath          string
	AdminToken      string
	EncryptionKey   string
	OrgName         string
	PublicBaseURL   string
	IsNativeTLS     bool
	FrontendDistDir string
}

// APKInfo describes a stored APK binary ready for silent OTA deployment.
type APKInfo struct {
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"size_bytes"`
	UpdatedAt string `json:"updated_at"`
	SHA256    string `json:"sha256"`
}

// DeviceSummary is the sanitized admin-facing representation of an enrolled device.
type DeviceSummary struct {
	DeviceID                  string         `json:"device_id"`
	Name                      string         `json:"name"`
	GroupID                   *string        `json:"group_id"`
	GroupName                 string         `json:"group_name"`
	ProfileID                 *string        `json:"profile_id"`
	EffectiveProfileID        string         `json:"effective_profile_id"`
	EffectiveProfileName      string         `json:"effective_profile_name"`
	EffectiveProfileVersion   int            `json:"effective_profile_version"`
	ProfileSource             string         `json:"profile_source"`
	SyncMode                  string            `json:"sync_mode"`
	EffectiveSyncMode         string            `json:"effective_sync_mode"`
	AppliedProfileID          string            `json:"applied_profile_id"`
	AppliedProfileVersion     int               `json:"applied_profile_version"`
	ConfigDrifted             bool              `json:"config_drifted"`
	DriftCount                int               `json:"drift_count"`
	DriftItems                []ConfigDiffEntry `json:"drift_items"`
	CreatedAt                 string            `json:"created_at"`
	LastSeenAt                *string        `json:"last_seen_at"`
	Online                    bool           `json:"online"`
	WSConnected               bool           `json:"ws_connected"`
	Transport                 string         `json:"transport"`
	UnenrolledAt              *string        `json:"unenrolled_at"`
	ForceUnenroll             bool           `json:"force_unenroll"`
	SerialNumber              string         `json:"serial_number"`
	IMEI                      string         `json:"imei"`
	DeviceInfo                map[string]any `json:"device_info"`
	Telemetry                 map[string]any `json:"telemetry"`
	ConfigVersion             int            `json:"config_version"`
	ConfigUpdatedAt           *string        `json:"config_updated_at"`
	HasPendingConfig          bool           `json:"has_pending_config"`
	HasPendingSensitiveConfig bool           `json:"has_pending_sensitive_config"`
	HasSensitiveConfig        bool           `json:"has_sensitive_config"`
	PendingCommands           int            `json:"pending_commands"`
	HasScreenshot             bool           `json:"has_screenshot"`
}

// CloudService coordinates GORM persistence, APK/screenshot file storage, and FreeKiosk auth.
type CloudService struct {
	DB              *gorm.DB
	DataDir         string
	DBPath          string
	APKsDir         string
	ScreenshotsDir  string
	AdminToken      string
	OrgName         string
	PublicBaseURL   string
	IsNativeTLS     bool
	FrontendDistDir string
	WSHub           *WSHub
	encKey          []byte
}

// From retrieves the registered CloudService from a Laravel Go request/application context.
func From(ctx context.Context) *CloudService {
	return laravel.ServicesOf[*CloudService](ctx)
}

// NewCloudService opens the GORM SQLite database, migrates tables, and initializes storage directories.
func NewCloudService(opts Options) (*CloudService, error) {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = filepath.Join(".", "data")
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve data dir: %w", err)
	}

	apksDir := filepath.Join(absDataDir, "apks")
	screenshotsDir := filepath.Join(absDataDir, "screenshots")
	for _, dir := range []string{absDataDir, apksDir, screenshotsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = filepath.Join(absDataDir, "cloud.db")
	}
	absDBPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, fmt.Errorf("resolve db path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absDBPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db parent dir: %w", err)
	}

	dsn := fmt.Sprintf("%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", filepath.ToSlash(absDBPath))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("open gorm sqlite db: %w", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		// SQLite performs best with a single writer connection in WAL mode.
		sqlDB.SetMaxOpenConns(1)
	}

	if err := models.AutoMigrate(db); err != nil {
		return nil, fmt.Errorf("gorm automigrate: %w", err)
	}

	svc := &CloudService{
		DB:              db,
		DataDir:         absDataDir,
		DBPath:          absDBPath,
		APKsDir:         apksDir,
		ScreenshotsDir:  screenshotsDir,
		PublicBaseURL:   strings.TrimRight(strings.TrimSpace(opts.PublicBaseURL), "/"),
		IsNativeTLS:     opts.IsNativeTLS,
		FrontendDistDir: opts.FrontendDistDir,
		WSHub:           NewWSHub(),
	}

	adminToken, err := svc.loadOrCreateSetting("admin_token", strings.TrimSpace(opts.AdminToken), func() string {
		return RandomHex(24)
	})
	if err != nil {
		return nil, err
	}
	orgName, err := svc.loadOrCreateSetting("organization_name", strings.TrimSpace(opts.OrgName), func() string {
		return "Open FreeKiosk Cloud"
	})
	if err != nil {
		return nil, err
	}
	svc.AdminToken = adminToken
	svc.OrgName = orgName

	encKeyRaw, err := svc.loadOrCreateSetting("encryption_key", strings.TrimSpace(opts.EncryptionKey), func() string {
		return RandomHex(32)
	})
	if err != nil {
		return nil, err
	}
	encKey, err := decodeEncryptionKey(encKeyRaw)
	if err != nil {
		return nil, fmt.Errorf("invalid ENCRYPTION_KEY: %w", err)
	}
	svc.encKey = encKey

	return svc, nil
}

// Close shuts down active WebSockets and the underlying GORM SQL connection cleanly.
func (s *CloudService) Close() error {
	if s == nil {
		return nil
	}
	if s.WSHub != nil {
		s.WSHub.Close()
	}
	if s.DB == nil {
		return nil
	}
	sqlDB, err := s.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func (s *CloudService) loadOrCreateSetting(key, override string, defaultFn func() string) (string, error) {
	if override != "" {
		rec := models.Setting{Key: key, Value: override, UpdatedAt: time.Now().UTC()}
		if err := s.DB.Save(&rec).Error; err != nil {
			return "", fmt.Errorf("save setting %s: %w", key, err)
		}
		return override, nil
	}

	var existing models.Setting
	err := s.DB.First(&existing, "key = ?", key).Error
	if err == nil && existing.Value != "" {
		return existing.Value, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", fmt.Errorf("load setting %s: %w", key, err)
	}

	val := defaultFn()
	rec := models.Setting{Key: key, Value: val, UpdatedAt: time.Now().UTC()}
	if err := s.DB.Save(&rec).Error; err != nil {
		return "", fmt.Errorf("persist setting %s: %w", key, err)
	}
	return val, nil
}

// ResolveBaseURL computes the externally reachable scheme + host for APK download URLs.
func (s *CloudService) ResolveBaseURL(r *web.Request) string {
	if s.PublicBaseURL != "" {
		return s.PublicBaseURL
	}
	proto := "http"
	if s.IsNativeTLS || r.TLS != nil {
		proto = "https"
	}
	if xfProto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); xfProto != "" {
		proto = strings.TrimSpace(strings.Split(xfProto, ",")[0])
	}
	host := r.Host
	if xfHost := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfHost != "" {
		host = strings.TrimSpace(strings.Split(xfHost, ",")[0])
	}
	if host == "" {
		host = "localhost:8787"
	}
	return strings.TrimRight(fmt.Sprintf("%s://%s", proto, host), "/")
}

// IsAdminToken performs a constant-time check against the configured admin token.
func (s *CloudService) IsAdminToken(token string) bool {
	if token == "" || s.AdminToken == "" {
		return false
	}
	return SafeEqualHex(SHA256Hex(token), SHA256Hex(s.AdminToken))
}

// AuthenticateDevice validates Bearer auth for a specific enrolled device.
func (s *CloudService) AuthenticateDevice(deviceID, token string) *models.Device {
	if deviceID == "" || token == "" {
		return nil
	}
	var dev models.Device
	if err := s.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil {
		return nil
	}
	if dev.UnenrolledAt != nil {
		return nil
	}
	if !SafeEqualHex(SHA256Hex(token), dev.APIKeyHash) {
		return nil
	}
	return &dev
}

// AuthenticateAnyDevice validates Bearer auth against any active enrolled device.
func (s *CloudService) AuthenticateAnyDevice(token string) *models.Device {
	if token == "" {
		return nil
	}
	hash := SHA256Hex(token)
	var dev models.Device
	if err := s.DB.Where("api_key_hash = ? AND unenrolled_at IS NULL", hash).First(&dev).Error; err != nil {
		return nil
	}
	if !SafeEqualHex(hash, dev.APIKeyHash) {
		return nil
	}
	return &dev
}

// PendingCountFor counts queued APK updates and non-expired pending commands for a device.
func (s *CloudService) PendingCountFor(deviceID string) int {
	var pendingUpdates int64
	s.DB.Model(&models.ApkUpdate{}).
		Where("device_id = ? AND status = ?", deviceID, "pending").
		Count(&pendingUpdates)

	now := time.Now().UTC()
	var pendingCommands int64
	s.DB.Model(&models.DeviceCommand{}).
		Where("device_id = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)", deviceID, "pending", now).
		Count(&pendingCommands)

	return int(pendingUpdates + pendingCommands)
}

// ResolveTargetDeviceIDs expands "all", "group:<id>", or a single device ID to active device IDs.
func (s *CloudService) ResolveTargetDeviceIDs(target string) []string {
	target = strings.TrimSpace(target)
	if target == "" || target == "all" {
		var devices []models.Device
		s.DB.Select("device_id").Where("unenrolled_at IS NULL").Find(&devices)
		ids := make([]string, 0, len(devices))
		for _, d := range devices {
			ids = append(ids, d.DeviceID)
		}
		return ids
	}

	if strings.HasPrefix(target, "group:") {
		groupID := strings.TrimSpace(strings.TrimPrefix(target, "group:"))
		if groupID == "" {
			return nil
		}
		var devices []models.Device
		s.DB.Select("device_id").Where("group_id = ? AND unenrolled_at IS NULL", groupID).Find(&devices)
		ids := make([]string, 0, len(devices))
		for _, d := range devices {
			ids = append(ids, d.DeviceID)
		}
		return ids
	}

	var dev models.Device
	if err := s.DB.Select("device_id").Where("device_id = ? AND unenrolled_at IS NULL", target).First(&dev).Error; err != nil {
		return nil
	}
	return []string{dev.DeviceID}
}

// SanitizeDeviceForAdmin builds the admin overview JSON representation for a device.
func (s *CloudService) SanitizeDeviceForAdmin(dev *models.Device) DeviceSummary {
	now := time.Now().UTC()
	wsConnected := dev.UnenrolledAt == nil && s.WSHub.IsDeviceConnected(dev.DeviceID)
	online := wsConnected
	var lastSeenStr *string
	if dev.LastSeenAt != nil {
		str := FormatTime(*dev.LastSeenAt)
		lastSeenStr = &str
		if dev.UnenrolledAt == nil && now.Sub(*dev.LastSeenAt) < OnlineThreshold {
			online = true
		}
	}
	transport := "http"
	if wsConnected {
		transport = "websocket"
	}
	var unenrolledStr *string
	if dev.UnenrolledAt != nil {
		str := FormatTime(*dev.UnenrolledAt)
		unenrolledStr = &str
	}

	resolved := s.ResolveDeviceSync(dev)
	effProfID := ""
	effProfName := ""
	effProfVer := 0
	if resolved.Profile != nil {
		effProfID = resolved.Profile.ID
		effProfName = resolved.Profile.Name
		effProfVer = resolved.Profile.Version
	}
	syncMode := dev.SyncMode
	if syncMode == "" {
		syncMode = SyncModeInherit
	}

	driftItems := make([]ConfigDiffEntry, 0)
	if strings.TrimSpace(dev.DriftSummaryJSON) != "" {
		_ = json.Unmarshal([]byte(dev.DriftSummaryJSON), &driftItems)
	}

	deviceInfo := DecodeJSONMap(dev.DeviceInfoJSON)
	telemetry := DecodeJSONMap(dev.TelemetryJSON)
	sysTel, _ := telemetry["system"].(map[string]any)
	serialNumber := firstNonEmptyString(
		stringFromMap(sysTel, "serial_number"),
		stringFromMap(deviceInfo, "serial_number"),
	)
	imei := firstNonEmptyString(
		stringFromMap(sysTel, "imei"),
		stringFromMap(deviceInfo, "imei"),
	)

	_, screenshotErr := os.Stat(s.ScreenshotPath(dev.DeviceID))
	return DeviceSummary{
		DeviceID:                  dev.DeviceID,
		Name:                      dev.Name,
		GroupID:                   dev.GroupID,
		GroupName:                 resolved.GroupName,
		ProfileID:                 dev.ProfileID,
		EffectiveProfileID:        effProfID,
		EffectiveProfileName:      effProfName,
		EffectiveProfileVersion:   effProfVer,
		ProfileSource:             resolved.ProfileSource,
		SyncMode:                  syncMode,
		EffectiveSyncMode:         resolved.EffectiveSyncMode,
		AppliedProfileID:          dev.AppliedProfileID,
		AppliedProfileVersion:     dev.AppliedProfileVersion,
		ConfigDrifted:             dev.ConfigDrifted,
		DriftCount:                dev.DriftCount,
		DriftItems:                driftItems,
		CreatedAt:                 FormatTime(dev.CreatedAt),
		LastSeenAt:                lastSeenStr,
		Online:                    online,
		WSConnected:               wsConnected,
		Transport:                 transport,
		UnenrolledAt:              unenrolledStr,
		ForceUnenroll:             dev.ForceUnenroll,
		SerialNumber:              serialNumber,
		IMEI:                      imei,
		DeviceInfo:                deviceInfo,
		Telemetry:                 telemetry,
		ConfigVersion:             dev.ConfigVersion,
		ConfigUpdatedAt:           dev.ConfigUpdatedAt,
		HasPendingConfig:          dev.PendingConfigJSON != "" || dev.PendingSensitiveConfigEnc != "",
		HasPendingSensitiveConfig: dev.PendingSensitiveConfigEnc != "",
		HasSensitiveConfig:        dev.SensitiveConfigEnc != "",
		PendingCommands:           s.PendingCountFor(dev.DeviceID),
		HasScreenshot:             screenshotErr == nil,
	}
}

const encPrefix = "enc:v1:"

func decodeEncryptionKey(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "base64:") {
		key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, "base64:"))
		if err != nil {
			return nil, err
		}
		if len(key) != 32 {
			return nil, fmt.Errorf("expected 32-byte key, got %d bytes", len(key))
		}
		return key, nil
	}
	if len(trimmed) == 64 {
		if key, err := hex.DecodeString(trimmed); err == nil && len(key) == 32 {
			return key, nil
		}
	}
	// Derive deterministic 32-byte key if user supplied an arbitrary passphrase
	sum := sha256.Sum256([]byte(trimmed))
	return sum[:], nil
}

// EncryptJSON encrypts a JSON-serializable payload with AES-256-GCM.
func (s *CloudService) EncryptJSON(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	plaintext, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.encKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, nil)
	return encPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptJSONMap decrypts an AES-256-GCM payload back into a map[string]any.
func (s *CloudService) DecryptJSONMap(ciphertext string) (map[string]any, error) {
	if strings.TrimSpace(ciphertext) == "" {
		return nil, nil
	}
	if !strings.HasPrefix(ciphertext, encPrefix) {
		return nil, errors.New("unsupported ciphertext format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, encPrefix))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(s.encKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if err := json.Unmarshal(plaintext, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAPKs scans the managed APKs directory and computes size/SHA-256 metadata.
func (s *CloudService) ListAPKs() ([]APKInfo, error) {
	entries, err := os.ReadDir(s.APKsDir)
	if err != nil {
		return nil, err
	}
	list := make([]APKInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !IsValidAPKFilename(entry.Name()) {
			continue
		}
		fullPath := filepath.Join(s.APKsDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		hash, err := SHA256FileHex(fullPath)
		if err != nil {
			continue
		}
		list = append(list, APKInfo{
			Filename:  entry.Name(),
			SizeBytes: info.Size(),
			UpdatedAt: FormatTime(info.ModTime().UTC()),
			SHA256:    hash,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].UpdatedAt > list[j].UpdatedAt
	})
	return list, nil
}

// APKPath returns the validated filesystem path for a stored APK filename.
func (s *CloudService) APKPath(filename string) (string, error) {
	clean := filepath.Base(strings.TrimSpace(filename))
	if !IsValidAPKFilename(clean) {
		return "", errors.New("invalid APK filename")
	}
	return filepath.Join(s.APKsDir, clean), nil
}

// ScreenshotPath returns the PNG screenshot path for a device ID.
func (s *CloudService) ScreenshotPath(deviceID string) string {
	clean := filepath.Base(strings.TrimSpace(deviceID))
	return filepath.Join(s.ScreenshotsDir, clean+".png")
}

// SaveAPK validates and atomically writes an APK binary to disk.
func (s *CloudService) SaveAPK(filename string, data []byte) (*APKInfo, error) {
	dest, err := s.APKPath(filename)
	if err != nil {
		return nil, err
	}
	if len(data) < MinAPKBytes {
		return nil, errors.New("file too small to be a valid APK (< 50 KB)")
	}
	if len(data) < 4 || data[0] != 0x50 || data[1] != 0x4b || data[2] != 0x03 || data[3] != 0x04 {
		return nil, errors.New("invalid APK file (missing ZIP signature)")
	}

	tmp := fmt.Sprintf("%s.%d.tmp", dest, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return &APKInfo{
		Filename:  filepath.Base(dest),
		SizeBytes: int64(len(data)),
		UpdatedAt: FormatTime(time.Now().UTC()),
		SHA256:    SHA256BytesHex(data),
	}, nil
}

// IsValidAPKFilename validates safe single-segment .apk filenames.
func IsValidAPKFilename(name string) bool {
	return safeFilenameRe.MatchString(name)
}

// IsValidPackageName validates Android applicationId / package names.
func IsValidPackageName(pkg string) bool {
	return packageNameRe.MatchString(pkg)
}

// SHA256Hex hashes a string to lowercase hex.
func SHA256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// SHA256BytesHex hashes bytes to lowercase hex.
func SHA256BytesHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SHA256FileHex computes SHA-256 of a file using streaming I/O.
func SHA256FileHex(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SafeEqualHex performs constant-time string comparison.
func SafeEqualHex(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// RandomHex generates n cryptographic random bytes encoded as hex.
func RandomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(buf)
}

// FormatTime formats UTC timestamps in ISO-8601 millisecond precision compatible with JS Date.
func FormatTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// FormatTimePtr formats an optional timestamp pointer.
func FormatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := FormatTime(*t)
	return &s
}

// EncodeJSON marshals any value to compact JSON.
func EncodeJSON(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// DecodeJSONMap unmarshals a JSON object string into map[string]any, never returning nil.
func DecodeJSONMap(raw string) map[string]any {
	out := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		return map[string]any{}
	}
	return out
}

// DecodeJSONAny unmarshals any JSON value (or nil if empty).
func DecodeJSONAny(raw string) any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func stringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func firstNonEmptyString(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
