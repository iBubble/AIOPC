# -*- coding: utf-8 -*-
"""电影运镜、影视风格、东方美学、漫剧人物与新媒体技能清洗模块。"""

import csv
import os
import re
import subprocess
import unicodedata
import zipfile
import xml.etree.ElementTree as ET
import openpyxl
import pypdf

from etl_handbook import clean_text

NS = {"w": "http://schemas.openxmlformats.org/wordprocessingml/2006/main"}


def read_doc_via_textutil(path: str) -> str:
    """使用 macOS textutil 解析 .docx/.doc 为纯文本。"""
    out = subprocess.check_output(["textutil", "-convert", "txt", "-stdout", path], stderr=subprocess.DEVNULL)
    for enc in ("utf-8", "gb18030", "latin-1"):
        try:
            return clean_text(out.decode(enc))
        except Exception:
            continue
    return ""


def read_txt_auto(path: str) -> str:
    raw = open(path, "rb").read()
    for enc in ("utf-8-sig", "utf-8", "gb18030", "gbk"):
        try:
            return clean_text(raw.decode(enc))
        except Exception:
            continue
    return clean_text(raw.decode("utf-8", errors="ignore"))


def parse_camera_movements(skill_root: str):
    """解析漫剧运镜50条、即梦影视公式、漫剧16模板及7份AI运镜文档。"""
    items, video_prompts = [], []
    seen = set()
    idx = 0

    def add_cam(cat, sub, title, summary, pzh, pen="", src=""):
        nonlocal idx
        key = clean_text(pzh)[:80]
        if not key or key in seen:
            return
        seen.add(key)
        idx += 1
        items.append({
            "id": f"craft_cam_{idx:03d}",
            "domain": "camera_movement",
            "category": clean_text(cat),
            "sub_category": clean_text(sub),
            "title": clean_text(title),
            "summary": clean_text(summary),
            "prompt_zh": clean_text(pzh),
            "prompt_en": clean_text(pen),
            "negative_prompt": "运镜轨迹平滑，焦点准确锁定主体，无无意义镜头抖动",
            "applicable_modules": ["video-gen", "director-storyboard", "grid-storyboard", "image-gen"],
            "tags": ["运镜", clean_text(cat), clean_text(sub)],
            "sort_order": idx,
            "meta": {"source_file": src},
        })

    # 1. 即梦 4.5 AI 漫剧运镜提示词 50 条.xlsx
    p_50 = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/小说漫剧提示词/即梦 4.5 AI 漫剧运镜提示词 50 条.xlsx")
    wb = openpyxl.load_workbook(p_50, read_only=True, data_only=True)
    for sn in wb.sheetnames:
        cat = re.sub(r"\d+种$", "", sn.strip()).strip()
        for r_idx, row in enumerate(wb[sn].iter_rows(values_only=True)):
            if r_idx == 0 or not row or not row[1]:
                continue
            name, tpl, scene = str(row[1]), str(row[2] or ""), str(row[3] or "")
            add_cam(cat, scene or cat, name, f"适配场景：{scene}" if scene else cat, tpl, "", os.path.basename(p_50))

    # 2. 即梦影视级提示词公式.docx（读取 XML 表格）
    p_fm = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/AI运镜提示词/即梦影视级提示词公式.docx")
    with zipfile.ZipFile(p_fm) as zf:
        tree = ET.fromstring(zf.read("word/document.xml"))
    cur_cat = "影视运镜公式"
    for tbl in tree.findall(".//w:tbl", NS):
        parsed_rows = []
        for tr in tbl.findall("./w:tr", NS):
            cols = [clean_text(" ".join("".join(t.text or "" for t in p.findall(".//w:t", NS)) for p in tc.findall(".//w:p", NS))) for tc in tr.findall("./w:tc", NS)]
            parsed_rows.append(cols)
        if len(parsed_rows) == 1 and len(parsed_rows[0]) == 1:
            cur_cat = parsed_rows[0][0]
            continue
        for row in parsed_rows[1:]:
            if len(row) >= 2 and row[0] and row[1]:
                add_cam(cur_cat, row[0], f"{cur_cat} · {row[0]}", cur_cat, row[1], "", os.path.basename(p_fm))

    # 3. AI漫剧16个运镜提示词模板.docx
    p_16 = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/小说漫剧提示词/AI漫剧16个运镜提示词模板.docx")
    txt16 = read_doc_via_textutil(p_16)
    cur_grp = "漫剧运镜"
    for ln in txt16.splitlines():
        m_grp = re.match(r"^[（(][一二三四五六七八九十]+[）)]\s*(.+)$", ln)
        if m_grp:
            cur_grp = clean_text(m_grp.group(1))
            continue
        m_item = re.match(r"^[•·\-]?\s*([^：:]{2,18})[：:]\s*[「\"](.+)[」\"][。.]?$", ln)
        if m_item:
            add_cam("漫剧运镜模板", cur_grp, f"{m_item.group(1)}（{cur_grp}）", cur_grp, m_item.group(2), "", os.path.basename(p_16))

    # 4. 组合运镜 / 12组电影级组合运镜 / 特效运镜 / 运镜提示词.doc / 十大经典运镜
    ai_dir = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/AI运镜提示词")
    _parse_combo_and_fx_docs(ai_dir, add_cam, video_prompts)
    return items, video_prompts


def _parse_combo_and_fx_docs(ai_dir: str, add_cam, video_prompts: list):
    # 12组电影级组合运镜提示词.docx
    p12 = os.path.join(ai_dir, "12组电影级组合运镜提示词.docx")
    lines12 = [l.strip() for l in read_doc_via_textutil(p12).splitlines() if l.strip()]
    cur_t = ""
    for i, ln in enumerate(lines12):
        if ln.startswith(("•", "·")) and len(ln) < 30:
            cur_t = ln.lstrip("•· \t").strip()
            if i + 1 < len(lines12):
                body = lines12[i + 1]
                suit = lines12[i + 2] if i + 2 < len(lines12) and lines12[i + 2].startswith("适用") else "电影级组合运镜"
                add_cam("电影级组合运镜", suit.replace("适用：", ""), cur_t, suit, body, "", os.path.basename(p12))
                video_prompts.append({"sub_category": "电影级组合运镜", "title": f"电影级运镜 · {cur_t}", "prompt_zh": body, "tags": ["组合运镜", cur_t]})

    # 特效运镜.docx
    pfx = os.path.join(ai_dir, "特效运镜.docx")
    lines_fx = [l.strip() for l in read_doc_via_textutil(pfx).splitlines() if l.strip()]
    for i, ln in enumerate(lines_fx):
        if ln == "提示词" and i > 0 and i + 1 < len(lines_fx):
            title = lines_fx[i - 1]
            body = lines_fx[i + 1]
            add_cam("特效运镜", title, title, "视觉特效与高难度运镜组合", body, "", os.path.basename(pfx))
            video_prompts.append({"sub_category": "特效运镜", "title": f"特效运镜 · {title}", "prompt_zh": body, "tags": ["特效运镜", title]})

    # 组合运镜.docx & 组合运镜2.docx（提取英文 + 中文括号）
    for fn in ("组合运镜.docx", "组合运镜2.docx"):
        lines_c = [l.strip() for l in read_doc_via_textutil(os.path.join(ai_dir, fn)).splitlines() if l.strip()]
        for i, ln in enumerate(lines_c):
            if ln.startswith(("•", "·")):
                head = ln.lstrip("•· \t").strip()
                if len(head) < 20 and i + 2 < len(lines_c):
                    en_txt, zh_txt = lines_c[i + 1], lines_c[i + 2].strip("()（）")
                    add_cam("双语组合运镜", head.rstrip("：:"), head.rstrip("：:"), "电影级中英组合运镜", zh_txt, en_txt, fn)
                elif i + 1 < len(lines_c) and (lines_c[i + 1].startswith("(") or lines_c[i + 1].startswith("（")):
                    zh_txt = lines_c[i + 1].strip("()（）")
                    add_cam("双语组合运镜", "组合运镜", zh_txt[:22], "电影级中英组合运镜", zh_txt, head, fn)

    # 运镜提示词.doc（按 类别 / 标题：提示词 解析，限取前 24 条高辨识度运镜避免穿搭广告词过多）
    p_doc = os.path.join(ai_dir, "运镜提示词.doc")
    lines_d = [l.strip() for l in read_doc_via_textutil(p_doc).splitlines() if l.strip()]
    d_cat = "经典基础运镜"
    cnt_d = 0
    for ln in lines_d:
        if ln.endswith("类") and len(ln) <= 10:
            d_cat = ln
        elif "：" in ln and cnt_d < 24:
            k, v = ln.split("：", 1)
            if 2 <= len(k) <= 12 and len(v) > 8:
                add_cam("实用运镜模板", d_cat, f"{k}（{d_cat}）", d_cat, v, "", "运镜提示词.doc")
                cnt_d += 1

    # 十大经典运镜教程.docx
    p10 = os.path.join(ai_dir, "十大经典运镜教程.docx")
    txt10 = read_doc_via_textutil(p10)
    for m in re.finditer(r"(\d+)\.([^\n]+)\n([^\n]*提示词[:：]\s*([^\n]+))", txt10):
        name = clean_text(m.group(2))
        body = clean_text(m.group(4))
        add_cam("十大经典运镜", name, name, "经典电影级运镜法则", body, "", os.path.basename(p10))


def parse_cinema_styles(skill_root: str):
    """解析 300+电影风格 CSV、分镜画面提示词 XLSX 及即梦 700+ 神级指令。"""
    items = []
    idx = 0
    seen = set()

    def add_style(cat, sub, title, summary, pzh, pen="", src=""):
        nonlocal idx
        k = clean_text(pzh)[:90]
        if not k or k in seen:
            return
        seen.add(k)
        idx += 1
        items.append({
            "id": f"craft_style_{idx:03d}",
            "domain": "cinema_style",
            "category": clean_text(cat),
            "sub_category": clean_text(sub),
            "title": clean_text(title),
            "summary": clean_text(summary),
            "prompt_zh": clean_text(pzh),
            "prompt_en": clean_text(pen),
            "negative_prompt": "画面风格统一，避免光影闪烁与画质降级",
            "applicable_modules": ["image-gen", "video-gen", "grid-storyboard", "director-storyboard"],
            "tags": ["电影风格", clean_text(cat), clean_text(sub)],
            "sort_order": idx,
            "meta": {"source_file": src},
        })

    # 1. 300+电影风格提示词.csv（gb18030 解码，保留全部 300 条）
    p_csv = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/分镜提示词合集/300+电影风格提示词.csv")
    raw_csv = open(p_csv, "rb").read()
    txt_csv = clean_text(raw_csv.decode("gb18030", errors="replace"))
    for r_i, row in enumerate(csv.reader(txt_csv.splitlines())):
        if r_i == 0 or len(row) < 2:
            continue
        cat, body = clean_text(row[0]), clean_text(row[1])
        title = body.split("：")[0].split(":")[0][:26]
        add_style(cat, title, title, cat, body, "", os.path.basename(p_csv))

    # 2. 【先看这个】分镜画面提示词.xlsx（按分类均衡抽样精选 ~90 条）
    p_shot = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/分镜提示词合集/【先看这个】分镜画面提示词.xlsx")
    wb = openpyxl.load_workbook(p_shot, read_only=True, data_only=True)
    cat_quota = {}
    for r_i, row in enumerate(wb.active.iter_rows(values_only=True)):
        if r_i == 0 or not row or not row[0] or not row[1]:
            continue
        cat, body = clean_text(str(row[0])), clean_text(str(row[1]))
        if cat_quota.get(cat, 0) >= 15:
            continue
        cat_quota[cat] = cat_quota.get(cat, 0) + 1
        title = body.split("：")[0].split(":")[0][:24]
        add_style(f"分镜构图 · {cat}", cat, title, f"分镜画面参考（{cat}）", body, "", os.path.basename(p_shot))

    # 3. 即梦100多组（700+个）神级指令合集.xlsx（精选前 25 组组合指令）
    p_700 = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/分镜提示词合集/即梦100多组（700+个）神级指令合集.xlsx")
    wb7 = openpyxl.load_workbook(p_700, read_only=True, data_only=True)
    cnt7 = 0
    for r_i, row in enumerate(wb7.active.iter_rows(values_only=True)):
        if r_i < 2 or not row or len(row) < 7 or cnt7 >= 25:
            continue
        parts = [clean_text(str(c or "")) for c in row[1:8]]
        if not parts[0] or not parts[1]:
            continue
        cnt7 += 1
        full = "，".join(p for p in parts if p)
        add_style("场景光影组合", parts[0], f"{parts[0]} · {parts[1]}", "风格/镜头/光效/环境多维组合词", full, "", os.path.basename(p_700))

    return items


CJK_RADICAL_MAP = str.maketrans({
    "⻆": "角", "⻓": "长", "⻔": "门", "⻘": "青", "⻛": "风",
    "⻜": "飞", "⻦": "鸟", "⻩": "黄", "⻰": "龙",
})


def _join_pdf_lines(txt: str) -> str:
    txt = txt.replace("\x01", " ").replace("\ufeff", "").replace("\ufffd", "")
    txt = txt.translate(CJK_RADICAL_MAP)
    # 将 PDF 中的康熙部首及兼容汉字（U+2E80-U+2FDF / U+F900-U+FAFF）归一化为标准汉字
    txt = "".join(
        unicodedata.normalize("NFKC", ch) if ("\u2e80" <= ch <= "\u2fdf" or "\uf900" <= ch <= "\ufaff") else ch
        for ch in txt
    )
    txt = re.sub(r"[ \t]+", " ", txt)
    lines = [l.strip() for l in txt.splitlines() if l.strip()]
    return "\n".join(lines)


def parse_oriental_pdf(skill_root: str):
    """提取《AIGC东方美学电影级提示词合集.pdf》9组中英成品图及通用国风模板。"""
    p_pdf = os.path.join(skill_root, "AIGC东方美学电影级提示词合集/AIGC东方美学电影级提示词合集.pdf")
    reader = pypdf.PdfReader(p_pdf)
    full = "\n".join(_join_pdf_lines(pg.extract_text() or "") for pg in reader.pages)
    # 拆分 图 1 .. 图 9 以及文末 通用风格模板
    blocks = re.split(r"(?=图\s*\d+\s+)", full)
    t2i_items = []
    for blk in blocks:
        m = re.match(r"^图\s*(\d+)\s+([^\n]+)\n(.*)$", blk, re.S)
        if not m:
            continue
        fig_no, fig_title, body = m.group(1), clean_text(m.group(2)), m.group(3)
        if "通用风格模板" in body:
            body = body.split("通用风格模板")[0]
        zh_m = re.search(r"中文提示词\s*(.*?)\s*English Positive Prompt", body, re.S)
        en_m = re.search(r"English Positive Prompt\s*(.*)$", body, re.S)
        pzh = clean_text((zh_m.group(1) if zh_m else body).replace("\n", ""))
        pen = clean_text((en_m.group(1) if en_m else "").replace("\n", " "))
        pen = re.sub(r"MJ软件实操课程", "", pen).strip()
        if pzh:
            t2i_items.append({
                "title": f"东方美学 · {fig_title}",
                "sub_category": "东方美学电影",
                "aspect_ratio": "16:9",
                "engine": "Z-Image-Turbo",
                "recommended_lora": {"name": "zit-detail-slider", "scale": 0.78},
                "prompt_zh": pzh,
                "prompt_en": pen,
                "tags": ["东方美学", "国风仙侠", "电影级构图"],
            })

    tpl_style = None
    if "通用万能国风仙侠模板" in full:
        tail = full.split("通用万能国风仙侠模板", 1)[1]
        zh_t = re.search(r"中文通用模板[^\n]*\n(.*?)通用英文模板", tail, re.S)
        en_t = re.search(r"通用英文模板\s*(.*)$", tail, re.S)
        tpl_style = {
            "title": "通用万能国风仙侠模板",
            "prompt_zh": clean_text((zh_t.group(1) if zh_t else "").replace("\n", "")),
            "prompt_en": clean_text((en_t.group(1) if en_t else "").replace("\n", " ")),
        }
    return t2i_items, tpl_style


def parse_comic_characters(skill_root: str):
    """提取《15种ai漫剧题材的人物提示词案例.xlsx》全部 15 条角色人设提示词。"""
    p_xl = os.path.join(skill_root, "A53分镜运镜提示词＋AI指令整理/小说漫剧提示词/15种ai漫剧题材的人物提示词案例.xlsx")
    wb = openpyxl.load_workbook(p_xl, read_only=True, data_only=True)
    out = []
    for r_i, row in enumerate(wb.active.iter_rows(values_only=True)):
        if r_i < 2 or not row or not row[0] or not row[2]:
            continue
        genre, role, prompt = clean_text(str(row[0])), clean_text(str(row[1])), clean_text(str(row[2]))
        out.append({
            "title": f"漫剧人设 · {genre}｜{role}",
            "sub_category": "漫剧人物设定",
            "aspect_ratio": "3:4",
            "engine": "Z-Image-Turbo",
            "recommended_lora": {"name": "zit-realism", "scale": 0.75},
            "prompt_zh": prompt,
            "prompt_en": "",
            "tags": ["漫剧人物", genre, role],
        })
    return out


NEW_MEDIA_WHITELIST = [
    ("短剧策划", "短剧脚本", "A53分镜运镜提示词＋AI指令整理/辅助创作提示词/短剧脚本提示词.docx", "短剧分镜脚本定制专家", ["ai-assistant", "director-storyboard", "drama-workshop"]),
    ("视频分析", "拉片分析", "A53分镜运镜提示词＋AI指令整理/辅助创作提示词/视频内容分析指令.docx", "视频内容与结构拉片分析师", ["ai-assistant", "drama-workshop", "video-analysis"]),
    ("视觉美术", "美术设计", "A53分镜运镜提示词＋AI指令整理/辅助创作提示词/影片的美术设计.docx", "影片世界观与视觉美术设计指南", ["ai-assistant", "director-storyboard"]),
    ("剧本方法论", "脚本评估", "A53分镜运镜提示词＋AI指令整理/辅助创作提示词/优秀的脚本是什么样的.docx", "影视/广告脚本质量九维评估标准", ["ai-assistant", "director-storyboard"]),
    ("剧情创作", "织梦编剧", "A53分镜运镜提示词＋AI指令整理/辅助创作提示词/沉浸式剧情织梦师 提示词.docx", "沉浸式剧情织梦师智能体", ["ai-assistant", "director-storyboard"]),
    ("智能体模板", "Seedance", "A53分镜运镜提示词＋AI指令整理/辅助创作提示词/Seedance 2.0智能体模板.txt", "Seedance 2.0 智能体系统模板", ["ai-assistant", "video-gen"]),
    ("分镜格式", "Seedance", "A53分镜运镜提示词＋AI指令整理/分镜提示词合集/seedance2.0分镜提示词模板.txt", "Seedance 2.0 分镜多镜头标准模板", ["ai-assistant", "video-gen", "director-storyboard"]),
    ("角色公式", "人设公式", "A53分镜运镜提示词＋AI指令整理/小说漫剧提示词/AI生成人物角色提示词通用公式表格模板.xlsx", "AI 漫剧人物提示词六层通用公式", ["ai-assistant", "image-gen", "character-lib"]),
    ("短视频运营", "爆款脚本", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/爆款短视频脚本指令.docx", "爆款短视频脚本创作指令", ["ai-assistant", "wechat-kf"]),
    ("短视频运营", "口播文案", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/短视频文案专家.txt", "短视频文案创作专家角色提示词", ["ai-assistant", "wechat-kf", "digital-human"]),
    ("短视频运营", "长文转口播", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/长文章变爆款口播文案指令.docx", "长文章转爆款口播文案改写指令", ["ai-assistant", "digital-human", "smart-clip"]),
    ("小红书运营", "爆款笔记", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/小红书爆款文案.docx", "小红书爆款图文文案指令", ["ai-assistant", "wechat-kf"]),
    ("小红书运营", "爆款拆解", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/小红书爆款文案拆解指令.docx", "小红书爆款笔记逆向拆解指令", ["ai-assistant"]),
    ("小红书运营", "种草文案", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/小红书种草类文案指令.docx", "小红书高转化种草文案指令", ["ai-assistant"]),
    ("文案降AI与合规", "去AI味", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/豆包、kimi 180+去AI味儿指令.docx", "180+ 条去 AI 味儿真人化润色指令", ["ai-assistant", "wechat-kf"]),
    ("文案降AI与合规", "违禁词审查", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/违禁词审查.docx", "新媒体极限词与广告法违禁词审查指令", ["ai-assistant", "wechat-kf"]),
    ("爆款标题与情绪", "情绪文案", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/情绪化爆款文案.docx", "情绪共鸣型爆款文案生成指令", ["ai-assistant", "wechat-kf"]),
    ("爆款标题与情绪", "爆款标题", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/情绪化爆款标题指令.docx", "高点击情绪化爆款标题指令", ["ai-assistant", "wechat-kf"]),
    ("爆款标题与情绪", "文案A/B优化", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/爆款文案优化助手（A、B两版）.docx", "爆款文案 A/B 双版本对比优化助手", ["ai-assistant"]),
    ("账号运营增长", "对标分析", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/对标博主账号分析.docx", "对标博主账号定位与变现拆解指令", ["ai-assistant", "wechat-kf"]),
    ("账号运营增长", "选题词库", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/赛道关键词组合选题指令.docx", "赛道长尾关键词与爆款选题组合指令", ["ai-assistant", "wechat-kf"]),
    ("账号运营增长", "发布时间", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/爆款作品黄金发布时间指令.docx", "爆款作品黄金发布时间与排期策略指令", ["ai-assistant", "wechat-kf"]),
    ("账号运营增长", "评论引导", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/评论区金句引导回复指令.docx", "评论区神回复与互动率拉升引导指令", ["ai-assistant", "wechat-kf"]),
    ("账号运营增长", "个人IP", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/打造个人IP文案指令.docx", "打造强辨识度个人 IP 定位与人设指令", ["ai-assistant"]),
    ("长文与私域转化", "公众号长文", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/通用爆款公众号文章提示词.txt", "通用爆款公众号深度长文创作提示词", ["ai-assistant"]),
    ("长文与私域转化", "公众号仿写", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/爆款公众号仿写专家-进阶版.docx", "爆款公众号文风拆解与进阶仿写指令", ["ai-assistant"]),
    ("长文与私域转化", "情感治愈", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/暖心治愈情感文案刨作助手.docx", "暖心治愈情感故事文案创作助手", ["ai-assistant"]),
    ("长文与私域转化", "朋友圈软广", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/朋友圈软广文案生成指令.docx", "高信任感朋友圈故事软广生成指令", ["ai-assistant", "wechat-kf"]),
    ("长文与私域转化", "品牌Slogan", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/宣传slogan提示词.txt", "高记忆度品牌宣传 Slogan 提炼提示词", ["ai-assistant", "director-storyboard"]),
    ("长文与私域转化", "高转化销讲", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/销售文案提示词.txt", "痛点-方案-证言结构销售文案提示词", ["ai-assistant"]),
    ("视觉修图指令", "一句话改图", "A53分镜运镜提示词＋AI指令整理/【多行业精准提示词合集】资料大全（大模型通用）/豆包AI一句话改图.docx", "自然语言一句话精准改图指令合集", ["ai-assistant", "image-gen"]),
]


def parse_new_media_skills(skill_root: str, seedance_skill: dict):
    """提取 Seedance 方法论及精选新媒体运营/短剧/文案去AI味指令。"""
    items = [seedance_skill]
    idx = 1
    for cat, sub, rel, title, mods in NEW_MEDIA_WHITELIST:
        p = os.path.join(skill_root, rel)
        if not os.path.exists(p):
            continue
        if p.endswith(".txt"):
            body = read_txt_auto(p)
        elif p.endswith(".xlsx"):
            wb = openpyxl.load_workbook(p, read_only=True, data_only=True)
            rows = [" | ".join(clean_text(str(c or "")) for c in r if c is not None) for r in wb.active.iter_rows(values_only=True)]
            body = "\n".join(x for x in rows if x)
        else:
            body = read_doc_via_textutil(p)
        if len(body) > 4500:
            body = body[:4500] + "\n..."
        idx += 1
        first_line = next((l for l in body.splitlines() if len(l.strip()) > 8), title)
        items.append({
            "id": f"craft_skill_{idx:03d}",
            "domain": "new_media_skill",
            "category": cat,
            "sub_category": sub,
            "title": title,
            "summary": first_line[:120],
            "prompt_zh": body,
            "prompt_en": "",
            "negative_prompt": "",
            "applicable_modules": mods,
            "tags": ["新媒体技能", cat, sub],
            "sort_order": idx,
            "meta": {"source_file": os.path.basename(p)},
        })
    return items
