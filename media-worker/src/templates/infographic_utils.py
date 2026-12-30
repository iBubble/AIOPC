"""信息图 4 引擎公共文本提取与数量解析工具（对齐原版 presenter-infographic.cjs）。"""

from __future__ import annotations

import re
from typing import Any

_STOP_WORDS = {
    "这个", "那个", "我们", "他们", "你们", "可以", "一个", "什么", "然后", "就是",
    "自己", "现在", "大家", "这条", "这样", "起来", "已经", "没有", "知道", "需要",
    "来到", "直接", "这里", "所有", "因为", "所以", "如果", "但是", "或者", "非常",
}

_NUM_RE = re.compile(
    r"(?:\d+(?:\.\d+)?(?:[%％万亿千百个种秒分钟年天次倍元条张段项])?|"
    r"[零一二两三四五六七八九十百千万亿]+(?:多)?[种个秒分天年次倍张段项条])"
)
_LEADING_NUM_RE = re.compile(r"^([\d.]+|[零一二两三四五六七八九十百千]+)")


def extract_keywords(text: str, limit: int = 3) -> list[str]:
    """从中文/混排口播语句提取紧凑关键词（用于流程图节点与焦点词）。"""
    clean = re.sub(r"[，。！？、：；,.!?;:()（）【】《》\"'\s]+", " ", str(text or ""))
    tokens: list[str] = []
    seen: set[str] = set()
    for part in clean.split():
        if len(part) >= 2 and part not in _STOP_WORDS:
            if len(part) <= 6:
                if part not in seen:
                    seen.add(part)
                    tokens.append(part)
            else:
                # 对长连续中文分句截取 2~4 字有区分度短语
                for start in range(0, len(part) - 1, 2):
                    frag = part[start : start + 3]
                    if len(frag) >= 2 and frag not in _STOP_WORDS and frag not in seen:
                        seen.add(frag)
                        tokens.append(frag)
                    if len(tokens) >= limit * 2:
                        break
    return tokens[:limit]


def parse_chinese_or_arabic_int(match_str: str | None) -> int:
    """解析口播文本中的阿拉伯或中文数字用于点阵计数（1..400）。"""
    if not match_str:
        return 0
    m = _LEADING_NUM_RE.match(match_str.strip())
    if not m:
        return 0
    val = m.group(1)
    try:
        num_f = float(val)
        n = int(round(num_f))
        return n if 1 <= n <= 400 else 0
    except ValueError:
        pass
    units = {"十": 10, "百": 100, "千": 1000}
    digits = "零一二三四五六七八九"
    total = 0
    cur = 0
    for ch in val:
        if ch in units:
            total += (cur or 1) * units[ch]
            cur = 0
        elif ch == "两":
            cur = 2
        elif ch in digits:
            cur = digits.index(ch)
    n = total + cur
    return n if 1 <= n <= 400 else 0


def parse_numeric_value(match_str: str | None) -> tuple[float | None, str]:
    """解析数值与单位后缀，用于数字滚动动效插值。"""
    if not match_str:
        return None, ""
    m = _LEADING_NUM_RE.match(match_str.strip())
    if not m:
        return None, ""
    raw_num = m.group(1)
    suffix = match_str[len(raw_num) :]
    try:
        return float(raw_num), suffix
    except ValueError:
        cn_val = parse_chinese_or_arabic_int(match_str)
        return (float(cn_val), suffix) if cn_val > 0 else (None, "")


def build_infographic_segments(
    cues: list[dict[str, Any]],
    duration_sec: float,
    title: str,
    points: list[Any] | None = None,
    flow_mode: bool = False,
) -> list[dict[str, Any]]:
    """按字幕时间轴或要点列表规划信息图分段（对齐 presenter-infographic.cjs 6s 分组规则）。"""
    clean_cues: list[dict[str, Any]] = [
        {
            "start": max(0.0, float(c.get("start_sec", 0.0))),
            "end": max(0.0, float(c.get("end_sec", 0.0))),
            "text": str(c.get("text") or "").strip(),
        }
        for c in cues
        if str(c.get("text") or "").strip()
    ]
    if not clean_cues:
        pts = [str(p).strip() for p in (points or []) if str(p).strip()]
        seed = "，".join(pts) if pts else (title or "核心观点拆解")
        clean_cues = [{"start": 0.0, "end": duration_sec, "text": seed}]

    segments: list[dict[str, Any]] = []
    i = 0
    while i < len(clean_cues):
        start = 0.0 if i == 0 else float(clean_cues[i]["start"])
        nxt = i + 1
        while nxt < len(clean_cues) and (float(clean_cues[nxt]["start"]) - start) < 6.0 and (flow_mode or not _NUM_RE.search(str(clean_cues[nxt]["text"]))):
            nxt += 1
        end = float(clean_cues[nxt]["start"]) if nxt < len(clean_cues) else duration_sec
        text = "".join(str(c["text"]) for c in clean_cues[i:nxt])
        words = extract_keywords(text, limit=3)
        if not words and points:
            words = [str(p).strip()[:7] for p in points[:3] if str(p).strip()]
        m_num = _NUM_RE.search(text)
        num_str = m_num.group(0) if m_num else None
        dot_count = parse_chinese_or_arabic_int(num_str)
        roll_val, roll_suffix = parse_numeric_value(num_str)
        nodes = words[:3] if words else [text[:6] or title[:6] or "要点"]
        focus = num_str or (words[0] if words else text[:7] or title[:7] or "重点")
        segments.append(
            {
                "start": start,
                "end": max(start + 0.2, end),
                "text": text,
                "nodes": nodes,
                "focus": focus,
                "dot_count": dot_count,
                "roll_value": roll_val,
                "roll_suffix": roll_suffix,
            }
        )
        i = nxt
    return segments
