-- 完整用户积分制度迁移脚本 (004_points_system_full.sql)
-- 1. 写入/升级全站 37 项功能积分定价规则（图片生成 5 分/张，其余按等价 Token 算力评估）
INSERT INTO points_pricing_rules(module_key, display_name, category, cost_points, unit_desc, enabled, description, updated_at) VALUES
('image', '智能图片生成与编辑', 'visual', 5, '张', TRUE, '文生图、多图参考图生图（按张计费，失败退还）', NOW()),
('ecommerce', '电商一键套图', 'visual', 5, '张', TRUE, '电商四分类套图及失败项重绘（按张计费，失败退还）', NOW()),
('ecommerce_copy', '电商 AI 整理文案', 'visual', 2, '次', TRUE, 'Qwen3.8 结构化整理商品介绍/卖点/规格文案', NOW()),
('video_ai_write', '短视频提示词 AI 写作', 'visual', 2, '次', TRUE, 'Qwen3.8 多模态单镜头视频提示词生成', NOW()),
('video_long_write', '长视频多段 AI 写作', 'visual', 4, '次', TRUE, 'Qwen3.8 1–3 段连续影视分镜脚本生成', NOW()),
('video', 'AI 视频生成（单段）', 'visual', 30, '条', TRUE, 'MiniMax-H3 音画同步单段视频生成', NOW()),
('video_grid_split', '宫格分镜拆格', 'visual', 1, '次', TRUE, '6/9/18/25 宫格自动拆格与裁边', NOW()),
('video_grid_compose', '宫格分镜合成视频', 'visual', 10, '镜', TRUE, '宫格分镜逐镜重绘与视频合成（按有效镜头数）', NOW()),
('video_director', '全功能导演台多段生成', 'visual', 30, '段', TRUE, 'MiniMax-H3 导演台连续分段生成（按勾选段数）', NOW()),
('orbit_360', '360° 商品环绕展示', 'visual', 25, '条', TRUE, '商品 360° 环绕立体短片生成', NOW()),
('director', 'AI 影视导演分镜策划', 'visual', 6, '套', TRUE, '结构化影视分镜、资产圣经与 H3 提示词策划', NOW()),
('upscale', '视频高清画质增强', 'visual', 15, '次', TRUE, '720P/1080P/4K 视频增强与关键帧超分', NOW()),
('character_lib', '角色库白模动作制作', 'visual', 10, '个', TRUE, '彩色原片提取人体白模动作模板', NOW()),
('digital_human', '数字人视频生成', 'avatar_audio', 35, '条', TRUE, '文字口播/长音频/视频人物/高清固定镜头数字人', NOW()),
('digital_human_faceless', '不露脸配音解说视频', 'avatar_audio', 8, '条', TRUE, 'TTS 配音与画面自动对齐剪辑合成', NOW()),
('digital_human_fulldrive', '全驱数字人 · 云端 API', 'avatar_audio', 50, '条', TRUE, '全身动作驱动与多语种云端数字人合成', NOW()),
('music_polish', '音乐曲风 AI 润色', 'avatar_audio', 1, '次', TRUE, 'Qwen3.8 单行专业音乐风格标签整理', NOW()),
('music_lyrics', '音乐歌词 AI 生成/润色', 'avatar_audio', 2, '次', TRUE, 'Qwen3.8 结构化分段歌词创作与润色', NOW()),
('music', 'AI 音乐创作', 'avatar_audio', 15, '首', TRUE, 'YuE2-3B 歌曲与纯音乐完整音频生成', NOW()),
('music_transcribe', '音频 AI 扒谱', 'avatar_audio', 5, '次', TRUE, 'SheetSage2 旋律、BPM 与和弦 ABC 乐谱转录', NOW()),
('voice_clone', '声音克隆声纹学习', 'avatar_audio', 5, '次', TRUE, 'CAM++ 声纹特征提取与共享音色注册', NOW()),
('voice_tts', '方言与克隆 TTS 合成', 'avatar_audio', 2, '次', TRUE, 'VoiceClone / CosyVoice3 方言及声纹语音合成', NOW()),
('voice_convert', '人声/歌声变声转换', 'avatar_audio', 4, '次', TRUE, '扩散音色转换与半音移调处理', NOW()),
('voice_separate', '人声伴奏分离', 'avatar_audio', 3, '次', TRUE, '音频人声与背景伴奏双轨源分离', NOW()),
('voice_volc_tts', '火山豆包云音色 V3 合成', 'avatar_audio', 3, '次', TRUE, '火山豆包 V3 云端高质量语音合成', NOW()),
('audio_stt', '中文语音识别（STT/F1）', 'avatar_audio', 1, '次', TRUE, 'Faster-Whisper 语音转文字及全局 F1 语音输入', NOW()),
('clip_analyze', '智能剪辑 AI 高光分析', 'clip_ops', 5, '次', TRUE, 'Faster-Whisper 字幕识别与 Qwen3.8 高光切片分析', NOW()),
('clip', '智能剪辑与口播成片渲染', 'clip_ops', 10, '条', TRUE, '自动剪辑成片与动效口播模板渲染', NOW()),
('clip_export', '剪映草稿 / OTIO 导出', 'clip_ops', 2, '次', TRUE, '专业非编剪映草稿 ZIP 与 OpenTimelineIO 导出', NOW()),
('kf_ai_reply', '微信客服 AI 联调测试', 'clip_ops', 1, '次', TRUE, '客服大模型直连调试与客户消息模拟回复', NOW()),
('short_ops_render', '短视频运营模板渲染', 'clip_ops', 10, '条', TRUE, '短视频矩阵模板配音、字幕与画面一键成片', NOW()),
('analysis', '视频深度与白模提取', 'clip_ops', 10, '次', TRUE, '视频深度图与人体白模姿态序列提取', NOW()),
('analysis_motion_replica', '原片多视图动作复刻', 'clip_ops', 30, '条', TRUE, '多视图角色参考姿态迁移视频生成', NOW()),
('replica', '白模动作迁移复刻', 'clip_ops', 30, '条', TRUE, '角色图 + 白模序列动作驱动视频复刻', NOW()),
('replica_analyze', '原视频单人替换切点分析', 'clip_ops', 5, '次', TRUE, '场景换镜切点检测与双背景 RMBG 人物遮罩分析', NOW()),
('replica_replace', '原视频单人替换合成', 'clip_ops', 35, '条', TRUE, '复核切点后分段角色替换与成片拼接', NOW()),
('drama', '短剧复刻工坊全片拆解', 'clip_ops', 15, '套', TRUE, '短剧视觉理解、角色圣经与逐镜分镜拆解', NOW())
ON CONFLICT (module_key) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    category = EXCLUDED.category,
    cost_points = EXCLUDED.cost_points,
    unit_desc = EXCLUDED.unit_desc,
    enabled = EXCLUDED.enabled,
    description = EXCLUDED.description,
    updated_at = NOW();

-- 2. 上线默认开启全站积分扣费总开关（管理员仍可在后台总览或定价页随时关闭）
INSERT INTO system_settings(key, value, description, updated_at)
VALUES('points_billing', '{"enabled":true}'::jsonb, '积分扣费总开关（默认开启，支持后台一键关闭切换限免）', NOW())
ON CONFLICT (key) DO UPDATE SET
    value = EXCLUDED.value,
    description = EXCLUDED.description,
    updated_at = NOW();

-- 3. 创建部分退分幂等唯一索引
CREATE UNIQUE INDEX IF NOT EXISTS uidx_points_ledger_partial_refund
    ON points_ledger(ref_type, ref_id)
    WHERE ref_id <> '' AND change_type = 'task_partial_refund';
