"""11 套动效模板与全部 17 个场景包槽位安全文本标签生成表。"""

from __future__ import annotations

_FALLBACK_FILLERS: tuple[str, ...] = (
    "要点拆解",
    "内容提要",
    "核心观点",
    "展开讲述",
    "细节观察",
    "镜头回顾",
    "关键步骤",
    "实践参考",
    "本期小结",
    "回到主题",
)


def _build_pack_scene_table(title: str, p0: str, p1: str, p2: str) -> dict[tuple[str, int], list[str]]:
    """构造全部 7 个 1.0.0 动效包共 17 个场景的精确文本槽位映射表。"""
    return {
        ("paper-ball-performance", 0): [
            "口播现场", "主题聚合", "素材", "01", "声音", "02", "画面", "03",
            "人物", "04", "节奏", "05", "主题", "06", "从片段", "到整体", title,
        ],
        ("paper-ball-performance", 1): [
            "口播现场", title, "内容预告", "VOL", "本期日历", "段落 ", "往下看", "本期内容回顾",
            p0, "话题", "口播", "画面", "文字", "声音", "讲解", "素材", "提示",
            p1, p2, "回到主题", "本期回顾", "段落索引", "第 ",
        ],
        ("kinetic-performance", 0): [
            title, "本期口播", "听原声，读重点", "听", "看", title, "主题 / 讲述 / 回顾",
            "开场", "讲述", "回顾", "听到这里", "跟随本期讲述", "本期回顾", "口播笔记", "记住重点", "本期口播",
        ],
        ("kinetic-performance", 1): [
            "口播现场", title, "本期讲述", "镜头回看", p0, p1, p2, "细节", "回到主题", "本期小结",
        ],
        ("kinetic-performance", 2): [
            "思路拆解", title, "核心方法观察", p0, p1, p2, "节奏", "口播方法",
            "梳理规律　→　提炼步骤　→　反复使用", "形成流程", "回到主题", "本期小结",
        ],
        ("continuous-performance", 0): [
            title, "主题", p0, "听", "看", "记", "从原声中提取要点", "口播现场",
            "把要点收在一起", "本期内容提要", p1, "开场　＋　讲解　＋　回顾",
            "话题", "观点", "细节", "总结", "回到讲述", "跟随原声展开",
            "本期小结", "换个角度", "再看", p2, title,
        ],
        ("continuous-performance", 1): [
            "01", title, "观点拆解", "核心脉络", "聚焦", "围绕核心主题，", "拆成可执行步骤",
            "本期要点 · 结构梳理", "把内容，拆成", "清晰的三段", p0, p1, p2,
            "主题 · 切入", "节奏 · 展开", "重点 · 呼应", "总结",
            "关键要点 → 落地行动", "切入  →  引入 / 视角 / 案例", "展开  →  细节 / 节奏 / 对比",
            "收束  →  结论 / 金句 / 复盘", "从分散观点，到", "完整表达",
            "主题 + 案例 + 结论", "口播工坊", "小结",
        ],
        ("stage-performance", 0): [
            title, "本期口播", "听一段完整的讲述", "本期内容", "回到主题", "内容提要", title,
            "听原声 · 看重点", "主题", "讲解", "回顾", "本期精选", "口播笔记",
            "听到这里", "记住这个要点", "本期回顾", "口播现场",
        ],
        ("stage-performance", 1): [
            title, "细节展开", "回归表达本身", "口播现场", p0, p1, p2, "画面 · 节奏 · 表达", "要点回看", "本期小结",
        ],
        ("stage-performance", 2): [
            title, "三个要点", "归纳本期内容", "主题", "跟随口播", p0, p1, p2,
            "重点拆解", "从原声提取要点", "①", "本期结论", title, "从细节回到整体", "口播拆解",
        ],
    }


def _extend_pack_scene_table(table: dict[tuple[str, int], list[str]], title: str, p0: str, p1: str, p2: str) -> None:
    """补充其余场景包的全部场景映射，避免扩展 scene 或包名直调时退回短表重复标题。"""
    table.update(
        {
            ("editorial-performance", 0): [
                title, "本期口播", "听原声，读重点", "内容索引", title,
                "01　开场", "02　讲述", "03　回顾", "开场　／　讲述　／　回顾",
                "本期", "讲述", "跟随原声", "本期笔记", "重点", "回顾",
                title, "口播现场", "内容编辑部　／　", "01", "口播笔记", "01",
            ],
            ("editorial-performance", 1): [
                title, "真实讲述 · 要点拆解", "原声实录 · 原速", p0, p1, p2,
                "细节决定观感", "选题　／　结构　／　节奏　／　表达",
                "本期口播 · 核心画面", "本期口播 · 重点卡", "重点回看 · ▶",
                "片段回顾 · 细节观察", "围绕主题展开", "口播现场", "内容编辑部　／　",
                "02", "视角梳理", "01",
            ],
            ("editorial-performance", 2): [
                title, "要点", "本期手记", "拆开讲，记下来", p0, p1, p2, "主题",
                "整理成一页", "口播笔记", "内容 · 节奏 · 要点", title,
                "口播现场", "编辑手记 ／", "03", "本期手记", "01",
            ],
            ("classic-performance", 0): [
                "本期口播", title, "内容提要", "从原声开始", "拆开讲解", "口播笔记",
                title, "开场 · 讲述 · 回顾", "本期要点", "听", "看", "记",
                "回到主题", "从素材到成片", "本期小结", "听到这里", "重点回顾", title,
            ],
            ("classic-performance", 1): [
                "本期回看", title, "讲述抓重点", "口播现场", p0, p1, p2,
                "深度拆解", "核心论据", "换个角度", "细节决定完成度", "内容回顾",
            ],
            ("classic-performance", 2): [
                "逻辑拆解", "方法观察", "核心怎么落地？", title,
                "把复杂问题拆成可复用步骤", "清晰表达结构", "把要点沉淀下来",
                p0, p1, p2, "转场呼应", "要点清单", "可复用",
                "规则 · 节奏 · 重点", "开场切入", "要点展开", "结论收口", "留住关键印象",
            ],
            ("paper-balance", 0): [
                "口播现场", "本期话题", "听", "看", "原声", "讲述", "读", "重点",
                "VOICE", "本期", title, "听讲述 → 读重点", "原声", "讲述", "重点", "口播笔记",
            ],
        }
    )


_TEMPLATE_TO_PACK_SCENE: dict[str, tuple[str, int]] = {
    "stage-performance": ("stage-performance", 0),
    "stage-breakdown": ("stage-performance", 2),
    "editorial-performance": ("editorial-performance", 0),
    "editorial-notebook": ("editorial-performance", 2),
    "kinetic-performance": ("kinetic-performance", 0),
    "kinetic-focus": ("kinetic-performance", 1),
    "paper-balance": ("paper-balance", 0),
    "classic-performance": ("classic-performance", 0),
    "paper-ball-performance": ("paper-ball-performance", 0),
    "paper-calendar": ("paper-ball-performance", 1),
    "continuous-container": ("continuous-performance", 0),
    "continuous-performance": ("continuous-performance", 0),
}


def resolve_slot_labels(
    template_id: str,
    title: str,
    points: list[str],
    pack_name: str | None = None,
    scene_idx: int | None = None,
    slot_count: int | None = None,
) -> list[str]:
    """按模板 ID 或 (pack, scene) 返回完整安全槽位标签，防止未命中导致多余槽位重复标题。"""
    clean_points = [str(p).strip() for p in points if str(p).strip()]
    p0 = clean_points[0] if len(clean_points) > 0 else title
    p1 = clean_points[1] if len(clean_points) > 1 else "展开"
    p2 = clean_points[2] if len(clean_points) > 2 else "回顾"

    table = _build_pack_scene_table(title, p0, p1, p2)
    _extend_pack_scene_table(table, title, p0, p1, p2)

    norm_tid = (template_id or "").strip().lower().replace("_", "-")
    norm_pack = (pack_name or "").strip().lower().replace("_", "-")

    labels: list[str] | None = None
    if norm_pack and scene_idx is not None:
        labels = table.get((norm_pack, int(scene_idx)))
    if labels is None and norm_tid in _TEMPLATE_TO_PACK_SCENE:
        mapped_pack, mapped_scene = _TEMPLATE_TO_PACK_SCENE[norm_tid]
        eff_scene = int(scene_idx) if scene_idx is not None else mapped_scene
        labels = table.get((mapped_pack, eff_scene)) or table.get((mapped_pack, mapped_scene))
    if labels is None and norm_pack:
        labels = table.get((norm_pack, 0))

    result = list(labels) if labels is not None else [title, p0, p1, p2]
    target_len = max(len(result), int(slot_count or 0))
    if len(result) < target_len:
        # 使用要点与语义短词补足未知扩展槽位，避免在前端回退成全部重复默认 title
        pad_pool = [p for p in (p0, p1, p2, *_FALLBACK_FILLERS) if p]
        idx = 0
        while len(result) < target_len:
            result.append(pad_pool[idx % len(pad_pool)])
            idx += 1
    return result
