package common

import (
	"context"
	"strings"
	"testing"
)

func TestBuildDefaultPerformanceNegativeGuardAndImplicitFACS(t *testing.T) {
	ctx := context.Background()

	negEN := BuildDefaultPerformanceNegativeGuard(ctx, nil, "en")
	if !strings.Contains(negEN, "facial distortion") || !strings.Contains(negEN, "deformed hands") || !strings.Contains(negEN, "flickering background") {
		t.Fatalf("英文结构化防畸变负面约束召回缺失: %q", negEN)
	}

	negZH := BuildDefaultPerformanceNegativeGuard(ctx, nil, "zh")
	if !strings.Contains(negZH, "面部稳定不变形") || !strings.Contains(negZH, "手部五指正确") {
		t.Fatalf("中文结构化防畸变负面约束召回缺失: %q", negZH)
	}

	guidance := BuildImplicitFACSCraftGuidance(ctx, nil, "江南烟雨古镇密信，神情警觉、压抑隐忍，结尾夕阳微微笑意")
	if guidance == "" {
		t.Fatal("BuildImplicitFACSCraftGuidance 不应返回空")
	}
	if !strings.Contains(guidance, "FACS") && !strings.Contains(guidance, "表情英译控词") {
		t.Fatalf("隐式 FACS 规范未包含肌肉或表情控词内容: %q", guidance)
	}
	if !strings.Contains(guidance, "防畸变约束") {
		t.Fatalf("隐式 FACS 规范缺少防畸变约束摘要: %q", guidance)
	}
	if len([]rune(guidance)) > 600 {
		t.Fatalf("隐式 FACS 规范长度超过 600 字限制: len=%d", len([]rune(guidance)))
	}
}
