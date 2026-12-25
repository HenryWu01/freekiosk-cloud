package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"freekiosk-cloud/app/models"
)

const MaxConfigRevisionsPerDevice = 50

// ConfigDiffEntry represents one leaf-level difference between two FreeKiosk config objects.
type ConfigDiffEntry struct {
	Path     string `json:"path"`
	Expected any    `json:"expected,omitempty"`
	Actual   any    `json:"actual,omitempty"`
	Before   any    `json:"before,omitempty"`
	After    any    `json:"after,omitempty"`
}

// CanonicalConfigHash computes a deterministic SHA-256 hex digest of a JSON-serializable map.
// Go's encoding/json sorts map keys lexicographically, guaranteeing stable hashing.
func CanonicalConfigHash(cfg map[string]any) string {
	if cfg == nil {
		cfg = map[string]any{}
	}
	raw, _ := json.Marshal(cfg)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ComputeConfigDrift performs a subset deep diff: every key explicitly declared in `desired` (profile)
// must match `actual` (device's reported normalized config). Keys absent from `desired` are ignored
// so partial profiles never trigger false drift against device default keys.
func ComputeConfigDrift(desired, actual map[string]any) []ConfigDiffEntry {
	diffs := make([]ConfigDiffEntry, 0)
	collectSubsetDrift("", desired, actual, &diffs)
	sort.Slice(diffs, func(i, j int) bool {
		return diffs[i].Path < diffs[j].Path
	})
	return diffs
}

func collectSubsetDrift(prefix string, desired, actual map[string]any, out *[]ConfigDiffEntry) {
	if desired == nil {
		return
	}
	keys := make([]string, 0, len(desired))
	for k := range desired {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		expVal := desired[k]
		if expVal == nil {
			continue
		}
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}

		var actVal any
		if actual != nil {
			actVal = actual[k]
		}

		if expMap, ok := expVal.(map[string]any); ok {
			actMap, _ := actVal.(map[string]any)
			collectSubsetDrift(path, expMap, actMap, out)
			continue
		}

		if !configValuesEqual(expVal, actVal) {
			*out = append(*out, ConfigDiffEntry{
				Path:     path,
				Expected: expVal,
				Actual:   actVal,
			})
		}
	}
}

// ComputeFullConfigDiff computes the full symmetric leaf diff (before -> after) between two config revisions.
func ComputeFullConfigDiff(before, after map[string]any) []ConfigDiffEntry {
	diffs := make([]ConfigDiffEntry, 0)
	collectFullDiff("", before, after, &diffs)
	sort.Slice(diffs, func(i, j int) bool {
		return diffs[i].Path < diffs[j].Path
	})
	return diffs
}

func collectFullDiff(prefix string, before, after map[string]any, out *[]ConfigDiffEntry) {
	keySet := map[string]struct{}{}
	for k := range before {
		keySet[k] = struct{}{}
	}
	for k := range after {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		bVal, hasB := before[k]
		aVal, hasA := after[k]

		bMap, bIsMap := bVal.(map[string]any)
		aMap, aIsMap := aVal.(map[string]any)
		if (hasB && bIsMap) || (hasA && aIsMap) {
			if bIsMap && aIsMap {
				collectFullDiff(path, bMap, aMap, out)
				continue
			}
			if !hasB && aIsMap {
				collectFullDiff(path, map[string]any{}, aMap, out)
				continue
			}
			if hasB && bIsMap && !hasA {
				collectFullDiff(path, bMap, map[string]any{}, out)
				continue
			}
		}

		if !configValuesEqual(bVal, aVal) {
			*out = append(*out, ConfigDiffEntry{
				Path:   path,
				Before: bVal,
				After:  aVal,
			})
		}
	}
}

func configValuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if af, okA := asFloat64(a); okA {
		if bf, okB := asFloat64(b); okB {
			return math.Abs(af-bf) < 1e-6
		}
		return false
	}
	if ab, okA := a.(bool); okA {
		bb, okB := b.(bool)
		return okB && ab == bb
	}
	if as, okA := a.(string); okA {
		bs, okB := b.(string)
		return okB && as == bs
	}
	// Canonical JSON comparison for slices/objects
	aj, errA := json.Marshal(a)
	bj, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(aj) == string(bj)
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// RecordConfigRevision persists a new ConfigRevision snapshot if its canonical hash differs from the latest revision.
func (s *CloudService) RecordConfigRevision(deviceID, source string, configVersion int, cfg map[string]any, customSummary string) (bool, int) {
	if len(cfg) == 0 {
		return false, 0
	}
	hash := CanonicalConfigHash(cfg)

	var last models.ConfigRevision
	err := s.DB.Where("device_id = ?", deviceID).Order("id DESC").First(&last).Error
	if err == nil && last.ConfigHash == hash {
		return false, 0
	}

	var diffs []ConfigDiffEntry
	if err == nil && last.ConfigJSON != "" {
		prevCfg := DecodeJSONMap(last.ConfigJSON)
		diffs = ComputeFullConfigDiff(prevCfg, cfg)
	}

	summary := customSummary
	if summary == "" {
		if err != nil {
			summary = fmt.Sprintf("首次记录设备配置快照 (v%d)", configVersion)
		} else {
			summary = fmt.Sprintf("配置发生变更（改动 %d 项 · v%d）", len(diffs), configVersion)
		}
	}

	rev := models.ConfigRevision{
		DeviceID:      deviceID,
		Source:        source,
		ConfigVersion: configVersion,
		ConfigHash:    hash,
		ConfigJSON:    EncodeJSON(cfg),
		DiffJSON:      EncodeJSON(diffs),
		Summary:       truncateStr(summary, 250),
	}
	if err := s.DB.Create(&rev).Error; err != nil {
		return false, 0
	}

	// Keep only the latest MaxConfigRevisionsPerDevice snapshots per device
	var keepIDs []uint
	s.DB.Model(&models.ConfigRevision{}).
		Where("device_id = ?", deviceID).
		Order("id DESC").
		Limit(MaxConfigRevisionsPerDevice).
		Pluck("id", &keepIDs)
	if len(keepIDs) >= MaxConfigRevisionsPerDevice {
		minKeep := keepIDs[len(keepIDs)-1]
		_ = s.DB.Where("device_id = ? AND id < ?", deviceID, minKeep).Delete(&models.ConfigRevision{}).Error
	}
	return true, len(diffs)
}
