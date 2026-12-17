"""安全文档纯文本提取模块（支持 TXT/MD/CSV/JSON/DOCX/XLSX/PPTX/PDF，绝不返回二进制乱码）。"""

from __future__ import annotations

import re
import shutil
import subprocess
import xml.etree.ElementTree as ET
import zipfile
import zlib
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError

_TEXT_EXTS = {".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".yaml", ".yml", ".log", ".xml", ".html", ".htm", ".srt", ".vtt"}


def _decode_bytes(raw: bytes) -> str:
    for enc in ("utf-8-sig", "utf-8", "gb18030", "latin-1"):
        try:
            return raw.decode(enc)
        except UnicodeDecodeError:
            continue
    return raw.decode("utf-8", errors="replace")


def _clean_text(text: str) -> str:
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    text = re.sub(r"[\x00-\x08\x0b\x0c\x0e-\x1f]", "", text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text.strip()


def _extract_docx(path: Path) -> str:
    with zipfile.ZipFile(path, "r") as zf:
        xml_bytes = zf.read("word/document.xml")
    root = ET.fromstring(xml_bytes)
    lines: list[str] = []
    for p in root.iter():
        if p.tag.endswith("}p"):
            parts = [t.text for t in p.iter() if t.tag.endswith("}t") and t.text]
            if parts:
                lines.append("".join(parts))
    return _clean_text("\n".join(lines))


def _extract_xlsx(path: Path) -> str:
    with zipfile.ZipFile(path, "r") as zf:
        shared: list[str] = []
        if "xl/sharedStrings.xml" in zf.namelist():
            sroot = ET.fromstring(zf.read("xl/sharedStrings.xml"))
            for si in sroot.iter():
                if si.tag.endswith("}si"):
                    shared.append("".join(t.text for t in si.iter() if t.tag.endswith("}t") and t.text))
        sheets = sorted(n for n in zf.namelist() if n.startswith("xl/worksheets/sheet") and n.endswith(".xml"))
        out_lines: list[str] = []
        for idx, sname in enumerate(sheets[:10], start=1):
            out_lines.append(f"--- Sheet {idx} ---")
            root = ET.fromstring(zf.read(sname))
            for row in root.iter():
                if not row.tag.endswith("}row"):
                    continue
                cells: list[str] = []
                for c in row:
                    if not c.tag.endswith("}c"):
                        continue
                    ctype = c.attrib.get("t", "")
                    val = ""
                    for child in c:
                        if child.tag.endswith("}v") and child.text:
                            val = child.text
                        elif child.tag.endswith("}is"):
                            val = "".join(t.text for t in child.iter() if t.tag.endswith("}t") and t.text)
                    if ctype == "s" and val.isdigit() and int(val) < len(shared):
                        val = shared[int(val)]
                    if val != "":
                        cells.append(val)
                if cells:
                    out_lines.append("\t".join(cells))
    return _clean_text("\n".join(out_lines))


def _extract_pptx(path: Path) -> str:
    with zipfile.ZipFile(path, "r") as zf:
        slides = sorted(n for n in zf.namelist() if n.startswith("ppt/slides/slide") and n.endswith(".xml"))
        out: list[str] = []
        for idx, name in enumerate(slides, start=1):
            root = ET.fromstring(zf.read(name))
            texts = [t.text.strip() for t in root.iter() if t.tag.endswith("}t") and t.text and t.text.strip()]
            if texts:
                out.append(f"[第{idx}页] " + " ".join(texts))
    return _clean_text("\n".join(out))


def _extract_pdf_fallback(raw: bytes) -> str:
    """无 pdftotext/pypdf 时的纯标准库 FlateDecode + 文本操作符安全提取兜底。"""
    chunks: list[str] = []
    streams = re.findall(rb"stream\r?\n(.*?)\r?\nendstream", raw, flags=re.S)
    candidates = [raw]
    for st in streams[:200]:
        try:
            candidates.append(zlib.decompress(st))
        except Exception:
            candidates.append(st)
    for blob in candidates:
        for m in re.findall(rb"\(([^()\\]*(?:\\.[^()\\]*)*)\)\s*(?:Tj|'|\"|\])", blob):
            unesc = re.sub(rb"\\([()\\])", rb"\1", m)
            try:
                s = unesc.decode("utf-8")
            except UnicodeDecodeError:
                s = unesc.decode("latin-1", errors="ignore")
            printable = "".join(ch for ch in s if ch.isprintable() or ch in "\n\t")
            if len(printable.strip()) >= 2:
                chunks.append(printable.strip())
    return _clean_text("\n".join(chunks))


def _extract_pdf(path: Path) -> tuple[str, str]:
    pdftotext = shutil.which("pdftotext")
    if pdftotext:
        proc = subprocess.run([pdftotext, "-layout", str(path), "-"], capture_output=True, timeout=30)
        if proc.returncode == 0 and proc.stdout.strip():
            return _clean_text(_decode_bytes(proc.stdout)), "pdftotext"
    try:
        import pypdf  # type: ignore
        reader = pypdf.PdfReader(str(path))
        text = "\n\n".join((p.extract_text() or "") for p in reader.pages)
        if text.strip():
            return _clean_text(text), "pypdf"
    except Exception:
        pass
    return _extract_pdf_fallback(path.read_bytes()), "pdf_stdlib_fallback"


def extract_document_text(input_path: str, max_chars: int = 24000) -> dict[str, Any]:
    """根据扩展名真实解析文档可读纯文本，防止将二进制压缩包/PDF 字节直接送入 LLM。"""
    p = Path(input_path)
    if not p.is_file():
        raise MediaWorkerError(f"文档文件不存在: {input_path}", status_code=404)
    ext = p.suffix.lower()
    extractor = "text"
    try:
        if ext in _TEXT_EXTS:
            text = _clean_text(_decode_bytes(p.read_bytes()))
        elif ext == ".docx":
            text, extractor = _extract_docx(p), "docx_xml"
        elif ext == ".xlsx":
            text, extractor = _extract_xlsx(p), "xlsx_xml"
        elif ext == ".pptx":
            text, extractor = _extract_pptx(p), "pptx_xml"
        elif ext == ".pdf":
            text, extractor = _extract_pdf(p)
        else:
            raw = p.read_bytes()[:256 * 1024]
            if b"\x00" in raw[:4096]:
                raise MediaWorkerError(f"不支持解析二进制文件格式: {ext or 'unknown'}", status_code=400)
            text, extractor = _clean_text(_decode_bytes(raw)), "utf8_sniff"
    except MediaWorkerError:
        raise
    except Exception as exc:
        raise MediaWorkerError(f"解析文档失败 ({ext}): {exc}", status_code=422) from exc

    limit = max(500, min(max_chars, 100000))
    truncated = len(text) > limit
    if truncated:
        text = text[:limit]
    return {
        "input_path": str(p),
        "format": ext.lstrip(".") or "txt",
        "extractor": extractor,
        "char_count": len(text),
        "truncated": truncated,
        "text": text,
    }
