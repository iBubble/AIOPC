package handlers_avatar_audio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// synthAudioParams 描述跨模块统一配音合成入参（支持系统音色 / 共享音色库 / 临时 3-15s 参考音色）。
type synthAudioParams struct {
	VoiceSource   string // system | shared | temp
	VoiceID       string
	Dialect       string
	Language      string
	Text          string
	Rate          string
	OutputFormat  string
	TempRefPart   *srvor.FilePart
	TempRefPath   string
	AutoTranslate bool
}

// synthAudioResult 返回合成后的配音资产及诊断信息。
type synthAudioResult struct {
	Asset           *assetInfo
	FinalText       string
	Translated      bool
	ResolvedVoiceID string
	Engine          string
}

// voiceResolvedMeta 描述统一音色解析后的元信息，供数字人与音乐创作共用。
type voiceResolvedMeta struct {
	ID              string
	Name            string
	Gender          string
	Dialect         string
	Language        string
	LibraryCategory string
	RemoteVoiceID   string
	SamplePath      string
}

// resolveVoiceMeta 解析任意音色 ID（DB 档案 / shared_voices.json / preset_voices.json）的名称、性别与声纹映射。
func (h *Handler) resolveVoiceMeta(ctx context.Context, wsID, voiceID string) voiceResolvedMeta {
	vid := strings.TrimSpace(voiceID)
	meta := voiceResolvedMeta{ID: vid, Dialect: "standard", Language: "zh"}
	if vid == "" {
		return meta
	}
	if h.hasDB() {
		var name, source, dialect, lang, rid, sp, ws string
		qErr := h.d.DB.Pool.QueryRow(ctx, `
			SELECT name, source, dialect, language, remote_voice_id, sample_path, COALESCE(workspace_id,'')
			FROM voice_profiles
			WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
		`, vid, wsID).Scan(&name, &source, &dialect, &lang, &rid, &sp, &ws)
		if qErr == nil {
			meta.Name = strings.TrimSpace(name)
			meta.Dialect = defaultStr(dialect, "standard")
			meta.Language = defaultStr(lang, "zh")
			meta.RemoteVoiceID = strings.TrimSpace(rid)
			meta.SamplePath = strings.TrimSpace(sp)
			if ws == "" && source == "system" {
				meta.LibraryCategory = "system"
			} else {
				meta.LibraryCategory = "shared"
			}
			return meta
		}
	}
	for _, sv := range h.loadSharedVoicesCatalog() {
		if strings.EqualFold(sv.ID, vid) || (sv.RemoteVoiceID != "" && strings.EqualFold(sv.RemoteVoiceID, vid)) {
			meta.ID = sv.ID
			meta.Name = sv.Name
			meta.Gender = sv.Gender
			meta.Dialect = defaultStr(sv.Dialect, "standard")
			meta.Language = defaultStr(sv.Language, "zh")
			meta.LibraryCategory = "shared"
			meta.RemoteVoiceID = strings.TrimSpace(sv.RemoteVoiceID)
			meta.SamplePath = sv.SamplePath
			return meta
		}
	}
	for _, pv := range h.loadPresetVoicesCatalog() {
		if strings.EqualFold(pv.ID, vid) || (pv.RemoteVoiceID != "" && strings.EqualFold(pv.RemoteVoiceID, vid)) {
			meta.ID = pv.ID
			meta.Name = pv.Name
			meta.Gender = pv.Gender
			meta.Dialect = defaultStr(pv.Dialect, "standard")
			meta.Language = defaultStr(pv.Language, "zh")
			meta.LibraryCategory = "system"
			meta.RemoteVoiceID = strings.TrimSpace(pv.RemoteVoiceID)
			meta.SamplePath = pv.SamplePath
			return meta
		}
	}
	return meta
}

const maxLearnedCatalogVoiceEntries = 512

var (
	learnedCatalogMu         sync.RWMutex
	learnedCatalogVoices     = make(map[string]string, 64)
	learnedCatalogVoiceOrder []string
	learnedCatalogShardLocks [64]sync.Mutex
)

func getLearnedCatalogLock(cacheKey string) *sync.Mutex {
	var h uint32 = 2166136261
	for i := 0; i < len(cacheKey); i++ {
		h ^= uint32(cacheKey[i])
		h *= 16777619
	}
	return &learnedCatalogShardLocks[h%uint32(len(learnedCatalogShardLocks))]
}

func getLearnedCatalogVoice(cacheKey string) (string, bool) {
	learnedCatalogMu.RLock()
	rid, ok := learnedCatalogVoices[cacheKey]
	learnedCatalogMu.RUnlock()
	return rid, ok && rid != ""
}

func setLearnedCatalogVoice(cacheKey, remoteID string) {
	if cacheKey == "" || remoteID == "" {
		return
	}
	learnedCatalogMu.Lock()
	defer learnedCatalogMu.Unlock()
	if _, exists := learnedCatalogVoices[cacheKey]; !exists {
		if len(learnedCatalogVoiceOrder) >= maxLearnedCatalogVoiceEntries {
			evict := learnedCatalogVoiceOrder[0]
			learnedCatalogVoiceOrder = learnedCatalogVoiceOrder[1:]
			delete(learnedCatalogVoices, evict)
		}
		learnedCatalogVoiceOrder = append(learnedCatalogVoiceOrder, cacheKey)
	}
	learnedCatalogVoices[cacheKey] = remoteID
}

func (h *Handler) ensureCatalogVoiceRemoteID(ctx context.Context, catalogID, learnName, samplePath string) string {
	cacheNS := ""
	if h != nil && h.d != nil && h.d.Config != nil {
		cacheNS = strings.TrimSpace(h.d.Config.SRVOR.VoiceCloneURL)
	}
	cacheKey := cacheNS + "::" + catalogID
	if rid, ok := getLearnedCatalogVoice(cacheKey); ok {
		return rid
	}
	mu := getLearnedCatalogLock(cacheKey)
	mu.Lock()
	defer mu.Unlock()
	if rid, ok := getLearnedCatalogVoice(cacheKey); ok {
		return rid
	}
	targetName := defaultStr(learnName, "共享外部_"+catalogID)
	if h != nil && h.d != nil && h.d.SRVOR != nil {
		if list, err := h.d.SRVOR.ListVoices(ctx); err == nil {
			if voices, ok := list["voices"].([]any); ok {
				for _, raw := range voices {
					if m, ok := raw.(map[string]any); ok {
						if strings.EqualFold(toString(m["name"]), targetName) {
							if rid := toString(m["id"]); rid != "" {
								setLearnedCatalogVoice(cacheKey, rid)
								return rid
							}
						}
					}
				}
			}
		}
		if abs, ok := h.resolveProjectOrStorePath(samplePath); ok {
			if raw, rErr := os.ReadFile(abs); rErr == nil && len(raw) > 0 {
				if learned, lErr := h.d.SRVOR.LearnVoice(ctx, srvor.FilePart{
					Filename: filepath.Base(abs),
					Data:     raw,
				}, targetName); lErr == nil {
					if rid := extractVoiceIDFromLearn(learned); rid != "" {
						setLearnedCatalogVoice(cacheKey, rid)
						return rid
					}
				}
			}
		}
	}
	return ""
}

// resolveRemoteVoiceID 将共享库 voice_profiles.id 或预置/外部精选目录 ID 映射为上游 VoiceClone 声纹 ID，或回退系统默认声纹。
func (h *Handler) resolveRemoteVoiceID(ctx context.Context, wsID, voiceID string) (remoteID, samplePath string, err error) {
	vid := strings.TrimSpace(voiceID)
	if vid != "" && h.hasDB() {
		var rid, sp string
		qErr := h.d.DB.Pool.QueryRow(ctx, `
			SELECT remote_voice_id, sample_path FROM voice_profiles
			WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
		`, vid, wsID).Scan(&rid, &sp)
		if qErr == nil {
			if rid != "" {
				return rid, sp, nil
			}
			return "", sp, nil
		}
	}
	if vid != "" && vid != "auto" && vid != "default" {
		// 优先匹配规范外部共享与系统预置音色目录，将 shared_ext_XX / preset_XX 映射至上游真实 remote_voice_id（缺失时按名匹配并懒学习缓存）
		for _, cv := range append(h.loadSharedVoicesCatalog(), h.loadPresetVoicesCatalog()...) {
			if strings.EqualFold(cv.ID, vid) {
				rid := strings.TrimSpace(cv.RemoteVoiceID)
				if rid == "" {
					rid = h.ensureCatalogVoiceRemoteID(ctx, cv.ID, cv.ExternalLearnName, cv.SamplePath)
				}
				return rid, cv.SamplePath, nil
			}
		}
		return vid, "", nil
	}
	// 自动选取 :29110 内置声纹首个可用项
	if h.d != nil && h.d.SRVOR != nil {
		list, lErr := h.d.SRVOR.ListVoices(ctx)
		if lErr == nil {
			if voices, ok := list["voices"].([]any); ok && len(voices) > 0 {
				if first, ok := voices[0].(map[string]any); ok {
					if id := toString(first["id"]); id != "" {
						return id, "", nil
					}
				}
			}
		}
	}
	return "default", "", nil
}

// synthesizeVoiceAudio 统一执行：可选外语自动翻译 -> 三选一音色 TTS 合成 -> 落盘并入库 media_assets。
func (h *Handler) synthesizeVoiceAudio(ctx context.Context, claims *security.Claims, p synthAudioParams) (*synthAudioResult, error) {
	if strings.TrimSpace(p.Text) == "" {
		return nil, errors.New("配音文本不能为空")
	}
	if h.d == nil || h.d.SRVOR == nil {
		return nil, errors.New("SRVOR 语音引擎客户端未初始化")
	}
	finalText := strings.TrimSpace(p.Text)
	translated := false
	langNorm := strings.ToLower(strings.TrimSpace(p.Language))
	if p.AutoTranslate || (langNorm != "" && langNorm != "zh" && langNorm != "zh-cn" && langNorm != "chinese") {
		tr, did, err := h.translateIfForeign(ctx, finalText, p.Language)
		if err != nil {
			return nil, err
		}
		finalText, translated = tr, did
	}
	dialect := strings.TrimSpace(p.Dialect)
	if dialect == "" {
		if langNorm == "yue" || langNorm == "cantonese" || langNorm == "粤语" {
			dialect = "cantonese"
		} else {
			dialect = "standard"
		}
	}
	outFmt := strings.TrimSpace(p.OutputFormat)
	if outFmt == "" {
		outFmt = "mp3"
	}
	rate := strings.TrimSpace(p.Rate)
	if rate == "" {
		rate = "+0%"
	}

	// 来源 3：临时参考音色（3-15s，不入库，优先零样本 CosyVoice3，失败自动临时学习并清理）
	if p.VoiceSource == "temp" || p.TempRefPart != nil || p.TempRefPath != "" {
		part := p.TempRefPart
		if part == nil && p.TempRefPath != "" {
			b, err := os.ReadFile(p.TempRefPath)
			if err != nil {
				return nil, fmt.Errorf("读取临时参考音色失败: %w", err)
			}
			part = &srvor.FilePart{Filename: filepath.Base(p.TempRefPath), Data: b}
		}
		if part == nil || len(part.Data) == 0 {
			return nil, errors.New("临时参考音色模式下必须上传 3–15 秒人声音频")
		}
		binRes, err := h.d.SRVOR.CosyVoiceZeroShotDialect(ctx, finalText, dialect, 1.0, *part)
		engine := "cosyvoice3_zero_shot"
		if err != nil || !binRes.IsBinary || len(binRes.BinaryData) == 0 {
			// 回退方案：临时向 :29110 学习声纹合成后立即删除，确保临时音色不入库
			learned, lErr := h.d.SRVOR.LearnVoice(ctx, *part, "tmp_"+time.Now().Format("150405"))
			if lErr != nil {
				if err != nil {
					return nil, fmt.Errorf("临时参考音色合成失败: %w", err)
				}
				return nil, fmt.Errorf("临时参考音色学习失败: %w", lErr)
			}
			tmpID := extractVoiceIDFromLearn(learned)
			if tmpID != "" {
				defer func() {
					cCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					_, _ = h.d.SRVOR.DeleteVoice(cCtx, tmpID)
					cancel()
				}()
			}
			binRes, err = h.d.SRVOR.TTSClone(ctx, finalText, tmpID, dialect, rate, outFmt, true, 12)
			if err != nil || !binRes.IsBinary {
				return nil, fmt.Errorf("临时音色克隆合成失败: %w", err)
			}
			engine = "voiceclone_temp"
		} else {
			outFmt = "wav"
		}
		asset, err := h.saveMediaAsset(ctx, claims, "audio", "voice", "tts_temp."+outFmt, mimeForAudioExt(outFmt), binRes.BinaryData, map[string]any{
			"voice_source": "temp", "dialect": dialect, "engine": engine,
		})
		if err != nil {
			return nil, err
		}
		return &synthAudioResult{Asset: asset, FinalText: finalText, Translated: translated, Engine: engine}, nil
	}

	// 来源 1/2：系统内置音色或共享音色库
	remoteID, samplePath, err := h.resolveRemoteVoiceID(ctx, claims.WorkspaceID, p.VoiceID)
	if err != nil {
		return nil, err
	}
	if remoteID == "" && samplePath != "" {
		abs, sErr := h.d.Storage.SafePath(samplePath)
		if sErr == nil {
			if raw, rErr := os.ReadFile(abs); rErr == nil {
				p.TempRefPart = &srvor.FilePart{Filename: filepath.Base(abs), Data: raw}
				p.VoiceSource = "temp"
				return h.synthesizeVoiceAudio(ctx, claims, p)
			}
		}
	}
	res, err := h.d.SRVOR.TTSClone(ctx, finalText, remoteID, dialect, rate, outFmt, true, 12)
	if err != nil {
		return nil, fmt.Errorf("调用 VoiceClone TTS 合成失败: %w", err)
	}
	if !res.IsBinary || len(res.BinaryData) == 0 {
		return nil, fmt.Errorf("VoiceClone 返回非音频响应: %v", res.JSONPayload)
	}
	asset, err := h.saveMediaAsset(ctx, claims, "audio", "voice", "tts_"+remoteID+"."+outFmt, mimeForAudioExt(outFmt), res.BinaryData, map[string]any{
		"voice_id": p.VoiceID, "remote_voice_id": remoteID, "dialect": dialect, "translated": translated,
	})
	if err != nil {
		return nil, err
	}
	return &synthAudioResult{
		Asset: asset, FinalText: finalText, Translated: translated,
		ResolvedVoiceID: remoteID, Engine: "srvor_voiceclone",
	}, nil
}

func extractVoiceIDFromLearn(m map[string]any) string {
	if v, ok := m["voice"].(map[string]any); ok {
		if id := defaultStr(toString(v["id"]), toString(v["voice_id"])); id != "" {
			return id
		}
	}
	return defaultStr(toString(m["id"]), toString(m["voice_id"]))
}

func mimeForAudioExt(ext string) string {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "wav":
		return "audio/wav"
	case "flac":
		return "audio/flac"
	case "ogg":
		return "audio/ogg"
	case "m4a":
		return "audio/mp4"
	default:
		return "audio/mpeg"
	}
}

func (h *Handler) resolveTempVoicePath(ctx context.Context, wsID, voiceSource, tempAssetID string, minSec, maxSec float64) (string, error) {
	if strings.TrimSpace(voiceSource) != "temp" && strings.TrimSpace(tempAssetID) == "" {
		return "", nil
	}
	id := strings.TrimSpace(tempAssetID)
	if id == "" {
		return "", errors.New("临时参考音色模式下必须上传参考人声音频")
	}
	a, err := h.loadAsset(ctx, wsID, id)
	if err != nil {
		return "", err
	}
	dur := a.DurationSec
	if dur <= 0 {
		dur = h.probeDurationSec(ctx, a.AbsPath, nil)
	}
	if dur > 0 && (dur < minSec || dur > maxSec) {
		return "", fmt.Errorf("临时参考音色时长为 %.1f 秒，需在 %.0f–%.0f 秒范围内", dur, minSec, maxSec)
	}
	return a.AbsPath, nil
}
