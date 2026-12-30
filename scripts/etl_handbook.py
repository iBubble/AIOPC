# -*- coding: utf-8 -*-
"""核心表演手册与 SKILL.md 结构化清洗模块。"""

import os
import re
import zipfile
import xml.etree.ElementTree as ET

NS = {"w": "http://schemas.openxmlformats.org/wordprocessingml/2006/main"}

# 常见情绪三轴经验映射（无显式标注时由章节与情绪特征推导）
DEFAULT_AXIS_BY_CAT = {
    "悲伤、崩溃与失去": {"pressure": 4, "amplitude": 2, "control": 4},
    "爱意、温柔与幸福": {"pressure": 3, "amplitude": 3, "control": 2},
    "笑意、羞怯与轻快": {"pressure": 2, "amplitude": 3, "control": 2},
    "冷意、愤怒与权力感": {"pressure": 5, "amplitude": 2, "control": 5},
    "冲击、恐惧与决绝": {"pressure": 5, "amplitude": 3, "control": 3},
}


def clean_text(raw: str) -> str:
    """清理控制符、BOM 与冗余空白。"""
    if not raw:
        return ""
    txt = str(raw).replace("\ufeff", "").replace("\x01", " ").replace("\u00a0", " ")
    txt = re.sub(r"[ \t]+", " ", txt)
    txt = re.sub(r"\n{3,}", "\n\n", txt)
    return txt.strip()


def _parse_docx_body(docx_path: str):
    with zipfile.ZipFile(docx_path) as zf:
        tree = ET.fromstring(zf.read("word/document.xml"))
    return list(tree.find("w:body", NS))


def _p_info(el):
    st = el.find("./w:pPr/w:pStyle", NS)
    sv = st.attrib.get("{http://schemas.openxmlformats.org/wordprocessingml/2006/main}val", "") if st is not None else ""
    text = clean_text("".join(x.text or "" for x in el.findall(".//w:t", NS)))
    return sv, text


def _tbl_rows(el):
    rows = []
    for tr in el.findall("./w:tr", NS):
        cells = []
        for tc in tr.findall("./w:tc", NS):
            parts = []
            for p in tc.findall(".//w:p", NS):
                pt = clean_text("".join(x.text or "" for x in p.findall(".//w:t", NS)))
                if pt:
                    parts.append(pt)
            cells.append("\n".join(parts))
        if any(cells):
            rows.append(cells)
    return rows


def parse_handbook_docx(docx_path: str):
    """解析《AI角色表情动作与镜头表演提示词手册_最终整合版.docx》三大核心部分。"""
    body = _parse_docx_body(docx_path)
    sec, cat, cur = "", "", None
    part1, part2, part3 = [], [], []
    for el in body:
        tag = el.tag.split("}")[-1]
        if tag == "p":
            sv, txt = _p_info(el)
            if sv == "3":
                sec = txt
            elif sv == "4":
                cat = txt
            elif sv == "5" and txt:
                cur = {"cat": cat, "title": txt, "ps": [], "tbls": []}
                if sec.startswith("第一部分"):
                    part1.append(cur)
                elif sec.startswith("第二部分"):
                    part2.append(cur)
                elif sec.startswith("第三部分"):
                    part3.append(cur)
            elif cur is not None and txt and not set(txt).issubset({"—", "-", " "}):
                cur["ps"].append(txt)
        elif tag == "tbl" and cur is not None:
            cur["tbls"].append(_tbl_rows(el))

    return _build_emotion_arcs(part1), _build_expressions(part2), _build_action_closeups(part3)


def _strip_prefix(txt: str, prefixes):
    for pf in prefixes:
        if txt.startswith(pf):
            return txt[len(pf):].strip()
    return txt


def _build_emotion_arcs(part1):
    items = []
    time_re = re.compile(r"^(\d+(?:\.\d+)?\s*[–\-—~]\s*\d+(?:\.\d+)?\s*秒)\s*(.+)$")
    for idx, raw in enumerate(part1, 1):
        cat = clean_text(raw["cat"])
        title = clean_text(raw["title"])
        insight, scene_setup, beats, breakdown, key_actions, formula = "", "", [], [], "", ""
        for p in raw["ps"]:
            if p.startswith("场景与核心设定"):
                scene_setup = _strip_prefix(p, ["场景与核心设定"])
            else:
                m = time_re.match(p)
                if m:
                    beats.append({"time": clean_text(m.group(1)), "desc": clean_text(m.group(2))})
                elif scene_setup:
                    scene_setup += "\n" + p
                else:
                    scene_setup = p
        for tbl in raw["tbls"]:
            flat = " ".join(c for r in tbl for c in r)
            if "编辑补充" in flat:
                insight = _strip_prefix(clean_text(tbl[0][0]), ["编辑补充"])
            elif tbl and len(tbl[0]) >= 3 and tbl[0][0] == "层级":
                for row in tbl[1:]:
                    if len(row) >= 3:
                        breakdown.append({"layer": row[0], "element": row[1], "detail": row[2]})
                        if not beats and ("秒" in row[1] or "阶段" in row[1] or "起势" in row[1]):
                            beats.append({"time": row[1], "desc": row[2]})
            elif "关键动作" in flat:
                key_actions = _strip_prefix(clean_text(tbl[0][0]), ["关键动作"])
            elif "通用公式" in flat:
                formula = _strip_prefix(clean_text(" ".join(tbl[0])), ["通用公式"])
        if not beats and scene_setup:
            beats = [{"time": "全程表演", "desc": scene_setup[:160]}]
        beat_lines = [f"[{b['time']}] {b['desc']}" for b in beats]
        prompt_zh = "\n".join(x for x in [f"【场景与核心设定】{scene_setup}" if scene_setup else "", *beat_lines] if x)
        items.append({
            "id": f"craft_arc_{idx:03d}",
            "domain": "emotion_arc",
            "category": cat,
            "sub_category": title,
            "title": f"{title}（{cat}）" if "·" not in title else title,
            "summary": insight or (scene_setup[:110] + ("…" if len(scene_setup) > 110 else "")),
            "prompt_zh": prompt_zh,
            "prompt_en": "",
            "negative_prompt": "面部稳定不变形，五官位置恒定，表情不夸张不卡通化，保持真人肌肉微表情范围",
            "applicable_modules": ["video-gen", "director-storyboard", "grid-storyboard", "digital-human", "ai-assistant"],
            "tags": ["情绪弧线", cat, title.split("·")[0].strip()],
            "sort_order": idx,
            "meta": {
                "scene_setup": scene_setup,
                "editorial_insight": insight,
                "timeline_beats": beats,
                "breakdown_rows": breakdown,
                "key_actions": key_actions,
                "formula": formula,
                "three_axis": DEFAULT_AXIS_BY_CAT.get(cat, {"pressure": 4, "amplitude": 2, "control": 4}),
                "source_file": "AI角色表情动作与镜头表演提示词手册_最终整合版.docx",
            },
        })
    return items


def _build_expressions(part2):
    items = []
    for idx, raw in enumerate(part2, 1):
        cat = clean_text(raw["cat"])
        title = clean_text(raw["title"])
        desc = clean_text(" ".join(raw["ps"]))
        prompt_en, prompt_zh = "", ""
        if raw["tbls"]:
            for row in raw["tbls"][0]:
                if len(row) >= 2:
                    k = row[0].strip().upper()
                    v = clean_text(row[1])
                    if k == "EN":
                        prompt_en = v
                    elif k == "中文" or k == "ZH":
                        prompt_zh = v
        en_name = title.split("/")[-1].strip() if "/" in title else ""
        items.append({
            "id": f"craft_expr_{idx:03d}",
            "domain": "expression",
            "category": cat,
            "sub_category": title.split("/")[0].strip(),
            "title": title,
            "summary": desc,
            "prompt_zh": prompt_zh or desc,
            "prompt_en": prompt_en or en_name,
            "negative_prompt": "表情自然克制，无五官崩坏或过度夸张变形",
            "applicable_modules": ["image-gen", "video-gen", "director-storyboard", "grid-storyboard", "digital-human"],
            "tags": ["表情词典", cat.split("(")[0].strip(), title.split("/")[0].strip()],
            "sort_order": idx,
            "meta": {
                "en_label": en_name,
                "source_file": "AI角色表情动作与镜头表演提示词手册_最终整合版.docx",
            },
        })
    return items


def _build_action_closeups(part3):
    items = []
    for idx, raw in enumerate(part3, 1):
        cat = clean_text(raw["cat"])
        title = clean_text(raw["title"])
        insight, copy_prompt = "", ""
        for tbl in raw["tbls"]:
            flat = " ".join(c for r in tbl for c in r)
            if "编辑补充" in flat:
                insight = _strip_prefix(clean_text(tbl[0][0]), ["编辑补充"])
            elif "复制版" in flat:
                copy_prompt = _strip_prefix(clean_text(tbl[0][0]), ["复制版（编辑整理）", "复制版"])
        task_lines, desc_lines, neg_lines = [], [], []
        mode = ""
        for p in raw["ps"]:
            if p == "任务":
                mode = "task"
            elif p == "描述":
                mode = "desc"
            elif p.startswith("禁止：") or p.startswith("禁止:"):
                neg_lines.append(_strip_prefix(p, ["禁止：", "禁止:"]))
            elif mode == "task":
                task_lines.append(p)
            else:
                desc_lines.append(p)
        desc_full = "\n".join(desc_lines)
        items.append({
            "id": f"craft_act_{idx:03d}",
            "domain": "action_closeup",
            "category": cat,
            "sub_category": title,
            "title": title,
            "summary": insight or " ".join(task_lines),
            "prompt_zh": copy_prompt or desc_full,
            "prompt_en": "",
            "negative_prompt": "；".join(neg_lines),
            "applicable_modules": ["video-gen", "image-gen", "director-storyboard", "grid-storyboard", "digital-human"],
            "tags": ["动作与特写", cat, title.split("-")[0].strip()],
            "sort_order": idx,
            "meta": {
                "task": " ".join(task_lines),
                "detail_lines": desc_lines,
                "editorial_insight": insight,
                "source_file": "AI角色表情动作与镜头表演提示词手册_最终整合版.docx",
            },
        })
    return items


def parse_skill_md(skill_path: str):
    """解析 SKILL.md 中的 FACS 肌肉规则、手部/姿态词、镜头驱动表、负面约束及 Seedance 示例。"""
    with open(skill_path, "r", encoding="utf-8") as f:
        text = clean_text(f.read())

    action_atoms, perf_rules, seedance_examples = [], [], []
    lines = text.splitlines()

    def _parse_md_tables(section_text: str):
        blocks = re.findall(r"((?:\|[^\n]+\|\n)+)", section_text)
        tables = []
        for blk in blocks:
            rows = []
            for ln in blk.strip().splitlines():
                if re.match(r"^\|\s*[-:| ]+\|$", ln.strip()):
                    continue
                cols = [clean_text(c) for c in ln.strip().strip("|").split("|")]
                rows.append(cols)
            if len(rows) >= 2:
                tables.append(rows)
        return tables

    # 1. 第四部分手部动作 & 身体姿态原子库
    sec4 = text.split("## 四、身体动作与道具")[1].split("## 五、表情控制词典")[0]
    t4 = _parse_md_tables(sec4)
    idx_atom = 100
    for ti, tbl in enumerate(t4):
        sub_cat = "手部动作原子" if ti == 0 else "身体姿态原子"
        for row in tbl[1:]:
            if len(row) >= 3:
                idx_atom += 1
                action_atoms.append({
                    "id": f"craft_act_{idx_atom:03d}",
                    "domain": "action_closeup",
                    "category": sub_cat,
                    "sub_category": row[0],
                    "title": f"{row[0]}（{row[1]}）",
                    "summary": f"情绪含义：{row[1]}",
                    "prompt_zh": row[2],
                    "prompt_en": "",
                    "negative_prompt": "手部五指正确，关节弯曲自然，肢体不穿模",
                    "applicable_modules": ["video-gen", "image-gen", "director-storyboard", "grid-storyboard", "digital-human"],
                    "tags": ["动作原子", sub_cat, row[0]],
                    "sort_order": idx_atom,
                    "meta": {"emotion_meaning": row[1], "source_file": "SKILL.md"},
                })

    # 2. performance_rule：FACS 肌肉词 + 复合表情 + 镜头驱动表 + 负面约束 + 真人感原则
    rule_idx = 0
    sec1 = text.split("## 一、面部动作语言")[1].split("## 二、情绪表演链")[0]
    for ti, tbl in enumerate(_parse_md_tables(sec1)):
        cat = ["FACS 眉部 AU", "FACS 眼部 AU", "FACS 唇部 AU", "FACS 复合表情组合"][min(ti, 3)]
        for row in tbl[1:]:
            if len(row) >= 3:
                rule_idx += 1
                perf_rules.append({
                    "id": f"craft_rule_{rule_idx:03d}",
                    "domain": "performance_rule",
                    "category": cat,
                    "sub_category": row[0],
                    "title": f"{row[0]} · {row[1]}",
                    "summary": f"肌肉组合/编码：{row[1]}",
                    "prompt_zh": row[2],
                    "prompt_en": "",
                    "negative_prompt": "表情保持真人肌肉活动范围，不夸张不变形",
                    "applicable_modules": ["video-gen", "director-storyboard", "grid-storyboard", "image-gen", "ai-assistant"],
                    "tags": ["FACS", cat, row[0]],
                    "sort_order": rule_idx,
                    "meta": {"au_or_combo": row[1], "source_file": "SKILL.md"},
                })

    sec3 = text.split("## 三、镜头语言——情绪驱动表")[1].split("## 四、身体动作与道具")[0]
    for tbl in _parse_md_tables(sec3):
        for row in tbl[1:]:
            if len(row) >= 5:
                rule_idx += 1
                perf_rules.append({
                    "id": f"craft_rule_{rule_idx:03d}",
                    "domain": "performance_rule",
                    "category": "情绪驱动镜头表",
                    "sub_category": row[0],
                    "title": f"情绪镜头 · {row[0]}",
                    "summary": f"景别：{row[1]} ｜ 节奏：{row[4]}",
                    "prompt_zh": f"{row[1]}，{row[2]}，光源：{row[3]}，节奏：{row[4]}",
                    "prompt_en": "",
                    "negative_prompt": "镜头运动服务单一情绪节点，完成后立即停止，避免无意义晃动",
                    "applicable_modules": ["video-gen", "director-storyboard", "grid-storyboard", "ai-assistant"],
                    "tags": ["镜头语言", "情绪驱动", row[0]],
                    "sort_order": rule_idx,
                    "meta": {"shot_size": row[1], "camera_move": row[2], "lighting": row[3], "rhythm": row[4], "source_file": "SKILL.md"},
                })

    # 3. 负面约束包（4 组场景化约束包）+ 真人感强化核心原则（2 条汇总规则）
    neg_packs = [
        ("人物面部与视线防失真约束", "五官/眼神防穿帮", "面部稳定不变形，五官位置恒定；表情不夸张，不卡通化，保持真人肌肉活动范围；视线方向合理，不出现对眼或视线漂移；嘴型与台词时间对齐"),
        ("手部肢体与服装物理约束", "肢体/布料物理", "手部五指正确，关节弯曲自然；肢体不穿模、不互相穿透；动作符合物理规律，无瞬移或滑步；服装不自我穿透，布料运动服从重力"),
        ("人物身份与光影一致约束", "一致性/光影", "人物身份一致性：发型、面部特征、服装全程不变；皮肤纹理和光影一致，不出现画风突变"),
        ("环境与运镜防抖约束", "背景/运镜稳定", "背景元素稳定，不闪烁不突变；镜头运动平滑，无无意义抖动"),
    ]
    for title, sub, body in neg_packs:
        rule_idx += 1
        perf_rules.append({
            "id": f"craft_rule_{rule_idx:03d}",
            "domain": "performance_rule",
            "category": "结构化负面约束包",
            "sub_category": sub,
            "title": title,
            "summary": "可直接追加至视频/图片生成负面约束或提示词限制区",
            "prompt_zh": body,
            "prompt_en": "",
            "negative_prompt": body,
            "applicable_modules": ["video-gen", "image-gen", "director-storyboard", "grid-storyboard"],
            "tags": ["负面约束", sub],
            "sort_order": rule_idx,
            "meta": {"source_file": "SKILL.md"},
        })

    # 4. Seedance 3 组完整示例（用于增补 prompt_library.json）
    ex_blocks = re.findall(r"## 示例 \d+：([^\n]+).*?\*\*输入\*\*：([^\n]+).*?```\n(.*?)\n```", text, re.S)
    for ex_title, ex_in, ex_body in ex_blocks:
        seedance_examples.append({"title": clean_text(ex_title), "idea": clean_text(ex_in), "prompt": clean_text(ex_body)})

    # 5. Seedance 2.0 万能提示词生成器核心技能方法论（供 new_media_skill）
    clean_skill_body = re.sub(r"^---.*?---\s*", "", text, flags=re.S)
    seedance_skill = {
        "id": "craft_skill_001",
        "domain": "new_media_skill",
        "category": "视频提示词大师",
        "sub_category": "Seedance 2.0",
        "title": "Seedance 2.0 万能提示词生成器（8 步真人感扩写流程）",
        "summary": "将一句话场景/情绪扩展为包含戏剧因果链、三轴控制、通道分离逐帧时间轴、克制运镜与负面约束的完整提示词。",
        "prompt_zh": clean_skill_body.split("# 素材库")[0].strip()[:4500],
        "prompt_en": "",
        "negative_prompt": "避免形容词堆砌；不要为了动而动；每阶段只保留1-2个可见信号",
        "applicable_modules": ["ai-assistant", "video-gen", "director-storyboard"],
        "tags": ["Seedance 2.0", "真人感表演", "提示词工作流"],
        "sort_order": 1,
        "meta": {"source_file": "SKILL.md"},
    }
    return action_atoms, perf_rules, seedance_examples, seedance_skill
