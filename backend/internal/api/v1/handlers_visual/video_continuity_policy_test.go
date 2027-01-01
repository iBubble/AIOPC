package handlers_visual

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestApplyMultiSegmentContinuityPolicyStripsRestartAndTransient(t *testing.T) {
	prev := []string{
		"integrated_multimodal_description: [Shot 1] <Picture 1> From the opening pose, a woman with short black hair and a red silk dress turns around, picks up the porcelain cup under warm golden rim light.\n\noverall_soundscape: soft breeze",
		"保持首帧，她在暖光中微笑，然后起身推开门走向阳台，最后坐下。",
	}
	bible := []string{"[资产圣经: short black hair, red silk dress, turns around, warm golden rim light]"}
	cur := "From the initial frame, she raises the teacup and gazes out into the rain."

	out := ApplyMultiSegmentContinuityPolicy(prev, cur, bible)
	if strings.Contains(strings.ToLower(out), "opening pose") ||
		strings.Contains(strings.ToLower(out), "initial frame") ||
		strings.Contains(out, "保持首帧") {
		t.Fatalf("应剥离中英文重启构图词，实际输出: %s", out)
	}
	if !strings.Contains(out, "(Visual continuity locks:") {
		t.Fatalf("缺少括号持久视觉约束: %s", out)
	}
	lockEnd := strings.Index(out, ")")
	lockPart := out[:lockEnd+1]
	for _, forbidden := range []string{"turns around", "picks up", "推开门", "坐下", "起身"} {
		if strings.Contains(strings.ToLower(lockPart), forbidden) {
			t.Fatalf("持久锁严禁包含瞬时动作词 %q: %s", forbidden, lockPart)
		}
	}
	for _, wantLock := range []string{"short black hair", "red silk dress", "warm golden rim light"} {
		if !strings.Contains(strings.ToLower(lockPart), wantLock) {
			t.Fatalf("持久锁遗漏核心属性 %q: %s", wantLock, lockPart)
		}
	}
	if !strings.Contains(out, "Established state:") {
		t.Fatalf("缺少既定背景态承接: %s", out)
	}
	if !strings.Contains(out, "gazes out into the rain") {
		t.Fatalf("丢失当前段核心新动作: %s", out)
	}
}

func TestApplyMultiSegmentContinuityPolicyCapsLastFourEvents(t *testing.T) {
	prev := []string{"事件1转身，事件2拿起钥匙，事件3推开门，事件4走到窗边，事件5坐下，事件6抬手看表。"}
	out := ApplyMultiSegmentContinuityPolicy(prev, "她深吸一口气望向街景。", nil)
	if strings.Contains(out, "已完成转身") || strings.Contains(out, "已拿起钥匙") {
		t.Fatalf("既定背景态应仅保留最近最后 1–4 条事件，不应保留更早事件: %s", out)
	}
	if !strings.Contains(out, "门已推开") || !strings.Contains(out, "处于坐姿") || !strings.Contains(out, "看表") {
		t.Fatalf("应保留末尾最近事件并转为既定态: %s", out)
	}
}

func TestPhysicalFiveStepCausalityHelpers(t *testing.T) {
	chain := PhysicalFiveStepChain{
		Preparation:       "微微屈膝重心前移",
		ContactForce:      "右手掌心贴紧木门发力推压",
		SpatialTrajectory: "门扇沿合页圆弧向外平稳敞开",
		PhysicalOutcome:   "门缝风铃随气流轻晃作响",
		SettledState:      "门完全开启定格在门挡处",
	}
	formatted := FormatPhysicalFiveStepChain(chain)
	if strings.Count(formatted, "->") != 4 {
		t.Fatalf("五步因果链格式异常: %q", formatted)
	}
	if g := BuildPhysicalFiveStepGuidancePrompt("zh"); !strings.Contains(g, "预备蓄势") || !strings.Contains(g, "稳态收势") {
		t.Fatalf("中文五步规范缺失关键步骤: %q", g)
	}
	if g := BuildPhysicalFiveStepGuidancePrompt("en"); !strings.Contains(g, "preparation") || !strings.Contains(g, "settled end state") {
		t.Fatalf("英文五步规范缺失关键步骤: %q", g)
	}
	enhanced := EnhancePromptWithPhysicalFiveStep("角色走到门前。", &chain)
	if !strings.Contains(enhanced, "角色走到门前。") || !strings.Contains(enhanced, formatted) {
		t.Fatalf("EnhancePromptWithPhysicalFiveStep 拼装异常: %q", enhanced)
	}
}

func TestEncodeImageForVLMDownscalesToJPEGAndPreservesTransparentWhiteBg(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1200, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 1200; x++ {
			if x < 600 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0}) // 全透明像素
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 20, G: 120, B: 220, A: 255})
			}
		}
	}
	var rawBuf bytes.Buffer
	if err := png.Encode(&rawBuf, img); err != nil {
		t.Fatalf("编码测试 PNG 失败: %v", err)
	}

	outBytes, dataURL, err := EncodeImageForVLM(rawBuf.Bytes(), 512, 85)
	if err != nil {
		t.Fatalf("EncodeImageForVLM 失败: %v", err)
	}
	if !strings.HasPrefix(dataURL, "data:image/jpeg;base64,") {
		t.Fatalf("期望返回 JPEG DataURL，实际前缀: %s", dataURL[:min(40, len(dataURL))])
	}
	b64Part := strings.TrimPrefix(dataURL, "data:image/jpeg;base64,")
	decodedB64, _ := base64.StdEncoding.DecodeString(b64Part)
	if !bytes.Equal(decodedB64, outBytes) {
		t.Fatalf("DataURL Base64 内容与返回字节不一致")
	}

	decImg, format, err := image.Decode(bytes.NewReader(outBytes))
	if err != nil || format != "jpeg" {
		t.Fatalf("期望解码为 JPEG，实际 format=%s err=%v", format, err)
	}
	b := decImg.Bounds()
	if max(b.Dx(), b.Dy()) > 512 || b.Dx() != 512 || b.Dy() != 341 {
		t.Fatalf("期望等比缩放到 512x341，实际 %dx%d", b.Dx(), b.Dy())
	}
	r, g, bl, _ := decImg.At(10, 10).RGBA()
	if (r>>8) < 230 || (g>>8) < 230 || (bl>>8) < 230 {
		t.Fatalf("全透明区域经 VLM 缩图后应呈浅白底而非黑底，实际 RGB=(%d,%d,%d)", r>>8, g>>8, bl>>8)
	}
	if _, _, err := EncodeImageForVLM([]byte("invalid-image"), 512, 85); err == nil {
		t.Fatalf("损坏图像输入应返回错误")
	}
}
