package handlers_clip_ops

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestDramaStripBase64ForPrompt(t *testing.T) {
	bigB64 := strings.Repeat("iVBORw0KGgoAAAANSUhEUgAA", 900) // ~21.6KB per frame
	frames := make([]any, 0, 12)
	for i := 0; i < 12; i++ {
		frames = append(frames, map[string]any{
			"frame_index":   i + 1,
			"timestamp_sec": float64(i) * 0.5,
			"image_b64":     bigB64,
			"preview_url":   "data:image/png;base64," + bigB64[:4000],
			"raw_blob":      bigB64[:4000],
			"caption":       "女主转身回眸",
		})
	}
	understand := map[string]any{
		"duration_sec":  5.17,
		"resolution":    "1080x1920",
		"asr_text":      "这一次我不会再退让。",
		"scene_summary": "都市夜雨街头对峙",
		"frames":        frames,
	}

	raw := serializeUnderstandForPrompt(understand, 16000)
	if len(raw) >= 1500 {
		t.Fatalf("240KB base64 未被彻底清洗，输出仍达 %d 字节", len(raw))
	}
	if strings.Contains(raw, "iVBORw0KGgo") || strings.Contains(raw, "data:image/") {
		t.Fatalf("清洗结果仍残留 base64 串: %s", raw[:min(200, len(raw))])
	}
	for _, want := range []string{"这一次我不会再退让", "都市夜雨街头对峙", "女主转身回眸", "5.17"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("清洗误删结构化文本 %q: %s", want, raw)
		}
	}

	// 验证极端大文本仍受 maxBytes=16000 硬上限保护
	hugeText := map[string]any{"transcript": strings.Repeat("这是一段真实中文台词。", 3000)}
	capped := serializeUnderstandForPrompt(hugeText, 16000)
	if len(capped) > 16000 {
		t.Fatalf("超长文本未严控 <=16000 字节，实际 %d", len(capped))
	}
}

func TestReplicaWhiteModelFlexStringCompatibility(t *testing.T) {
	type whiteReq struct {
		CharacterAssetIDs   []string   `json:"character_asset_ids"`
		MotionTemplateID    string     `json:"motion_template_id"`
		Quality             flexString `json:"quality"`
		ConsistencyStrength flexString `json:"consistency_strength"`
	}
	cases := []struct {
		body        string
		wantQuality string
		wantConsist string
	}{
		{`{"character_asset_ids":["ast_1"],"motion_template_id":"mot_1","quality":768,"consistency_strength":0.85}`, "768", "0.85"},
		{`{"character_asset_ids":["ast_1"],"motion_template_id":"mot_1","quality":"1080","consistency_strength":"high"}`, "1080", "high"},
		{`{"character_asset_ids":["ast_1"],"motion_template_id":"mot_1","quality":null,"consistency_strength":null}`, "", ""},
	}
	for _, tc := range cases {
		var req whiteReq
		if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
			t.Fatalf("解析白模请求体失败(%s): %v", tc.body, err)
		}
		if string(req.Quality) != tc.wantQuality || string(req.ConsistencyStrength) != tc.wantConsist {
			t.Fatalf("flexString 解析不符预期: got=(%q,%q) want=(%q,%q)", req.Quality, req.ConsistencyStrength, tc.wantQuality, tc.wantConsist)
		}
	}
}

func TestComposeBlueMaskFromDualBGSubpixelAlpha(t *testing.T) {
	const w, h = 60, 60
	orig := image.NewNRGBA(image.Rect(0, 0, w, h))
	blackBG := image.NewNRGBA(image.Rect(0, 0, w, h))
	whiteBG := image.NewNRGBA(image.Rect(0, 0, w, h))

	fg := color.NRGBA{R: 180, G: 150, B: 130, A: 255}
	bg := color.NRGBA{R: 50, G: 120, B: 50, A: 255}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			alpha := 0.0
			if x >= 20 && x < 40 && y >= 20 && y < 40 {
				alpha = 1.0
			} else if x >= 19 && x <= 40 && y >= 19 && y <= 40 {
				alpha = 0.5 // 1px 亚像素抗锯齿边缘
			}
			orig.SetNRGBA(x, y, color.NRGBA{
				R: clampU8(alpha*float64(fg.R) + (1-alpha)*float64(bg.R)),
				G: clampU8(alpha*float64(fg.G) + (1-alpha)*float64(bg.G)),
				B: clampU8(alpha*float64(fg.B) + (1-alpha)*float64(bg.B)),
				A: 255,
			})
			blackBG.SetNRGBA(x, y, color.NRGBA{
				R: clampU8(alpha * float64(fg.R)),
				G: clampU8(alpha * float64(fg.G)),
				B: clampU8(alpha * float64(fg.B)),
				A: 255,
			})
			whiteBG.SetNRGBA(x, y, color.NRGBA{
				R: clampU8(alpha*float64(fg.R) + (1-alpha)*255.0),
				G: clampU8(alpha*float64(fg.G) + (1-alpha)*255.0),
				B: clampU8(alpha*float64(fg.B) + (1-alpha)*255.0),
				A: 255,
			})
		}
	}
	encodePNG := func(img image.Image) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}

	origBytes, blackBytes, whiteBytes := encodePNG(orig), encodePNG(blackBG), encodePNG(whiteBG)
	outPNG, fgRatio, conf, err := composeBlueMaskFromDualBG(origBytes, blackBytes, whiteBytes)
	if err != nil {
		t.Fatalf("双纯色差分合成失败: %v", err)
	}
	if fgRatio < 0.10 || fgRatio > 0.16 || conf < 80.0 || conf > 98.5 {
		t.Fatalf("前景占比或真实置信度异常: fgRatio=%.4f conf=%.1f", fgRatio, conf)
	}
	outImg, err := png.Decode(bytes.NewReader(outPNG))
	if err != nil {
		t.Fatalf("解码合成蓝罩 PNG 失败: %v", err)
	}
	center := color.NRGBAModel.Convert(outImg.At(30, 30)).(color.NRGBA)
	if int(center.B) <= int(center.R)+40 {
		t.Fatalf("前景人物中心未呈现鲜明科技蓝遮罩 (期望 B > R+40): got=%+v", center)
	}
	edge := color.NRGBAModel.Convert(outImg.At(19, 30)).(color.NRGBA)
	if int(edge.B) <= int(edge.R)+60 || edge.B < 180 {
		t.Fatalf("前景过渡轮廓未描亮青蓝边: got=%+v", edge)
	}
	corner := color.NRGBAModel.Convert(outImg.At(5, 5)).(color.NRGBA)
	if math.Abs(float64(corner.R)-50) > 1 || math.Abs(float64(corner.G)-120) > 1 || math.Abs(float64(corner.B)-50) > 1 {
		t.Fatalf("背景区域被误染: got=%+v", corner)
	}

	// 验证纯背景（全黑 vs 全白）诚实返回 fgRatio=0, conf=0（严禁硬编码 96）
	emptyBlack, emptyWhite := image.NewNRGBA(image.Rect(0, 0, 10, 10)), image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			emptyBlack.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
			emptyWhite.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
		}
	}
	_, zeroRatio, zeroConf, err := composeBlueMaskFromDualBG(encodePNG(emptyBlack), encodePNG(emptyBlack), encodePNG(emptyWhite))
	if err != nil || zeroRatio != 0 || zeroConf != 0 {
		t.Fatalf("无前景图必须诚实返回 fgRatio=0 conf=0: err=%v ratio=%.4f conf=%.1f", err, zeroRatio, zeroConf)
	}

	// 验证 extractRMBGImageBytes 兼容 JSON base64 响应
	b64DataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(blackBytes)
	gotB := extractRMBGImageBytes(&srvor.BinaryOrJSONResult{IsBinary: false, JSONPayload: map[string]any{"image_b64": b64DataURL}})
	if !bytes.Equal(gotB, blackBytes) {
		t.Fatalf("extractRMBGImageBytes 未能正确解码 JSON base64 图像")
	}
}
