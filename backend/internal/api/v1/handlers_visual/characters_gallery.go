package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
)

const (
	maxRefGalleryImageBytes = 12 * 1024 * 1024
	refGalleryFetchTimeout  = 20 * time.Second
)

var (
	reRefIDToken         = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	reRefPoseThumbPath   = regexp.MustCompile(`^/thumbs/[A-Za-z0-9_-]+\.jpg$`)
	reRefPoseFullPath    = regexp.MustCompile(`^/img/[A-Za-z0-9_-]+\.png$`)
	reRefCostumeThumb    = regexp.MustCompile(`^/thumbs/[A-Za-z0-9_-]+\.webp$`)
	reRefCostumeFull     = regexp.MustCompile(`^/img/[A-Za-z0-9_-]+\.webp$`)
	reRefFaceThumbPath   = regexp.MustCompile(`^/img/thumb/[A-Za-z0-9_-]+\.webp$`)
	reRefFaceFullPath    = regexp.MustCompile(`^/img/full/[A-Za-z0-9_-]+\.png$`)
	refGalleryAngleNames = map[string]string{
		"front": "正面", "diagonal": "斜侧", "side": "侧面", "high": "俯视", "low": "仰视",
	}
	refGalleryAngleAlias = map[string]string{
		"front": "front", "正面": "front", "正视": "front",
		"diagonal": "diagonal", "diag": "diagonal", "斜侧": "diagonal", "四分之三": "diagonal", "3/4": "diagonal",
		"side": "side", "侧面": "side", "侧视": "side",
		"high": "high", "俯视": "high", "高角度": "high",
		"low": "low", "仰视": "low", "低角度": "low",
	}
)

type refGalleryVariant struct {
	ID             string `json:"id"`
	Angle          string `json:"angle"`
	AngleLabel     string `json:"angle_label"`
	AngleEN        string `json:"angle_en"`
	AngleJA        string `json:"angle_ja"`
	ThumbURL       string `json:"thumb_url"`
	ImageURL       string `json:"image_url"`
	CacheThumbPath string `json:"cache_thumb_path"`
	CacheFullPath  string `json:"cache_full_path"`
}

type refGalleryFace struct {
	ID             string   `json:"id"`
	RawID          string   `json:"raw_id"`
	Type           string   `json:"type"`
	Kind           string   `json:"kind"`
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	Section        string   `json:"section"`
	SectionLabel   string   `json:"section_label"`
	Category       string   `json:"category"`
	Hair           string   `json:"hair"`
	HairLabel      string   `json:"hair_label"`
	Hairstyle      string   `json:"hairstyle"`
	Style          string   `json:"style"`
	Width          int      `json:"width"`
	Height         int      `json:"height"`
	ThumbWidth     int      `json:"thumb_width"`
	ThumbHeight    int      `json:"thumb_height"`
	Bytes          int64    `json:"bytes"`
	Tags           []string `json:"tags"`
	NsfwFlag       bool     `json:"nsfw_flag"`
	SourceURL      string   `json:"source_url"`
	ThumbURL       string   `json:"thumb_url"`
	ImageURL       string   `json:"image_url"`
	LocalThumbPath string   `json:"local_thumb_path"`
	LocalFullPath  string   `json:"local_full_path"`
}

type refGalleryPose struct {
	ID           string              `json:"id"`
	LegacyID     string              `json:"legacy_id"`
	RawID        string              `json:"raw_id"`
	Type         string              `json:"type"`
	Kind         string              `json:"kind"`
	Code         string              `json:"code"`
	Name         string              `json:"name"`
	NameEN       string              `json:"name_en"`
	NameJA       string              `json:"name_ja"`
	Series       string              `json:"series"`
	SeriesLabel  string              `json:"series_label"`
	Group        string              `json:"group"`
	GroupLabel   string              `json:"group_label"`
	Category     string              `json:"category"`
	CategoryEN   string              `json:"category_en"`
	CategoryJA   string              `json:"category_ja"`
	Tags         []string            `json:"tags"`
	NsfwFlag     bool                `json:"nsfw_flag"`
	SourceURL    string              `json:"source_url"`
	DefaultAngle string              `json:"default_angle"`
	Variants     []refGalleryVariant `json:"variants"`
	VariantCount int                 `json:"variant_count"`
	ThumbURL     string              `json:"thumb_url"`
	ImageURL     string              `json:"image_url"`
}

type refGalleryCostume struct {
	ID             string   `json:"id"`
	RawID          string   `json:"raw_id"`
	Type           string   `json:"type"`
	Kind           string   `json:"kind"`
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	CategoryLabel  string   `json:"category_label"`
	Group          string   `json:"group"`
	GroupLabel     string   `json:"group_label"`
	Color          string   `json:"color"`
	ColorLabel     string   `json:"color_label"`
	ColorTone      string   `json:"color_tone"`
	Main           string   `json:"main"`
	Tags           []string `json:"tags"`
	NsfwFlag       bool     `json:"nsfw_flag"`
	SourceURL      string   `json:"source_url"`
	ThumbURL       string   `json:"thumb_url"`
	ImageURL       string   `json:"image_url"`
	CacheThumbPath string   `json:"cache_thumb_path"`
	CacheFullPath  string   `json:"cache_full_path"`
}

type refGalleryLookup struct {
	itemType string
	face     *refGalleryFace
	pose     *refGalleryPose
	costume  *refGalleryCostume
}

type refGalleryIndex struct {
	Schema      string              `json:"schema"`
	GeneratedAt string              `json:"generated_at"`
	Counts      map[string]int      `json:"counts"`
	Facets      map[string]any      `json:"facets"`
	Faces       []refGalleryFace    `json:"faces"`
	Poses       []refGalleryPose    `json:"poses"`
	Costumes    []refGalleryCostume `json:"costumes"`
	byID        map[string]refGalleryLookup
}

var (
	refGalleryCacheMu    sync.RWMutex
	refGalleryCachePath  string
	refGalleryCacheMtime int64
	refGalleryCacheSize  int64
	refGalleryCacheVal   *refGalleryIndex

	refGalleryTestMu        sync.RWMutex
	refGalleryTestOrigins   = map[string]string{}
	refGalleryTestTransport http.RoundTripper
)

func setRefGalleryOriginForTest(origin, replacement string) {
	refGalleryTestMu.Lock()
	defer refGalleryTestMu.Unlock()
	if replacement == "" {
		delete(refGalleryTestOrigins, strings.TrimRight(origin, "/"))
	} else {
		refGalleryTestOrigins[strings.TrimRight(origin, "/")] = strings.TrimRight(replacement, "/")
	}
}

func setRefGalleryTransportForTest(rt http.RoundTripper) {
	refGalleryTestMu.Lock()
	refGalleryTestTransport = rt
	refGalleryTestMu.Unlock()
}

func resolveRefGalleryIndexPath(d *common.Deps) string {
	if env := strings.TrimSpace(os.Getenv("OPC_REFERENCE_GALLERY_INDEX")); env != "" {
		return env
	}
	return filepath.Join(resolveAssetsRoot(d), "catalog", "reference_gallery_index.json")
}

func loadReferenceGalleryIndex(d *common.Deps) (*refGalleryIndex, error) {
	idxPath := resolveRefGalleryIndexPath(d)
	st, err := os.Stat(idxPath)
	if err != nil {
		return nil, fmt.Errorf("未找到参考图库索引文件 (%s): %w", idxPath, err)
	}
	mtime := st.ModTime().UnixNano()
	size := st.Size()

	refGalleryCacheMu.RLock()
	if refGalleryCacheVal != nil && refGalleryCachePath == idxPath && refGalleryCacheMtime == mtime && refGalleryCacheSize == size {
		val := refGalleryCacheVal
		refGalleryCacheMu.RUnlock()
		return val, nil
	}
	refGalleryCacheMu.RUnlock()

	raw, err := os.ReadFile(idxPath)
	if err != nil {
		return nil, fmt.Errorf("读取参考图库索引失败: %w", err)
	}
	var parsed refGalleryIndex
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &parsed); err != nil {
		return nil, fmt.Errorf("解析参考图库索引 JSON 失败: %w", err)
	}
	parsed.byID = make(map[string]refGalleryLookup, len(parsed.Faces)*2+len(parsed.Poses)*3+len(parsed.Costumes)*2)
	for i := range parsed.Faces {
		f := &parsed.Faces[i]
		lk := refGalleryLookup{itemType: "face", face: f}
		parsed.byID[f.ID] = lk
		if f.RawID != "" {
			parsed.byID[f.RawID] = lk
		}
	}
	for i := range parsed.Poses {
		p := &parsed.Poses[i]
		lk := refGalleryLookup{itemType: "pose", pose: p}
		parsed.byID[p.ID] = lk
		if p.LegacyID != "" {
			parsed.byID[p.LegacyID] = lk
		}
		if p.RawID != "" {
			parsed.byID[p.RawID] = lk
		}
	}
	for i := range parsed.Costumes {
		c := &parsed.Costumes[i]
		lk := refGalleryLookup{itemType: "costume", costume: c}
		parsed.byID[c.ID] = lk
		if c.RawID != "" {
			parsed.byID[c.RawID] = lk
		}
	}

	refGalleryCacheMu.Lock()
	refGalleryCachePath = idxPath
	refGalleryCacheMtime = mtime
	refGalleryCacheSize = size
	refGalleryCacheVal = &parsed
	refGalleryCacheMu.Unlock()
	return &parsed, nil
}
func normalizeGalleryAngle(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "all" || s == "全部" {
		return ""
	}
	if mapped, ok := refGalleryAngleAlias[s]; ok {
		return mapped
	}
	return s
}

func normalizeGalleryType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "all", "全部":
		return "all"
	case "pose", "poses", "姿态":
		return "pose"
	case "costume", "costumes", "outfit", "服饰":
		return "costume"
	case "face", "faces", "portrait", "人像":
		return "face"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func effectiveRefGovernance(id string, rawNSFW bool, ovs map[string]common.ReferenceGalleryItemGovernance) (enabled bool, nsfw bool) {
	enabled = true
	nsfw = rawNSFW
	if ov, ok := ovs[id]; ok {
		if ov.Enabled != nil {
			enabled = *ov.Enabled
		}
		if ov.NsfwFlag != nil {
			nsfw = *ov.NsfwFlag
		}
	}
	return enabled, nsfw
}

func matchAnyGalleryFacet(query string, candidates ...string) bool {
	if strings.TrimSpace(query) == "" {
		return true
	}
	for _, c := range candidates {
		if strings.TrimSpace(c) != "" && matchCharacterFacet(c, query) {
			return true
		}
	}
	return false
}

func matchGalleryKeyword(kw string, fields ...string) bool {
	if kw == "" {
		return true
	}
	lowKW := strings.ToLower(kw)
	hay := strings.ToLower(strings.Join(fields, " "))
	if strings.Contains(hay, lowKW) {
		return true
	}
	if syns, ok := characterFacetSynonyms[lowKW]; ok {
		for _, tok := range syns {
			if strings.Contains(hay, strings.ToLower(tok)) {
				return true
			}
		}
	}
	return false
}

func buildGalleryImageProxyURL(id, angle, variant string) string {
	q := url.Values{}
	q.Set("id", id)
	if angle != "" {
		q.Set("angle", angle)
	}
	q.Set("variant", variant)
	q.Set("inline", "1")
	return "/api/v1/characters/gallery/image?" + q.Encode()
}

type galleryFacetBucket struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

func sortedFacetBuckets(counts map[string]int, labels map[string]string) []galleryFacetBucket {
	out := make([]galleryFacetBucket, 0, len(counts))
	for k, c := range counts {
		if c <= 0 {
			continue
		}
		lbl := labels[k]
		if lbl == "" {
			lbl = k
		}
		out = append(out, galleryFacetBucket{Key: k, Label: lbl, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	return out
}

type galleryFacetCollector struct {
	angles          map[string]int
	angleLabels     map[string]string
	poseSeries      map[string]int
	poseSeriesLbl   map[string]string
	poseCats        map[string]int
	costumeCats     map[string]int
	costumeCatLbl   map[string]string
	costumeGroups   map[string]int
	costumeGroupLbl map[string]string
	costumeColors   map[string]int
	costumeColorLbl map[string]string
	faceSections    map[string]int
	faceSectionLbl  map[string]string
	faceHairs       map[string]int
	faceHairLbl     map[string]string
	synonymCounts   map[string]int
}

func newGalleryFacetCollector() *galleryFacetCollector {
	return &galleryFacetCollector{
		angles: map[string]int{}, angleLabels: map[string]string{},
		poseSeries: map[string]int{}, poseSeriesLbl: map[string]string{},
		poseCats: map[string]int{}, costumeCats: map[string]int{}, costumeCatLbl: map[string]string{},
		costumeGroups: map[string]int{}, costumeGroupLbl: map[string]string{},
		costumeColors: map[string]int{}, costumeColorLbl: map[string]string{},
		faceSections: map[string]int{}, faceSectionLbl: map[string]string{},
		faceHairs: map[string]int{}, faceHairLbl: map[string]string{},
		synonymCounts: map[string]int{},
	}
}

func (fc *galleryFacetCollector) recordPose(p *refGalleryPose, includeCat bool) {
	if p.Series != "" {
		fc.poseSeries[p.Series]++
		if p.SeriesLabel != "" {
			fc.poseSeriesLbl[p.Series] = p.SeriesLabel
		}
	}
	if includeCat && p.Category != "" {
		fc.poseCats[p.Category]++
	}
	if p.Series == "upper" {
		fc.synonymCounts["半身"]++
	} else {
		fc.synonymCounts["全身"]++
	}
	for _, v := range p.Variants {
		fc.angles[v.Angle]++
		if v.AngleLabel != "" {
			fc.angleLabels[v.Angle] = v.AngleLabel
		}
	}
}

func (fc *galleryFacetCollector) recordCostume(c *refGalleryCostume) {
	if c.Category != "" {
		fc.costumeCats[c.Category]++
		if c.CategoryLabel != "" {
			fc.costumeCatLbl[c.Category] = c.CategoryLabel
		}
	}
	if c.Group != "" {
		fc.costumeGroups[c.Group]++
		if c.GroupLabel != "" {
			fc.costumeGroupLbl[c.Group] = c.GroupLabel
		}
	}
	if c.Color != "" {
		fc.costumeColors[c.Color]++
		if c.ColorLabel != "" {
			fc.costumeColorLbl[c.Color] = c.ColorLabel
		}
	}
	for _, macro := range []string{"黑白灰", "大地暖棕", "莫兰迪", "冷色", "暖色"} {
		if matchAnyGalleryFacet(macro, c.Color, c.ColorLabel, c.ColorTone) {
			fc.synonymCounts[macro]++
		}
	}
}

func (fc *galleryFacetCollector) recordFace(f *refGalleryFace) {
	if f.Section != "" {
		fc.faceSections[f.Section]++
		if f.SectionLabel != "" {
			fc.faceSectionLbl[f.Section] = f.SectionLabel
		}
	}
	if f.Hair != "" {
		fc.faceHairs[f.Hair]++
		if f.HairLabel != "" {
			fc.faceHairLbl[f.Hair] = f.HairLabel
		}
	}
	for _, h := range []string{"短发", "中发", "中长发", "长发"} {
		if matchAnyGalleryFacet(h, f.Hair, f.HairLabel, f.Hairstyle) {
			fc.synonymCounts[h]++
		}
	}
}

func (fc *galleryFacetCollector) toMap() map[string]any {
	return map[string]any{
		"angles":             sortedFacetBuckets(fc.angles, fc.angleLabels),
		"pose_series":        sortedFacetBuckets(fc.poseSeries, fc.poseSeriesLbl),
		"pose_categories":    sortedFacetBuckets(fc.poseCats, nil),
		"costume_categories": sortedFacetBuckets(fc.costumeCats, fc.costumeCatLbl),
		"costume_groups":     sortedFacetBuckets(fc.costumeGroups, fc.costumeGroupLbl),
		"costume_colors":     sortedFacetBuckets(fc.costumeColors, fc.costumeColorLbl),
		"face_sections":      sortedFacetBuckets(fc.faceSections, fc.faceSectionLbl),
		"face_hairs":         sortedFacetBuckets(fc.faceHairs, fc.faceHairLbl),
		"synonym_counts":     fc.synonymCounts,
	}
}
func buildPoseGalleryMap(p *refGalleryPose, angleFilter string, enabled, nsfw bool) (map[string]any, bool) {
	pickedAngle := angleFilter
	if pickedAngle == "" {
		pickedAngle = p.DefaultAngle
		if pickedAngle == "" && len(p.Variants) > 0 {
			pickedAngle = p.Variants[0].Angle
		}
	}
	var picked *refGalleryVariant
	variantsOut := make([]map[string]any, 0, len(p.Variants))
	for i := range p.Variants {
		v := &p.Variants[i]
		if v.Angle == pickedAngle {
			picked = v
		}
		variantsOut = append(variantsOut, map[string]any{
			"id":              v.ID,
			"angle":           v.Angle,
			"angle_label":     v.AngleLabel,
			"label":           v.AngleLabel,
			"proxy_thumb_url": buildGalleryImageProxyURL(p.ID, v.Angle, "thumb"),
			"proxy_image_url": buildGalleryImageProxyURL(p.ID, v.Angle, "full"),
		})
	}
	if angleFilter != "" && picked == nil {
		return nil, false
	}
	if picked == nil && len(p.Variants) > 0 {
		picked = &p.Variants[0]
	}
	activeAngle, activeLabel := "front", "正面"
	if picked != nil {
		activeAngle, activeLabel = picked.Angle, picked.AngleLabel
	}
	return map[string]any{
		"id":              p.ID,
		"legacy_id":       p.LegacyID,
		"raw_id":          p.RawID,
		"type":            "pose",
		"kind":            "pose",
		"code":            p.Code,
		"name":            p.Name,
		"name_en":         p.NameEN,
		"series":          p.Series,
		"series_label":    p.SeriesLabel,
		"group":           p.Group,
		"group_label":     p.GroupLabel,
		"category":        p.Category,
		"category_label":  p.Category,
		"view_angle":      activeLabel,
		"angle":           activeAngle,
		"angle_label":     activeLabel,
		"tags":            p.Tags,
		"enabled":         enabled,
		"nsfw_flag":       nsfw,
		"raw_nsfw_flag":   p.NsfwFlag,
		"variant_count":   len(variantsOut),
		"variants":        variantsOut,
		"proxy_thumb_url": buildGalleryImageProxyURL(p.ID, activeAngle, "thumb"),
		"proxy_image_url": buildGalleryImageProxyURL(p.ID, activeAngle, "full"),
	}, true
}

func buildCostumeGalleryMap(c *refGalleryCostume, enabled, nsfw bool) map[string]any {
	return map[string]any{
		"id":              c.ID,
		"raw_id":          c.RawID,
		"type":            "costume",
		"kind":            "outfit",
		"code":            c.Code,
		"name":            c.Name,
		"category":        c.Category,
		"category_label":  c.CategoryLabel,
		"group":           c.Group,
		"group_label":     c.GroupLabel,
		"color":           c.Color,
		"color_label":     c.ColorLabel,
		"color_tone":      c.ColorTone,
		"main":            c.Main,
		"tags":            c.Tags,
		"enabled":         enabled,
		"nsfw_flag":       nsfw,
		"raw_nsfw_flag":   c.NsfwFlag,
		"proxy_thumb_url": buildGalleryImageProxyURL(c.ID, "reference", "thumb"),
		"proxy_image_url": buildGalleryImageProxyURL(c.ID, "reference", "full"),
	}
}

func buildFaceGalleryMap(f *refGalleryFace, enabled, nsfw bool) map[string]any {
	return map[string]any{
		"id":              f.ID,
		"raw_id":          f.RawID,
		"type":            "face",
		"kind":            "portrait",
		"code":            f.Code,
		"name":            f.Name,
		"section":         f.Section,
		"section_label":   f.SectionLabel,
		"category":        f.Category,
		"hair":            f.Hair,
		"hair_label":      f.HairLabel,
		"hairstyle":       f.Hairstyle,
		"style":           f.Style,
		"width":           f.Width,
		"height":          f.Height,
		"tags":            f.Tags,
		"enabled":         enabled,
		"nsfw_flag":       nsfw,
		"raw_nsfw_flag":   f.NsfwFlag,
		"proxy_thumb_url": buildGalleryImageProxyURL(f.ID, "reference", "thumb"),
		"proxy_image_url": buildGalleryImageProxyURL(f.ID, "reference", "full"),
	}
}

type refGalleryFilterOpts struct {
	ItemType       string
	Angle          string
	Category       string
	Group          string
	Color          string
	Hair           string
	Keyword        string
	NSFWFilter     string // "" | "nsfw" | "safe"
	AllowSensitive bool
	AllowDisabled  bool
	HideSensitive  bool
}

func queryReferenceGallery(idx *refGalleryIndex, ovs map[string]common.ReferenceGalleryItemGovernance, opts refGalleryFilterOpts) ([]map[string]any, *galleryFacetCollector, map[string]int) {
	fc := newGalleryFacetCollector()
	out := make([]map[string]any, 0, 128)
	visCounts := map[string]int{}

	canView := func(enabled, nsfw bool) bool {
		if !enabled && !opts.AllowDisabled {
			return false
		}
		if opts.HideSensitive && nsfw && !opts.AllowSensitive {
			return false
		}
		if opts.NSFWFilter == "nsfw" && !nsfw {
			return false
		}
		if opts.NSFWFilter == "safe" && nsfw {
			return false
		}
		return true
	}

	if opts.ItemType == "all" || opts.ItemType == "face" {
		for i := range idx.Faces {
			f := &idx.Faces[i]
			en, nsfw := effectiveRefGovernance(f.ID, f.NsfwFlag, ovs)
			if !canView(en, nsfw) {
				continue
			}
			fc.recordFace(f)
			visCounts["faces"]++
			visCounts["total_assets"]++
			visCounts["total_entries"]++
			if !matchAnyGalleryFacet(opts.Category, f.Section, f.SectionLabel, f.Category) ||
				!matchAnyGalleryFacet(opts.Hair, f.Hair, f.HairLabel, f.Hairstyle) ||
				!matchGalleryKeyword(opts.Keyword, f.ID, f.RawID, f.Code, f.Name, f.SectionLabel, f.HairLabel, strings.Join(f.Tags, " ")) {
				continue
			}
			if opts.Group != "" || opts.Color != "" || opts.Angle != "" {
				if opts.ItemType == "all" && (opts.Group != "" || opts.Color != "" || opts.Angle != "") {
					continue
				}
			}
			out = append(out, buildFaceGalleryMap(f, en, nsfw))
		}
	}

	if opts.ItemType == "all" || opts.ItemType == "pose" {
		for i := range idx.Poses {
			p := &idx.Poses[i]
			en, nsfw := effectiveRefGovernance(p.ID, p.NsfwFlag, ovs)
			if !canView(en, nsfw) {
				continue
			}
			groupMatched := matchAnyGalleryFacet(opts.Group, p.Group, p.GroupLabel, p.Series, p.SeriesLabel)
			fc.recordPose(p, groupMatched)
			visCounts["pose_groups"]++
			visCounts["pose_variants"] += len(p.Variants)
			visCounts["total_assets"] += len(p.Variants)
			visCounts["total_entries"]++
			if !groupMatched ||
				!matchAnyGalleryFacet(opts.Category, p.Category, p.CategoryEN, p.CategoryJA) ||
				!matchGalleryKeyword(opts.Keyword, p.ID, p.LegacyID, p.RawID, p.Code, p.Name, p.NameEN, p.Category, p.GroupLabel, strings.Join(p.Tags, " ")) {
				continue
			}
			if opts.Color != "" || opts.Hair != "" {
				continue
			}
			if m, ok := buildPoseGalleryMap(p, opts.Angle, en, nsfw); ok {
				out = append(out, m)
			}
		}
	}

	if opts.ItemType == "all" || opts.ItemType == "costume" {
		for i := range idx.Costumes {
			c := &idx.Costumes[i]
			en, nsfw := effectiveRefGovernance(c.ID, c.NsfwFlag, ovs)
			if !canView(en, nsfw) {
				continue
			}
			fc.recordCostume(c)
			visCounts["costumes"]++
			visCounts["total_assets"]++
			visCounts["total_entries"]++
			if !matchAnyGalleryFacet(opts.Category, c.Category, c.CategoryLabel) ||
				!matchAnyGalleryFacet(opts.Group, c.Group, c.GroupLabel) ||
				!matchAnyGalleryFacet(opts.Color, c.Color, c.ColorLabel, c.ColorTone) ||
				!matchGalleryKeyword(opts.Keyword, c.ID, c.RawID, c.Code, c.Name, c.CategoryLabel, c.GroupLabel, c.ColorLabel, c.Main, strings.Join(c.Tags, " ")) {
				continue
			}
			if opts.Hair != "" || opts.Angle != "" {
				continue
			}
			out = append(out, buildCostumeGalleryMap(c, en, nsfw))
		}
	}
	return out, fc, visCounts
}

// HandleListReferenceGallery 提供 4,070 角色参考图库（1,499 人像 + 1,164 姿态 + 1,407 服饰）分页检索与聚合维度计数。
func HandleListReferenceGallery(d *common.Deps) http.HandlerFunc {
	return handleListReferenceGallery(d)
}

func handleListReferenceGallery(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		idx, err := loadReferenceGalleryIndex(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		isAdmin := common.CanViewCrossWorkspaceAssets(r.Context(), d, claims)
		settings := common.LoadReferenceGallerySettings(r.Context(), d)
		ovs := common.LoadReferenceGalleryOverrides(r.Context(), d)
		q := r.URL.Query()
		page, size := common.ParsePagination(r)

		qSens := strings.ToLower(strings.TrimSpace(q.Get("include_sensitive")))
		allowSensitive := isAdmin && (qSens == "1" || qSens == "true")
		qDis := strings.ToLower(strings.TrimSpace(q.Get("include_disabled")))
		allowDisabled := isAdmin && ((qDis == "1" || qDis == "true") || allowSensitive)

		if !settings.Enabled && !allowSensitive && !allowDisabled {
			common.OK(w, map[string]any{
				"enabled":        false,
				"hide_sensitive": settings.HideSensitive,
				"items":          []any{},
				"total":          0,
				"page":           page,
				"page_size":      size,
				"counts":         idx.Counts,
				"facets":         map[string]any{},
			})
			return
		}

		nsfwMode := ""
		switch strings.ToLower(strings.TrimSpace(q.Get("nsfw"))) {
		case "1", "true", "nsfw":
			nsfwMode = "nsfw"
		case "0", "false", "safe":
			nsfwMode = "safe"
		}
		cat := strings.TrimSpace(q.Get("category"))
		if cat == "" {
			cat = strings.TrimSpace(q.Get("section"))
		}
		kw := strings.TrimSpace(q.Get("q"))
		if kw == "" {
			kw = strings.TrimSpace(q.Get("keyword"))
		}
		itemType := normalizeGalleryType(q.Get("type"))
		if itemType != "all" && itemType != "pose" && itemType != "costume" && itemType != "face" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "type 必须为 all / pose / costume / face")
			return
		}

		items, fc, visCounts := queryReferenceGallery(idx, ovs, refGalleryFilterOpts{
			ItemType:       itemType,
			Angle:          normalizeGalleryAngle(q.Get("angle")),
			Category:       cat,
			Group:          strings.TrimSpace(q.Get("group")),
			Color:          strings.TrimSpace(q.Get("color")),
			Hair:           strings.TrimSpace(q.Get("hair")),
			Keyword:        kw,
			NSFWFilter:     nsfwMode,
			AllowSensitive: allowSensitive,
			AllowDisabled:  allowDisabled,
			HideSensitive:  settings.HideSensitive,
		})

		total := len(items)
		start := min(total, (page-1)*size)
		end := min(total, start+size)
		common.OK(w, map[string]any{
			"enabled":        settings.Enabled,
			"hide_sensitive": settings.HideSensitive,
			"type":           itemType,
			"items":          items[start:end],
			"total":          total,
			"page":           page,
			"page_size":      size,
			"counts":         idx.Counts,
			"visible_counts": visCounts,
			"facets":         fc.toMap(),
		})
	}
}
func detectGalleryRasterMIME(buf []byte) string {
	if len(buf) >= 8 && bytes.Equal(buf[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		return "image/png"
	}
	if len(buf) >= 3 && buf[0] == 0xFF && buf[1] == 0xD8 && buf[2] == 0xFF {
		return "image/jpeg"
	}
	if len(buf) >= 12 && string(buf[:4]) == "RIFF" && string(buf[8:12]) == "WEBP" {
		return "image/webp"
	}
	return ""
}

func validateRefGalleryUpstreamURL(rawURL, itemType, variantKind string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u == nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("非法的参考图上游 URL")
	}
	host := strings.ToLower(u.Hostname())
	switch itemType {
	case "pose":
		if host != "ai-pose-gallery.pages.dev" {
			return errors.New("姿态上游域名不在白名单内")
		}
		if variantKind == "thumb" && !reRefPoseThumbPath.MatchString(u.Path) {
			return errors.New("姿态缩略图路径格式非法")
		}
		if variantKind != "thumb" && !reRefPoseFullPath.MatchString(u.Path) {
			return errors.New("姿态原图路径格式非法")
		}
	case "costume":
		if host != "ai-costume-gallery.pages.dev" {
			return errors.New("服饰上游域名不在白名单内")
		}
		if variantKind == "thumb" && !reRefCostumeThumb.MatchString(u.Path) {
			return errors.New("服饰缩略图路径格式非法")
		}
		if variantKind != "thumb" && !reRefCostumeFull.MatchString(u.Path) {
			return errors.New("服饰原图路径格式非法")
		}
	case "face":
		if host != "ai-portrait-gallery.pages.dev" {
			return errors.New("人像上游域名不在白名单内")
		}
		if variantKind == "thumb" && !reRefFaceThumbPath.MatchString(u.Path) {
			return errors.New("人像缩略图路径格式非法")
		}
		if variantKind != "thumb" && !reRefFaceFullPath.MatchString(u.Path) {
			return errors.New("人像原图路径格式非法")
		}
	default:
		return errors.New("不支持的参考图类别")
	}
	return nil
}

func resolveRefGalleryDirs(d *common.Deps) (facesDir, cacheDir string) {
	baseDir := strings.TrimSpace(os.Getenv("OPC_REFERENCE_GALLERY_DIR"))
	if baseDir == "" {
		if d != nil && d.Storage != nil {
			if p, err := d.Storage.SafePath("reference_gallery"); err == nil {
				baseDir = p
			}
		}
		if baseDir == "" && d != nil && d.Config != nil && strings.TrimSpace(d.Config.StorageDir) != "" {
			baseDir = filepath.Join(d.Config.StorageDir, "reference_gallery")
		}
		if baseDir == "" {
			baseDir = "/mnt/data/opc/storage/reference_gallery"
		}
	}
	facesDir = strings.TrimSpace(os.Getenv("OPC_REFERENCE_GALLERY_FACES_DIR"))
	if facesDir == "" {
		facesDir = filepath.Join(baseDir, "faces")
	}
	cacheDir = strings.TrimSpace(os.Getenv("OPC_REFERENCE_GALLERY_CACHE_DIR"))
	if cacheDir == "" {
		cacheDir = filepath.Join(baseDir, "cache")
	}
	return filepath.Clean(facesDir), filepath.Clean(cacheDir)
}

func safeSubFilePath(rootDir, rel string) (string, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	cleanRel := filepath.Clean(strings.TrimLeft(rel, "/"))
	absTarget, err := filepath.Abs(filepath.Join(absRoot, cleanRel))
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(absTarget, absRoot+string(os.PathSeparator)) {
		return "", errors.New("非法参考图本地路径")
	}
	return absTarget, nil
}

func readVerifiedLocalGalleryFile(absPath string) ([]byte, string, bool) {
	if absPath == "" {
		return nil, "", false
	}
	st, err := os.Stat(absPath)
	if err != nil || st.IsDir() || st.Size() <= 0 || st.Size() > maxRefGalleryImageBytes {
		return nil, "", false
	}
	raw, err := os.ReadFile(absPath)
	if err != nil || len(raw) > maxRefGalleryImageBytes {
		return nil, "", false
	}
	mime := detectGalleryRasterMIME(raw)
	if mime == "" {
		return nil, "", false
	}
	return raw, mime, true
}

func writeVerifiedCacheFile(absPath string, data []byte) {
	if absPath == "" || len(data) == 0 || len(data) > maxRefGalleryImageBytes {
		return
	}
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".refcache_*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		_ = os.Remove(tmpName)
	}
}

type refGalleryImageSpec struct {
	CanonicalID  string
	RawID        string
	ItemType     string
	Kind         string
	Name         string
	Code         string
	Category     string
	ColorTone    string
	Hairstyle    string
	GroupTag     string
	Angle        string
	AngleLabel   string
	Tags         []string
	NsfwFlag     bool
	VariantKind  string // thumb | full
	LocalAbsPath string
	CacheAbsPath string
	RemoteURL    string
	Filename     string
}

func stripCachePrefix(rel, fallback string) string {
	s := strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(rel)), "/")
	s = strings.TrimPrefix(s, "reference_gallery/cache/")
	if s == "" {
		return fallback
	}
	return s
}

func resolveRefGalleryImageSpec(d *common.Deps, idx *refGalleryIndex, rawID, rawAngle, variantKind string) (*refGalleryImageSpec, error) {
	lk, ok := idx.byID[strings.TrimSpace(rawID)]
	if !ok {
		return nil, errors.New("参考图素材不存在")
	}
	facesDir, cacheDir := resolveRefGalleryDirs(d)
	if variantKind != "thumb" {
		variantKind = "full"
	}

	switch lk.itemType {
	case "face":
		f := lk.face
		if !reRefIDToken.MatchString(f.RawID) {
			return nil, errors.New("非法人像编码")
		}
		localRel, cacheRel, remoteURL, ext := "full/"+f.RawID+".png", "face/img/"+f.RawID+".png", f.ImageURL, ".png"
		if variantKind == "thumb" {
			localRel, cacheRel, remoteURL, ext = "thumbs/"+f.RawID+".webp", "face/thumbs/"+f.RawID+".webp", f.ThumbURL, ".webp"
		}
		localAbs, _ := safeSubFilePath(facesDir, localRel)
		cacheAbs, _ := safeSubFilePath(cacheDir, cacheRel)
		return &refGalleryImageSpec{
			CanonicalID: f.ID, RawID: f.RawID, ItemType: "face", Kind: "portrait", Name: f.Name, Code: f.Code,
			Category: f.SectionLabel, Hairstyle: f.HairLabel, GroupTag: f.Section, Angle: "reference", AngleLabel: "人像参考",
			Tags: f.Tags, NsfwFlag: f.NsfwFlag, VariantKind: variantKind,
			LocalAbsPath: localAbs, CacheAbsPath: cacheAbs, RemoteURL: remoteURL, Filename: f.RawID + ext,
		}, nil

	case "pose":
		p := lk.pose
		angle := normalizeGalleryAngle(rawAngle)
		if angle == "" || angle == "reference" {
			angle = p.DefaultAngle
			if angle == "" && len(p.Variants) > 0 {
				angle = p.Variants[0].Angle
			}
		}
		var picked *refGalleryVariant
		for i := range p.Variants {
			if p.Variants[i].Angle == angle {
				picked = &p.Variants[i]
				break
			}
		}
		if picked == nil {
			return nil, errors.New("姿态素材或指定视角不存在")
		}
		cacheRel := stripCachePrefix(picked.CacheFullPath, "pose/img/"+picked.ID+".png")
		remoteURL, ext := picked.ImageURL, ".png"
		if variantKind == "thumb" {
			cacheRel = stripCachePrefix(picked.CacheThumbPath, "pose/thumbs/"+picked.ID+".jpg")
			remoteURL, ext = picked.ThumbURL, ".jpg"
		}
		cacheAbs, _ := safeSubFilePath(cacheDir, cacheRel)
		return &refGalleryImageSpec{
			CanonicalID: p.ID, RawID: p.RawID, ItemType: "pose", Kind: "pose", Name: p.Name, Code: p.Code,
			Category: p.Category, GroupTag: p.GroupLabel, Angle: picked.Angle, AngleLabel: picked.AngleLabel,
			Tags: p.Tags, NsfwFlag: p.NsfwFlag, VariantKind: variantKind,
			CacheAbsPath: cacheAbs, RemoteURL: remoteURL, Filename: picked.ID + ext,
		}, nil

	case "costume":
		c := lk.costume
		cacheRel := stripCachePrefix(c.CacheFullPath, "costume/img/"+c.RawID+".webp")
		remoteURL := c.ImageURL
		if variantKind == "thumb" {
			cacheRel = stripCachePrefix(c.CacheThumbPath, "costume/thumbs/"+c.RawID+".webp")
			remoteURL = c.ThumbURL
		}
		cacheAbs, _ := safeSubFilePath(cacheDir, cacheRel)
		return &refGalleryImageSpec{
			CanonicalID: c.ID, RawID: c.RawID, ItemType: "costume", Kind: "outfit", Name: c.Name, Code: c.Code,
			Category: c.CategoryLabel, ColorTone: c.ColorLabel, GroupTag: c.GroupLabel, Angle: "reference", AngleLabel: "服饰参考",
			Tags: c.Tags, NsfwFlag: c.NsfwFlag, VariantKind: variantKind,
			CacheAbsPath: cacheAbs, RemoteURL: remoteURL, Filename: c.RawID + ".webp",
		}, nil
	}
	return nil, errors.New("不支持的参考图类别")
}
func fetchAndVerifyGalleryRemote(ctx context.Context, spec *refGalleryImageSpec) ([]byte, string, error) {
	if err := validateRefGalleryUpstreamURL(spec.RemoteURL, spec.ItemType, spec.VariantKind); err != nil {
		return nil, "", err
	}
	targetURL := spec.RemoteURL
	refGalleryTestMu.RLock()
	rt := refGalleryTestTransport
	for orig, repl := range refGalleryTestOrigins {
		if strings.HasPrefix(targetURL, orig+"/") || targetURL == orig {
			targetURL = repl + strings.TrimPrefix(targetURL, orig)
			break
		}
	}
	refGalleryTestMu.RUnlock()

	client := &http.Client{
		Timeout:   refGalleryFetchTimeout,
		Transport: rt,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("参考图请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, "", fmt.Errorf("安全策略拦截：参考图代理禁止 HTTP 重定向 (%d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("原站图片暂不可用（HTTP %d）", resp.StatusCode)
	}
	if resp.ContentLength > maxRefGalleryImageBytes {
		return nil, "", errors.New("参考图片超过 12MB")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRefGalleryImageBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取参考图响应流失败: %w", err)
	}
	if len(data) > maxRefGalleryImageBytes {
		return nil, "", errors.New("参考图片超过 12MB")
	}
	mimeType := detectGalleryRasterMIME(data)
	if mimeType == "" {
		return nil, "", errors.New("参考图不是有效 PNG/JPEG/WebP 图片")
	}
	writeVerifiedCacheFile(spec.CacheAbsPath, data)
	return data, mimeType, nil
}

func loadRefGalleryImageBytes(ctx context.Context, spec *refGalleryImageSpec) ([]byte, string, string, error) {
	if spec.ItemType == "face" && spec.LocalAbsPath != "" {
		if raw, mime, ok := readVerifiedLocalGalleryFile(spec.LocalAbsPath); ok {
			return raw, mime, "local_face", nil
		}
	}
	if spec.CacheAbsPath != "" {
		if raw, mime, ok := readVerifiedLocalGalleryFile(spec.CacheAbsPath); ok {
			return raw, mime, "disk_cache", nil
		}
	}
	raw, mime, err := fetchAndVerifyGalleryRemote(ctx, spec)
	if err != nil {
		return nil, "", "", err
	}
	return raw, mime, "remote_proxy", nil
}

func checkRefGalleryAccess(ctx context.Context, d *common.Deps, claims *security.Claims, spec *refGalleryImageSpec) (bool, string) {
	isAdmin := common.CanViewCrossWorkspaceAssets(ctx, d, claims)
	settings := common.LoadReferenceGallerySettings(ctx, d)
	ovs := common.LoadReferenceGalleryOverrides(ctx, d)
	en, nsfw := effectiveRefGovernance(spec.CanonicalID, spec.NsfwFlag, ovs)
	if !settings.Enabled && !isAdmin {
		return false, "管理员已关闭参考图库公共访问"
	}
	if !en && !isAdmin {
		return false, "该参考图条目已被管理员停用"
	}
	if settings.HideSensitive && nsfw && !isAdmin {
		return false, "该参考图属于敏感分类，当前策略已屏蔽"
	}
	return true, ""
}
func findExistingGallerySavedAsset(
	ctx context.Context,
	d *common.Deps,
	wsID string,
	spec *refGalleryImageSpec,
) (map[string]any, bool) {
	var charID, existingAssetID string
	if hasDB(d) {
		var name, cat, viewAngle, colorTone, region, hairstyle, imgPath, promptZH string
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT id, name, COALESCE(category,''), COALESCE(view_angle,''), COALESCE(color_tone,''),
			       COALESCE(region,''), COALESCE(hairstyle,''), COALESCE(image_path,''), COALESCE(prompt_zh,''),
			       COALESCE(meta->>'asset_id','')
			FROM character_catalog
			WHERE workspace_id=$1
			  AND COALESCE(source_type,'')='reference_gallery'
			  AND meta->>'gallery_id'=$2
			  AND COALESCE(meta->>'angle','')=$3
			ORDER BY created_at DESC
			LIMIT 1
		`, wsID, spec.CanonicalID, spec.Angle).Scan(
			&charID, &name, &cat, &viewAngle, &colorTone, &region, &hairstyle, &imgPath, &promptZH, &existingAssetID,
		)
		if err != nil {
			return nil, false
		}
	} else {
		memPrivateChars.RLock()
		for _, it := range memPrivateChars.items {
			if it.WorkspaceID != wsID || it.SourceType != "reference_gallery" {
				continue
			}
			gid, _ := it.Meta["gallery_id"].(string)
			ang, _ := it.Meta["angle"].(string)
			aid, _ := it.Meta["asset_id"].(string)
			if gid == spec.CanonicalID && ang == spec.Angle && aid != "" {
				charID = it.ID
				existingAssetID = aid
				break
			}
		}
		memPrivateChars.RUnlock()
	}
	if charID == "" || existingAssetID == "" {
		return nil, false
	}
	fp, _, err := loadAssetFilePart(ctx, d, wsID, existingAssetID)
	if err != nil || len(fp.Data) == 0 {
		return nil, false
	}
	return map[string]any{
		"asset_id":      existingAssetID,
		"character_id":  charID,
		"id":            existingAssetID,
		"url":           "/api/v1/assets/" + existingAssetID + "/download?inline=1",
		"thumbnail_url": "/api/v1/assets/" + existingAssetID + "/download?thumb=1&inline=1",
		"gallery_id":    spec.CanonicalID,
		"angle":         spec.Angle,
		"reused":        true,
	}, true
}

func saveGallerySpecAsPrivateAsset(
	ctx context.Context,
	d *common.Deps,
	claims *security.Claims,
	idx *refGalleryIndex,
	spec *refGalleryImageSpec,
	data []byte,
	mimeType string,
	customName string,
) (map[string]any, error) {
	if strings.TrimSpace(customName) == "" {
		if existing, ok := findExistingGallerySavedAsset(ctx, d, claims.WorkspaceID, spec); ok {
			return existing, nil
		}
	}
	extra := map[string]any{
		"gallery_id":   spec.CanonicalID,
		"gallery_type": spec.ItemType,
		"angle":        spec.Angle,
		"code":         spec.Code,
	}
	asset, err := saveAndRegisterAsset(ctx, d, claims.WorkspaceID, claims.UserID, "image", "character_ref",
		spec.Filename, mimeType, "", spec.Kind, data, extra)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(customName)
	if name == "" {
		name = spec.Name
		if spec.ItemType == "pose" && spec.AngleLabel != "" {
			name = spec.Name + " · " + spec.AngleLabel
		}
	}
	var angleVars []map[string]any
	if spec.ItemType == "pose" {
		if lk, ok := idx.byID[spec.CanonicalID]; ok && lk.pose != nil {
			for _, v := range lk.pose.Variants {
				angleVars = append(angleVars, map[string]any{
					"angle": v.Angle, "angle_label": v.AngleLabel,
					"proxy_thumb_url": buildGalleryImageProxyURL(spec.CanonicalID, v.Angle, "thumb"),
					"proxy_image_url": buildGalleryImageProxyURL(spec.CanonicalID, v.Angle, "full"),
				})
			}
		}
	}
	ch, err := saveGalleryPrivateCharacter(ctx, d, characterItem{
		WorkspaceID: claims.WorkspaceID, Kind: spec.Kind, Code: spec.Code, Name: name,
		Category: spec.Category, ViewAngle: spec.AngleLabel, ColorTone: spec.ColorTone,
		Region: spec.GroupTag, Hairstyle: spec.Hairstyle, ImagePath: asset.SignedURL,
		PromptZH: name, Tags: spec.Tags, SourceType: "reference_gallery",
		AngleVariants: angleVars, ColorTag: spec.ColorTone, GroupTag: spec.GroupTag, NsfwFlag: spec.NsfwFlag,
		Meta: map[string]any{"asset_id": asset.ID, "gallery_id": spec.CanonicalID, "angle": spec.Angle},
	}, asset.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"asset_id": asset.ID, "character_id": ch.ID, "id": asset.ID,
		"url": asset.SignedURL, "thumbnail_url": "/api/v1/assets/" + asset.ID + "/download?thumb=1&inline=1",
		"gallery_id": spec.CanonicalID, "angle": spec.Angle, "character": ch,
	}, nil
}

// HandleFetchReferenceGalleryImage 安全代理或直读本地/缓存 4,070 参考图（禁用重定向、<=12MB、魔数校验、nosniff、支持 inline=1 与顺带收藏入库）。
func HandleFetchReferenceGalleryImage(d *common.Deps) http.HandlerFunc {
	return handleFetchReferenceGalleryImage(d)
}

func handleFetchReferenceGalleryImage(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		idx, err := loadReferenceGalleryIndex(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		q := r.URL.Query()
		variant := strings.ToLower(strings.TrimSpace(q.Get("variant")))
		if variant == "" && (q.Get("thumb") == "1" || q.Get("thumb") == "true") {
			variant = "thumb"
		}
		spec, err := resolveRefGalleryImageSpec(d, idx, q.Get("id"), q.Get("angle"), variant)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if allowed, reason := checkRefGalleryAccess(r.Context(), d, claims, spec); !allowed {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, reason)
			return
		}
		data, mimeType, sourceTag, err := loadRefGalleryImageBytes(r.Context(), spec)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}

		wantSave := q.Get("save") == "1" || q.Get("save_as_asset") == "1"
		if wantSave && r.Method == http.MethodGet {
			if saved, sErr := saveGallerySpecAsPrivateAsset(r.Context(), d, claims, idx, spec, data, mimeType, ""); sErr == nil {
				if q.Get("format") == "json" {
					common.OK(w, saved)
					return
				}
				w.Header().Set("X-Saved-Asset-Id", fmt.Sprint(saved["asset_id"]))
				w.Header().Set("X-Saved-Character-Id", fmt.Sprint(saved["character_id"]))
			}
		}

		wantInline := (q.Get("inline") == "1" || q.Get("disposition") == "inline" || variant == "thumb") && q.Get("download") != "1"
		disposition := "attachment"
		if wantInline {
			disposition = "inline"
		}
		w.Header().Set("Content-Type", mimeType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Gallery-Source", sourceTag)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename*=UTF-8''%s`, disposition, url.PathEscape(spec.Filename)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	}
}

// HandleSaveReferenceGalleryAsset 将 4,070 参考图下载校验并写入工作空间私有素材库与 character_catalog。
func HandleSaveReferenceGalleryAsset(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			ID          string `json:"id"`
			Angle       string `json:"angle"`
			Name        string `json:"name"`
			SaveAsAsset bool   `json:"save_as_asset"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		idx, err := loadReferenceGalleryIndex(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		spec, err := resolveRefGalleryImageSpec(d, idx, req.ID, req.Angle, "full")
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if allowed, reason := checkRefGalleryAccess(r.Context(), d, claims, spec); !allowed {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, reason)
			return
		}
		data, mimeType, _, err := loadRefGalleryImageBytes(r.Context(), spec)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}
		saved, err := saveGallerySpecAsPrivateAsset(r.Context(), d, claims, idx, spec, data, mimeType, req.Name)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, saved)
	}
}
