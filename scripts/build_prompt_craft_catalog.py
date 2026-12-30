# -*- coding: utf-8 -*-
"""从 docs/SKILL 清洗构建结构化技法库并增量扩充大师提示词库与导演策略库。"""

from collections import Counter
from datetime import datetime, timezone
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from etl_handbook import parse_handbook_docx, parse_skill_md
from etl_media_packs import (
    parse_camera_movements,
    parse_cinema_styles,
    parse_comic_characters,
    parse_new_media_skills,
    parse_oriental_pdf,
)

SKILL_DIR = os.path.join(ROOT, "docs", "SKILL")
CATALOG_DIR = os.path.join(ROOT, "assets", "catalog")

DOMAIN_META = {
    "emotion_arc": {"label": "动态情绪弧线", "desc": "32 组逐秒微表情变化时间轴与编辑表演洞察"},
    "expression": {"label": "喜怒哀乐表情词典", "desc": "101 条中英对照微表情精准控词与肌肉描述"},
    "action_closeup": {"label": "动作特写与双人互动", "desc": "12 组高张力场景动作特写及手部/姿态原子库"},
    "camera_movement": {"label": "电影运镜与漫剧镜头", "desc": "经典推拉摇移、特效组合运镜及漫剧50条镜头模板"},
    "cinema_style": {"label": "影视风格与分镜构图", "desc": "300 电影级影调质感、光影及分镜构图画面词"},
    "performance_rule": {"label": "FACS 肌肉与表演铁律", "desc": "FACS 面部动作编码、情绪驱动镜头与防穿帮负面约束"},
    "new_media_skill": {"label": "新媒体与短剧智能体技能", "desc": "爆款脚本、去 AI 味、违禁词审查与 Seedance 工作流"},
}


def update_prompt_library(oriental_t2i, comic_t2i, seedance_examples, cam_video_prompts, emotion_arcs):
    pl_path = os.path.join(CATALOG_DIR, "prompt_library.json")
    with open(pl_path, "r", encoding="utf-8") as f:
        pl = json.load(f)

    cats = pl.get("categories", {})
    # 幂等过滤掉此前扩展写入的 *_ext_* 条目，确保可安全复跑
    for mod in list(cats.keys()):
        cats[mod] = [x for x in cats[mod] if not str(x.get("id", "")).startswith(("t2i_ext_", "vid_ext_"))]

    t2i_ext_idx = 0
    for it in oriental_t2i + comic_t2i:
        t2i_ext_idx += 1
        cats.setdefault("t2i", []).append({
            "id": f"t2i_ext_{t2i_ext_idx:03d}",
            "modality": "t2i",
            "engine": it["engine"],
            "sub_category": it["sub_category"],
            "title": it["title"],
            "aspect_ratio": it["aspect_ratio"],
            "recommended_lora": it["recommended_lora"],
            "inference_params": {"num_inference_steps": 9, "guidance_scale": 0.0, "size": "1344x768" if it["aspect_ratio"] == "16:9" else "896x1152"},
            "prompt_zh": it["prompt_zh"],
            "prompt_en": it["prompt_en"],
            "tags": it["tags"],
        })

    vid_ext = []
    for ex in seedance_examples:
        vid_ext.append({"sub_category": "微表情表演", "title": f"微表情表演 · {ex['title']}", "prompt_zh": ex["prompt"], "tags": ["Seedance", "微表情", "真人感"]})
    # 从 32 组情绪弧线各章挑取代表性前 12 组作为可一键复用的视频大师提示词
    picked_cats = set()
    for arc in emotion_arcs:
        if len(vid_ext) >= 15:
            break
        if arc["category"] not in picked_cats or len(vid_ext) < 12:
            picked_cats.add(arc["category"])
            vid_ext.append({
                "sub_category": "微表情表演",
                "title": f"情绪弧线 · {arc['sub_category']}",
                "prompt_zh": arc["prompt_zh"],
                "tags": ["情绪弧线", arc["category"]],
            })
    vid_ext.extend(cam_video_prompts[:16])

    for idx, v in enumerate(vid_ext, 1):
        cats.setdefault("video", []).append({
            "id": f"vid_ext_{idx:03d}",
            "modality": "video",
            "engine": "MiniMax-H3",
            "sub_category": v["sub_category"],
            "title": v["title"],
            "aspect_ratio": "16:9",
            "prompt_zh": v["prompt_zh"],
            "prompt_en": "",
            "tags": v["tags"],
        })

    all_items = []
    mod_dist, sub_dist = {}, {}
    for mod, arr in cats.items():
        mod_dist[mod] = len(arr)
        sub_c = Counter(str(x.get("sub_category") or x.get("category") or "通用") for x in arr)
        sub_dist[mod] = dict(sub_c)
        all_items.extend(arr)

    pl["categories"] = cats
    pl["items"] = all_items
    pl["summary"] = {
        "total_prompts": len(all_items),
        "modality_distribution": mod_dist,
        "sub_categories_by_modality": sub_dist,
    }
    with open(pl_path, "w", encoding="utf-8") as f:
        json.dump(pl, f, ensure_ascii=False, indent=2)
    return len(all_items), mod_dist


def update_director_library():
    dl_path = os.path.join(CATALOG_DIR, "director_library_v2.json")
    with open(dl_path, "r", encoding="utf-8") as f:
        dl = json.load(f)
    new_profiles = [
        {
            "id": "micro-expression-drama",
            "title": "真人感微表情表演（FACS 三轴控制）",
            "category": "表演驱动",
            "summary": "以人物内在压力、外在幅度与自我控制三轴驱动，通过肌肉微动作与呼吸节拍呈现克制而真实的戏剧张力。",
            "beatStrategy": "明确触发事件 → 建立掩饰/保护策略 → 身体先行反应 → 1-2 个 FACS 微表情泄漏 → 情绪顶点与克制余韵。",
            "shotLanguage": "优先正面或 3/4 超近景与特写，禁止用抽象形容词堆砌，每阶段仅保留 1-2 个眼、眉、唇、吞咽或手部微信号。",
            "cameraLanguage": "极度克制机位，在呼吸停顿或喉结吞咽节点缓慢推近；情绪确认或麻木抽离时使用固定长停留。",
            "soundEdit": "环境音具体化（如雨点敲伞而非泛泛雨声），叠加呼吸、吞咽、布料摩擦等微观表演音，关键转折前留白静音。",
            "claimPolicy": "严禁夸张卡通式五官变形与空洞旁白说教，情绪必须通过可见动作与微表情因果证明。",
            "sourceIds": ["minimax-h3-skill-official"],
        },
        {
            "id": "cinema-camera-choreography",
            "title": "电影级运镜与漫剧叙事调度",
            "category": "镜头驱动",
            "summary": "按景别递进、轴线连续与情绪驱动运镜法则编排镜头序列，适配真人电影感与漫剧高燃分镜。",
            "beatStrategy": "远景/全景建立空间关系 → 中景追踪冲突升级 → 推/拉/环绕/荷兰角或主观 POV 揭示关键动机 → 稳定英雄帧收尾。",
            "shotLanguage": "严格区分全景定镜、中景半身、道具特写、过肩对话与高空俯瞰；相邻镜头确保视点与方向轴线可读。",
            "cameraLanguage": "写明景别、焦距感、推拉摇移方向与速度，单镜只执行单一清晰运镜，杜绝不相容运镜叠加与无动机抖动。",
            "soundEdit": "以关键动作声（落杯、拔剑、脚步停顿、转场音效）做声画同步与跨镜声桥。",
            "claimPolicy": "禁止复刻未授权影视原片独有桥段，保持角色发型、服饰、手部结构与空间逻辑稳定。",
            "sourceIds": ["minimax-h3-skill-official", "runway-gen4-video-prompting"],
        },
    ]
    existing_ids = {p.get("id") for p in dl.get("adProfiles", [])}
    for np in new_profiles:
        if np["id"] not in existing_ids:
            dl["adProfiles"].append(np)
    dl.setdefault("counts", {})["adProfiles"] = len(dl["adProfiles"])
    with open(dl_path, "w", encoding="utf-8") as f:
        json.dump(dl, f, ensure_ascii=False, indent=2)
    return len(dl["adProfiles"])


def main():
    arcs, exprs, acts = parse_handbook_docx(os.path.join(SKILL_DIR, "AI角色表情动作与镜头表演提示词手册_最终整合版.docx"))
    act_atoms, perf_rules, seedance_exs, seedance_skill = parse_skill_md(os.path.join(SKILL_DIR, "SKILL.md"))
    cams, cam_vids = parse_camera_movements(SKILL_DIR)
    styles = parse_cinema_styles(SKILL_DIR)
    oriental_t2i, oriental_tpl = parse_oriental_pdf(SKILL_DIR)
    comic_t2i = parse_comic_characters(SKILL_DIR)
    skills = parse_new_media_skills(SKILL_DIR, seedance_skill)

    if oriental_tpl and oriental_tpl.get("prompt_zh"):
        styles.append({
            "id": f"craft_style_{len(styles) + 1:03d}",
            "domain": "cinema_style",
            "category": "东方美学模板",
            "sub_category": "国风仙侠通用公式",
            "title": oriental_tpl["title"],
            "summary": "可自由替换云海天宫 / 荒漠秘境 / 回廊书院场景的中英通用国风仙侠大片公式",
            "prompt_zh": oriental_tpl["prompt_zh"],
            "prompt_en": oriental_tpl["prompt_en"],
            "negative_prompt": "现代服饰元素穿帮，现代建筑乱入，低画质噪点",
            "applicable_modules": ["image-gen", "video-gen", "grid-storyboard"],
            "tags": ["东方美学", "国风仙侠", "万能模板"],
            "sort_order": len(styles) + 1,
            "meta": {"source_file": "AIGC东方美学电影级提示词合集.pdf"},
        })

    all_craft = arcs + exprs + acts + act_atoms + cams + styles + perf_rules + skills
    domain_counts = dict(Counter(x["domain"] for x in all_craft))
    cat_by_domain = {}
    for x in all_craft:
        d = x["domain"]
        cat_by_domain.setdefault(d, Counter())[x["category"]] += 1

    craft_doc = {
        "schema_version": "1.0.0",
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "summary": {
            "total": len(all_craft),
            "domain_counts": domain_counts,
            "categories_by_domain": {k: dict(v) for k, v in cat_by_domain.items()},
        },
        "domains": DOMAIN_META,
        "items": all_craft,
    }
    craft_path = os.path.join(CATALOG_DIR, "prompt_craft_library.json")
    with open(craft_path, "w", encoding="utf-8") as f:
        json.dump(craft_doc, f, ensure_ascii=False, indent=2)

    pl_total, pl_dist = update_prompt_library(oriental_t2i, comic_t2i, seedance_exs, cam_vids, arcs)
    ad_cnt = update_director_library()

    print(f"[ETL DONE] prompt_craft_library.json total={len(all_craft)} domains={domain_counts}")
    print(f"[ETL DONE] prompt_library.json total={pl_total} dist={pl_dist}")
    print(f"[ETL DONE] director_library_v2.json adProfiles={ad_cnt}")


if __name__ == "__main__":
    main()
