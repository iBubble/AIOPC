package handlers_avatar_audio

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

func classifyVoiceOrigin(wsID, source string) (libCat, origin, originLabel string, isSys bool) {
	src := strings.ToLower(strings.TrimSpace(source))
	if wsID == "" && (src == "" || src == "system" || src == "preset" || src == "builtin") {
		return "system", "system_preset", "系统预置", true
	}
	if src == "external_shared" || src == "edge_neural" || src == "kokoro_zh" {
		return "shared", "external_shared", "外部精选", false
	}
	if src == "volc_v3" || strings.Contains(src, "volc") {
		return "shared", "volc_v3", "火山 V3", false
	}
	return "shared", "workspace_clone", "我的克隆", false
}

func buildCatalogVoiceEntry(pv presetVoiceItem, defaultSource, defaultCat, defaultOrigin, defaultOriginLabel string, isSys bool, remoteByID, remoteByName map[string]map[string]any) map[string]any {
	sampleURL := strings.TrimSpace(pv.SampleURL)
	if sampleURL == "" && strings.TrimSpace(pv.SamplePath) != "" {
		sampleURL = "/" + strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(pv.SamplePath)), "/")
	}
	if sampleURL == "" {
		sampleURL = fmt.Sprintf("/api/v1/voices/%s/sample", url.PathEscape(pv.ID))
	}
	src := defaultStr(pv.Source, defaultSource)
	libCat := defaultStr(pv.LibraryCategory, defaultCat)
	learnName := defaultStr(pv.ExternalLearnName, "共享外部_"+pv.ID)
	resolvedRemote := strings.TrimSpace(pv.RemoteVoiceID)
	var rm map[string]any
	if resolvedRemote != "" {
		rm = remoteByID[resolvedRemote]
	} else if !isSys && remoteByName != nil {
		if found, ok := remoteByName[learnName]; ok {
			rm = found
			if fid := toString(found["id"]); fid != "" {
				resolvedRemote = fid
			}
		}
	}
	entry := map[string]any{
		"id":                   pv.ID,
		"workspace_id":         "",
		"name":                 pv.Name,
		"source":               src,
		"library_category":     libCat,
		"is_system":            isSys,
		"origin":               defaultOrigin,
		"origin_label":         defaultOriginLabel,
		"provider":             pv.Provider,
		"provider_label":       pv.ProviderLabel,
		"external_voice_code":  pv.ExternalVoiceCode,
		"dialect":              defaultStr(pv.Dialect, "standard"),
		"language":             defaultStr(pv.Language, "zh"),
		"gender":               pv.Gender,
		"age_group":            pv.AgeGroup,
		"style_tag":            pv.StyleTag,
		"description":          pv.Description,
		"remote_voice_id":      defaultStr(resolvedRemote, pv.ID),
		"sample_url":           sampleURL,
		"duration_sec":         pv.DurationSec,
		"authorized_confirmed": true,
		"clone_status":         "ready",
		"deletable":            false,
	}
	if pv.F0MedianHz > 0 {
		entry["f0_median_hz"] = pv.F0MedianHz
	}
	if strings.TrimSpace(pv.PitchLabel) != "" {
		entry["pitch_label"] = pv.PitchLabel
	}
	if pv.EmbeddingDim > 0 {
		entry["embedding_dim"] = pv.EmbeddingDim
	}
	if rm != nil {
		if pl := toString(rm["pitch_label"]); pl != "" {
			entry["pitch_label"] = pl
		}
		if f0 := toFloat(rm["f0_median_hz"]); f0 > 0 {
			entry["f0_median_hz"] = f0
		}
		if dim := toInt(rm["embedding_dim"]); dim > 0 {
			entry["embedding_dim"] = dim
		}
		if pv.DurationSec <= 0 {
			entry["duration_sec"] = toFloat(rm["duration_s"])
		}
	}
	return entry
}

func filterListedVoices(items []map[string]any, category, origin, gender, dialect, q string) []map[string]any {
	cat := strings.ToLower(strings.TrimSpace(category))
	orig := strings.ToLower(strings.TrimSpace(origin))
	gen := strings.ToLower(strings.TrimSpace(gender))
	dial := strings.ToLower(strings.TrimSpace(dialect))
	kw := strings.ToLower(strings.TrimSpace(q))
	if (cat == "" || cat == "all") && (orig == "" || orig == "all") && (gen == "" || gen == "all") && (dial == "" || dial == "all") && kw == "" {
		return items
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		if cat != "" && cat != "all" && strings.ToLower(toString(it["library_category"])) != cat {
			continue
		}
		if orig != "" && orig != "all" && strings.ToLower(toString(it["origin"])) != orig {
			continue
		}
		if dial != "" && dial != "all" && strings.ToLower(toString(it["dialect"])) != dial {
			continue
		}
		if gen != "" && gen != "all" {
			g := strings.ToLower(toString(it["gender"]))
			if gen == "female" || gen == "女" {
				if g != "女" && g != "female" && g != "f" && !strings.Contains(toString(it["name"]), "女") {
					continue
				}
			} else if gen == "male" || gen == "男" {
				if g != "男" && g != "male" && g != "m" && !strings.Contains(toString(it["name"]), "男") {
					continue
				}
			}
		}
		if kw != "" {
			hay := strings.ToLower(toString(it["name"]) + " " + toString(it["dialect"]) + " " + toString(it["style_tag"]) + " " + toString(it["origin_label"]) + " " + toString(it["description"]))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}
