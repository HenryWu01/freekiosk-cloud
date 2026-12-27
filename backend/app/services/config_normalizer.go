package services

import (
	"encoding/json"
	"strconv"
	"strings"
)

type nestedTarget struct {
	path []string
	kind string // "string" | "bool" | "number" | "json"
}

// flatKeyMapping maps FreeKiosk ADB / local Backup flat keys (with or without @kiosk_/@screensaver_/@default_/@brightness_ prefix)
// to the exact nested structure expected by src/utils/storage.ts StorageService.importConfig().
var flatKeyMapping = map[string]nestedTarget{
	// ─── general ────────────────────────────────────────────────────────────
	"display_mode":                 {[]string{"general", "displayMode"}, "string"},
	"url":                          {[]string{"general", "url"}, "string"},
	"auto_reload":                  {[]string{"general", "autoReload"}, "bool"},
	"hide_error_url":               {[]string{"general", "hideErrorUrl"}, "bool"},
	"always_load_from_network":     {[]string{"general", "alwaysLoadFromNetwork"}, "bool"},
	"pdf_viewer_enabled":           {[]string{"general", "pdfViewerEnabled"}, "bool"},
	"window_print_enabled":         {[]string{"general", "printEnabled"}, "bool"},
	"print_enabled":                {[]string{"general", "printEnabled"}, "bool"},
	"print_paper_size":             {[]string{"general", "printPaperSize"}, "string"},
	"silent_print_enabled":         {[]string{"general", "silentPrintEnabled"}, "bool"},
	"silent_print_window_print":    {[]string{"general", "silentPrintWindowPrint"}, "bool"},
	"esc_pos_width_dots":           {[]string{"general", "escPosWidthDots"}, "number"},
	"esc_pos_cut":                  {[]string{"general", "escPosCut"}, "bool"},
	"esc_pos_feed_lines":           {[]string{"general", "escPosFeedLines"}, "number"},
	"print_origins":                {[]string{"general", "printOrigins"}, "json"},
	"url_rotation_enabled":         {[]string{"general", "urlRotation", "enabled"}, "bool"},
	"url_rotation_list":            {[]string{"general", "urlRotation", "list"}, "json"},
	"url_rotation_interval":        {[]string{"general", "urlRotation", "interval"}, "number"},
	"url_rotation_pause_on_touch":  {[]string{"general", "urlRotation", "pauseOnTouch"}, "bool"},
	"url_rotation_resume_delay":    {[]string{"general", "urlRotation", "resumeDelay"}, "number"},
	"url_planner_enabled":          {[]string{"general", "urlPlanner", "enabled"}, "bool"},
	"url_planner_events":           {[]string{"general", "urlPlanner", "events"}, "json"},
	"webview_back_button_enabled":  {[]string{"general", "webviewBackButton", "enabled"}, "bool"},
	"webview_back_button_x_percent": {[]string{"general", "webviewBackButton", "xPercent"}, "number"},
	"webview_back_button_y_percent": {[]string{"general", "webviewBackButton", "yPercent"}, "number"},
	"webview_back_key_enabled":     {[]string{"general", "webviewBackKey", "enabled"}, "bool"},
	"inactivity_return_enabled":    {[]string{"general", "inactivityReturn", "enabled"}, "bool"},
	"inactivity_return_delay":      {[]string{"general", "inactivityReturn", "delay"}, "number"},
	"inactivity_return_reset_on_nav": {[]string{"general", "inactivityReturn", "resetOnNav"}, "bool"},
	"inactivity_return_clear_cache": {[]string{"general", "inactivityReturn", "clearCache"}, "bool"},
	"inactivity_return_scroll_top": {[]string{"general", "inactivityReturn", "scrollTop"}, "bool"},
	"media_player_items":           {[]string{"general", "mediaPlayer", "items"}, "json"},
	"media_player_autoplay":        {[]string{"general", "mediaPlayer", "autoPlay"}, "bool"},
	"media_player_loop":            {[]string{"general", "mediaPlayer", "loop"}, "bool"},
	"media_player_shuffle":         {[]string{"general", "mediaPlayer", "shuffle"}, "bool"},
	"media_player_image_duration":  {[]string{"general", "mediaPlayer", "imageDuration"}, "number"},
	"media_player_show_controls":   {[]string{"general", "mediaPlayer", "showControls"}, "bool"},
	"media_player_fit_mode":        {[]string{"general", "mediaPlayer", "fitMode"}, "string"},
	"media_player_bg_color":        {[]string{"general", "mediaPlayer", "bgColor"}, "string"},
	"media_player_blur_fill":       {[]string{"general", "mediaPlayer", "blurFill"}, "bool"},
	"media_player_transition":      {[]string{"general", "mediaPlayer", "transition"}, "bool"},
	"media_player_transition_duration": {[]string{"general", "mediaPlayer", "transitionDuration"}, "number"},
	"media_player_mute":            {[]string{"general", "mediaPlayer", "mute"}, "bool"},
	"media_player_cache":           {[]string{"general", "mediaPlayer", "cache"}, "bool"},
	"http_basic_auth_username":     {[]string{"general", "httpBasicAuth", "username"}, "string"},
	"external_app_package":         {[]string{"general", "externalApp", "package"}, "string"},
	"external_app_mode":            {[]string{"general", "externalApp", "mode"}, "string"},
	"multi_app_appearance":           {[]string{"general", "externalApp", "appearance"}, "json"},
	"multi_app_home_button":          {[]string{"general", "externalApp", "homeButton"}, "bool"},
	"multi_app_home_button_position": {[]string{"general", "externalApp", "homeButtonPosition"}, "string"},
	"external_app_test_mode":         {[]string{"general", "externalApp", "testMode"}, "bool"},
	"managed_apps":                 {[]string{"general", "managedApps"}, "json"},
	"dashboard_mode":               {[]string{"general", "dashboardMode"}, "bool"},
	"dashboard_mode_enabled":       {[]string{"general", "dashboardMode"}, "bool"},
	"dashboard_tiles":              {[]string{"general", "dashboardTiles"}, "json"},
	"dashboard_icon_size":          {[]string{"general", "dashboardIconSize"}, "string"},
	"dashboard_nav_button_size":    {[]string{"general", "dashboardNavButtonSize"}, "number"},
	"dashboard_nav_auto_hide":      {[]string{"general", "dashboardNavAutoHide", "enabled"}, "bool"},
	"dashboard_nav_auto_hide_seconds": {[]string{"general", "dashboardNavAutoHide", "seconds"}, "number"},
	"dashboard_swipe_between_tiles": {[]string{"general", "dashboardSwipeBetweenTiles"}, "bool"},
	"dashboard_keep_tiles_loaded":  {[]string{"general", "dashboardKeepTilesLoaded"}, "bool"},
	"dashboard_start_tile":         {[]string{"general", "dashboardStartTile"}, "string"},
	"pause_web_media_when_hidden":  {[]string{"general", "pauseWebMediaWhenHidden"}, "bool"},
	"pause_page_when_screen_off":   {[]string{"general", "pausePageWhenScreenOff"}, "bool"},
	"pause_page_screen_off":        {[]string{"general", "pausePageWhenScreenOff"}, "bool"},
	"restart_button_enabled":       {[]string{"general", "restartButton", "enabled"}, "bool"},
	"restart_button_long_press_seconds": {[]string{"general", "restartButton", "longPressSeconds"}, "number"},
	"intercom_mode":                {[]string{"general", "intercomMode"}, "bool"},
	"session_reset_button_enabled": {[]string{"general", "sessionResetButtonEnabled"}, "bool"},

	// ─── display ────────────────────────────────────────────────────────────
	"brightness_management_enabled":  {[]string{"display", "brightnessManagement"}, "bool"},
	"default_brightness":             {[]string{"display", "defaultBrightness"}, "number"},
	"auto_brightness_enabled":        {[]string{"display", "autoBrightness", "enabled"}, "bool"},
	"auto_brightness_min":            {[]string{"display", "autoBrightness", "min"}, "number"},
	"auto_brightness_max":            {[]string{"display", "autoBrightness", "max"}, "number"},
	"auto_brightness_offset":         {[]string{"display", "autoBrightness", "offset"}, "number"},
	"auto_brightness_update_interval": {[]string{"display", "autoBrightness", "updateInterval"}, "number"},
	"status_bar_enabled":             {[]string{"display", "statusBar", "enabled"}, "bool"},
	"status_bar_on_overlay":          {[]string{"display", "statusBar", "onOverlay"}, "bool"},
	"status_bar_on_return":           {[]string{"display", "statusBar", "onReturn"}, "bool"},
	"status_bar_show_battery":        {[]string{"display", "statusBar", "showBattery"}, "bool"},
	"status_bar_show_wifi":           {[]string{"display", "statusBar", "showWifi"}, "bool"},
	"status_bar_show_bluetooth":      {[]string{"display", "statusBar", "showBluetooth"}, "bool"},
	"status_bar_show_volume":         {[]string{"display", "statusBar", "showVolume"}, "bool"},
	"status_bar_show_time":           {[]string{"display", "statusBar", "showTime"}, "bool"},
	"status_bar_theme":               {[]string{"display", "statusBar", "theme"}, "string"},
	"keyboard_mode":                  {[]string{"display", "keyboardMode"}, "string"},
	"screen_orientation":             {[]string{"display", "screenOrientation"}, "string"},
	"webview_zoom_level":             {[]string{"display", "zoom", "level"}, "number"},
	"webview_zoom_mode":              {[]string{"display", "zoom", "mode"}, "string"},
	"disable_user_zoom":              {[]string{"display", "zoom", "disableUserZoom"}, "bool"},
	"disable_overscroll":             {[]string{"display", "disableOverscroll"}, "bool"},
	"dark_webview_background":        {[]string{"display", "darkWebViewBackground"}, "bool"},
	"app_theme":                      {[]string{"display", "appTheme"}, "string"},
	"pull_to_refresh":                {[]string{"display", "pullToRefresh"}, "bool"},
	"custom_user_agent":              {[]string{"display", "customUserAgent"}, "string"},
	"screensaver_enabled":            {[]string{"display", "screensaver", "enabled"}, "bool"},
	"screensaver_inactivity_enabled": {[]string{"display", "screensaver", "inactivityEnabled"}, "bool"},
	"screensaver_inactivity_delay":   {[]string{"display", "screensaver", "inactivityDelay"}, "number"},
	"screensaver_delay":              {[]string{"display", "screensaver", "inactivityDelay"}, "number"},
	"screensaver_brightness":         {[]string{"display", "screensaver", "brightness"}, "number"},
	"screensaver_type":               {[]string{"display", "screensaver", "type"}, "string"},
	"screensaver_url":                {[]string{"display", "screensaver", "url"}, "string"},
	"screensaver_video_items":        {[]string{"display", "screensaver", "videoItems"}, "json"},
	"screensaver_video_loop":         {[]string{"display", "screensaver", "videoLoop"}, "bool"},
	"screensaver_keep_external_app":  {[]string{"display", "screensaver", "keepExternalApp"}, "bool"},
	"screensaver_dim_content":        {[]string{"display", "screensaver", "dimContent"}, "bool"},
	"screensaver_fade_seconds":       {[]string{"display", "screensaver", "fadeSeconds"}, "number"},
	"screensaver_motion_enabled":     {[]string{"display", "motionDetection", "enabled"}, "bool"},
	"motion_detection_enabled":       {[]string{"display", "motionDetection", "enabled"}, "bool"},
	"screensaver_motion_sensitivity": {[]string{"display", "motionDetection", "sensitivity"}, "string"},
	"motion_sensitivity":             {[]string{"display", "motionDetection", "sensitivity"}, "string"},
	"motion_camera_position":         {[]string{"display", "motionDetection", "cameraPosition"}, "string"},
	"screensaver_motion_delay":       {[]string{"display", "motionDetection", "delay"}, "number"},
	"motion_delay":                   {[]string{"display", "motionDetection", "delay"}, "number"},
	"screensaver_proximity_enabled":  {[]string{"display", "motionDetection", "proximityEnabled"}, "bool"},
	"screensaver_motion_require_face": {[]string{"display", "motionDetection", "requireFace"}, "bool"},
	"screen_scheduler_enabled":       {[]string{"display", "screenScheduler", "enabled"}, "bool"},
	"screen_scheduler_rules":         {[]string{"display", "screenScheduler", "rules"}, "json"},
	"screen_scheduler_wake_on_touch": {[]string{"display", "screenScheduler", "wakeOnTouch"}, "bool"},
	"screen_scheduler_wake_duration": {[]string{"display", "screenScheduler", "wakeDurationMinutes"}, "number"},
	"keep_screen_on":                 {[]string{"display", "keepScreenOn"}, "bool"},
	"auto_wake_on_screen_off":        {[]string{"display", "autoWakeOnScreenOff"}, "bool"},

	// ─── security ───────────────────────────────────────────────────────────
	"kiosk_enabled":             {[]string{"security", "kioskEnabled"}, "bool"},
	"allow_power_button":        {[]string{"security", "allowPowerButton"}, "bool"},
	"allow_notifications":       {[]string{"security", "allowNotifications"}, "bool"},
	"allow_system_info":         {[]string{"security", "allowSystemInfo"}, "bool"},
	"return_mode":               {[]string{"security", "returnMode"}, "string"},
	"return_tap_count":          {[]string{"security", "returnTapCount"}, "number"},
	"return_tap_timeout":        {[]string{"security", "returnTapTimeout"}, "number"},
	"return_button_position":    {[]string{"security", "returnButtonPosition"}, "string"},
	"overlay_button_visible":    {[]string{"security", "overlayButtonVisible"}, "bool"},
	"overlay_button_position":   {[]string{"security", "overlayButtonPosition"}, "string"},
	"volume_up_5tap_enabled":    {[]string{"security", "volumeUp5Tap"}, "bool"},
	"volume_control_mode":       {[]string{"security", "volumeControlMode"}, "string"},
	"volume_minimum_percent":    {[]string{"security", "volumeMinimumPercent"}, "number"},
	"auto_launch":               {[]string{"security", "autoLaunch"}, "bool"},
	"auto_relaunch":             {[]string{"security", "autoRelaunchApp"}, "bool"},
	"auto_relaunch_app":         {[]string{"security", "autoRelaunchApp"}, "bool"},
	"back_button_mode":          {[]string{"security", "backButtonMode"}, "string"},
	"back_button_timer_delay":   {[]string{"security", "backButtonTimerDelay"}, "number"},
	"pin_mode":                  {[]string{"security", "pinMode"}, "string"},
	"pin_max_attempts":          {[]string{"security", "pinMaxAttempts"}, "number"},
	"url_filter_enabled":        {[]string{"security", "urlFilter", "enabled"}, "bool"},
	"url_filter_mode":           {[]string{"security", "urlFilter", "mode"}, "string"},
	"url_filter_list":           {[]string{"security", "urlFilter", "list"}, "json"},
	"url_filter_show_feedback":  {[]string{"security", "urlFilter", "showFeedback"}, "bool"},
	"blocking_overlays_enabled": {[]string{"security", "blockingOverlays", "enabled"}, "bool"},
	"blocking_overlays_regions": {[]string{"security", "blockingOverlays", "regions"}, "json"},
	"block_factory_reset":       {[]string{"security", "blockFactoryReset"}, "bool"},
	"allow_hardware_screenshot": {[]string{"security", "allowHardwareScreenshot"}, "bool"},
	"allow_usb_debug_dialog":    {[]string{"security", "allowUsbDebugDialog"}, "bool"},
	"allow_nfc_tags":            {[]string{"security", "allowNfcTags"}, "bool"},
	"allow_overview":            {[]string{"security", "allowOverview"}, "bool"},
	"web_nfc_enabled":           {[]string{"security", "webNfcEnabled"}, "bool"},
	"allow_intent_links":        {[]string{"security", "allowIntentLinks"}, "bool"},
	"allow_remote_screenshot":   {[]string{"security", "allowRemoteScreenshot"}, "bool"},
	"default_launcher":          {[]string{"security", "defaultLauncher"}, "bool"},
	"screen_lock_compat":        {[]string{"security", "screenLockCompat"}, "bool"},
	"lockscreen_controls_enabled":      {[]string{"security", "lockscreen", "enabled"}, "bool"},
	"lockscreen_wifi_enabled":          {[]string{"security", "lockscreen", "wifi"}, "bool"},
	"lockscreen_bluetooth_enabled":     {[]string{"security", "lockscreen", "bluetooth"}, "bool"},
	"lockscreen_emergency_call_enabled": {[]string{"security", "lockscreen", "emergencyCall"}, "bool"},
	"lockscreen_audio_enabled":         {[]string{"security", "lockscreen", "audio"}, "bool"},
	"lockscreen_flashlight_enabled":    {[]string{"security", "lockscreen", "flashlight"}, "bool"},
	"lockscreen_brightness_enabled":    {[]string{"security", "lockscreen", "brightness"}, "bool"},
	"lockscreen_rotation_lock_enabled": {[]string{"security", "lockscreen", "rotationLock"}, "bool"},

	// ─── advanced ───────────────────────────────────────────────────────────
	"scheduled_reboot_enabled":  {[]string{"advanced", "scheduledReboot", "enabled"}, "bool"},
	"scheduled_reboot_time":     {[]string{"advanced", "scheduledReboot", "time"}, "string"},
	"scheduled_reboot_days":     {[]string{"advanced", "scheduledReboot", "days"}, "int_list"},
	"rest_api_enabled":          {[]string{"advanced", "restApi", "enabled"}, "bool"},
	"rest_api_port":             {[]string{"advanced", "restApi", "port"}, "number"},
	"rest_api_allow_control":    {[]string{"advanced", "restApi", "allowControl"}, "bool"},
	"camera_stream_enabled":     {[]string{"advanced", "cameraStream", "enabled"}, "bool"},
	"camera_stream_camera":      {[]string{"advanced", "cameraStream", "camera"}, "string"},
	"camera_stream_fps":         {[]string{"advanced", "cameraStream", "fps"}, "number"},
	"camera_stream_quality":     {[]string{"advanced", "cameraStream", "quality"}, "number"},
	"camera_stream_width":       {[]string{"advanced", "cameraStream", "width"}, "number"},
	"camera_stream_rotate":      {[]string{"advanced", "cameraStream", "rotate"}, "number"},
	"mqtt_enabled":              {[]string{"advanced", "mqtt", "enabled"}, "bool"},
	"mqtt_broker_url":           {[]string{"advanced", "mqtt", "brokerUrl"}, "string"},
	"mqtt_port":                 {[]string{"advanced", "mqtt", "port"}, "number"},
	"mqtt_username":             {[]string{"advanced", "mqtt", "username"}, "string"},
	"mqtt_client_id":            {[]string{"advanced", "mqtt", "clientId"}, "string"},
	"mqtt_base_topic":           {[]string{"advanced", "mqtt", "baseTopic"}, "string"},
	"mqtt_discovery_prefix":     {[]string{"advanced", "mqtt", "discoveryPrefix"}, "string"},
	"mqtt_status_interval":      {[]string{"advanced", "mqtt", "statusInterval"}, "number"},
	"mqtt_allow_control":        {[]string{"advanced", "mqtt", "allowControl"}, "bool"},
	"mqtt_device_name":          {[]string{"advanced", "mqtt", "deviceName"}, "string"},
	"mqtt_motion_always_on":     {[]string{"advanced", "mqtt", "motionAlwaysOn"}, "bool"},
	"mqtt_screenshot_enabled":   {[]string{"advanced", "mqtt", "screenshot", "enabled"}, "bool"},
	"mqtt_screenshot_auto":      {[]string{"advanced", "mqtt", "screenshot", "auto"}, "bool"},
	"mqtt_screenshot_interval":  {[]string{"advanced", "mqtt", "screenshot", "interval"}, "number"},
	"mqtt_screenshot_quality":   {[]string{"advanced", "mqtt", "screenshot", "quality"}, "number"},
	"mqtt_screenshot_max_width": {[]string{"advanced", "mqtt", "screenshot", "maxWidth"}, "number"},
	"mqtt_camera_enabled":       {[]string{"advanced", "mqtt", "camera", "enabled"}, "bool"},
	"mqtt_camera_auto":          {[]string{"advanced", "mqtt", "camera", "auto"}, "bool"},
	"mqtt_camera_interval":      {[]string{"advanced", "mqtt", "camera", "interval"}, "number"},
	"mqtt_camera_quality":       {[]string{"advanced", "mqtt", "camera", "quality"}, "number"},
}

// NormalizeFreeKioskConfig accepts:
//  1. Standard nested FreeKiosk Cloud config ({ general, display, security, advanced })
//  2. Flat ADB / Backup key-value config ({ display_mode, managed_apps, multi_app_appearance, kiosk_enabled: "true", ... })
//  3. Full Backup file wrapper ({ version, settings: { "@kiosk_...": ... } })
//  4. Mixed objects (e.g. a device's echoed config containing stale flat keys alongside nested keys)
//
// It returns a clean nested config ready for FreeKiosk StorageService.importConfig() and the count of converted flat keys.
func NormalizeFreeKioskConfig(raw map[string]any) (map[string]any, int) {
	if raw == nil {
		return map[string]any{}, 0
	}

	source := raw
	// Support pasting an entire FreeKiosk backup JSON ({ version, exportedAt, settings: { ... } })
	if settingsObj, ok := raw["settings"].(map[string]any); ok {
		_, hasGeneral := raw["general"]
		_, hasDisplay := raw["display"]
		_, hasSecurity := raw["security"]
		if !hasGeneral && !hasDisplay && !hasSecurity {
			source = settingsObj
		}
	}

	out := map[string]any{}
	// First copy any existing structured sections (general / display / security / advanced)
	for _, section := range []string{"general", "display", "security", "advanced"} {
		if secVal, ok := source[section].(map[string]any); ok {
			out[section] = cloneMap(secVal)
		}
	}

	// Next convert recognized flat keys (ADB / Backup / @kiosk_ keys) and overlay them into structured sections
	converted := 0
	for k, v := range source {
		if k == "general" || k == "display" || k == "security" || k == "advanced" {
			continue
		}
		normKey := normalizeFlatKeyName(k)
		if target, ok := flatKeyMapping[normKey]; ok {
			if coerced, valid := coerceConfigValue(v, target.kind); valid {
				setNestedValue(out, target.path, coerced)
				converted++
			}
			continue
		}
		// Keep unknown non-flat custom fields only if there were no flat conversions,
		// so unknown forward-compatible cloud keys still survive while dropping backup noise.
		if !strings.HasPrefix(k, "@") && !strings.Contains(k, "_") {
			out[k] = v
		}
	}

	return out, converted
}

func normalizeFlatKeyName(key string) string {
	k := strings.TrimSpace(key)
	k = strings.TrimPrefix(k, "@kiosk_")
	k = strings.TrimPrefix(k, "@")
	return strings.ToLower(k)
}

func coerceConfigValue(val any, kind string) (any, bool) {
	if val == nil {
		return nil, false
	}
	switch kind {
	case "bool":
		switch b := val.(type) {
		case bool:
			return b, true
		case string:
			lower := strings.ToLower(strings.TrimSpace(b))
			if lower == "true" || lower == "1" {
				return true, true
			}
			if lower == "false" || lower == "0" {
				return false, true
			}
			return nil, false
		case float64:
			return b != 0, true
		case int:
			return b != 0, true
		}
		return nil, false
	case "number":
		switch n := val.(type) {
		case float64:
			return n, true
		case int:
			return float64(n), true
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
				return f, true
			}
			return nil, false
		}
		return nil, false
	case "int_list":
		return coerceIntList(val)
	case "json":
		if str, ok := val.(string); ok {
			trimmed := strings.TrimSpace(str)
			if trimmed == "" {
				return nil, false
			}
			var decoded any
			if err := json.Unmarshal([]byte(trimmed), &decoded); err == nil {
				return decoded, true
			}
			return nil, false
		}
		return val, true
	default: // string
		if s, ok := val.(string); ok {
			return s, true
		}
		return nil, false
	}
}

func setNestedValue(root map[string]any, path []string, value any) {
	curr := root
	for i := 0; i < len(path)-1; i++ {
		seg := path[i]
		next, ok := curr[seg].(map[string]any)
		if !ok {
			next = map[string]any{}
			curr[seg] = next
		}
		curr = next
	}
	curr[path[len(path)-1]] = value
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if m, ok := v.(map[string]any); ok {
			out[k] = cloneMap(m)
		} else {
			out[k] = v
		}
	}
	return out
}

func coerceIntList(val any) (any, bool) {
	switch raw := val.(type) {
	case []int:
		out := make([]int, len(raw))
		copy(out, raw)
		return out, true
	case []any:
		out := make([]int, 0, len(raw))
		for _, item := range raw {
			switch n := item.(type) {
			case float64:
				out = append(out, int(n))
			case int:
				out = append(out, n)
			case string:
				if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
					out = append(out, parsed)
				}
			}
		}
		return out, true
	case string:
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return []int{}, true
		}
		if strings.HasPrefix(trimmed, "[") {
			var arr []any
			if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
				return coerceIntList(arr)
			}
		}
		parts := strings.Split(trimmed, ",")
		out := make([]int, 0, len(parts))
		for _, p := range parts {
			if parsed, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
				out = append(out, parsed)
			}
		}
		return out, true
	default:
		return nil, false
	}
}
