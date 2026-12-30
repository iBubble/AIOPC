"""安全文档纯文本提取模块（支持 PDF/DOCX/XLSX/PPTX/TXT/MD/SRT/HTML，含防 Zip Bomb 与 XML 炸弹校验）。"""

from __future__ import annotations

import html
import re
import shutil
import subprocess
import xml.etree.ElementTree as ET
import zipfile
import zlib
from pathlib import Path
from typing import Any

from src.config import MediaWorkerError

_TEXT_EXTS = {
    ".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".yaml", ".yml", ".log", ".xml", ".html", ".htm", ".srt", ".vtt",
}
_MAX_ARCHIVE_BYTES = 64 * 1024 * 1024
_MAX_ZIP_ENTRIES = 2000
_MAX_UNCOMPRESSED_TOTAL = 64 * 1024 * 1024
_MAX_MEMBER_BYTES = 16 * 1024 * 1024
_MAX_COMPRESSION_RATIO = 100.0
_MAX_PDF_BYTES = 64 * 1024 * 1024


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


def _safe_open_zip(path: Path) -> zipfile.ZipFile:
    """打开 Office ZIP 并执行压缩炸弹（条目数、解压总大小、单文件压缩比与路径穿越）前置校验。"""
    if path.stat().st_size > _MAX_ARCHIVE_BYTES:
        raise MediaWorkerError("文档压缩包体积超过 64MB 安全上限", status_code=413, error_code="DOC_TOO_LARGE")
    try:
        zf = zipfile.ZipFile(path, "r")
    except zipfile.BadZipFile as exc:
        raise MediaWorkerError(f"损坏或非法的 Office ZIP 文档: {exc}", status_code=422, error_code="INVALID_ZIP") from exc

    infos = zf.infolist()
    if len(infos) > _MAX_ZIP_ENTRIES:
        zf.close()
        raise MediaWorkerError("文档内 ZIP 条目数异常过多（疑似 Zip Bomb）", status_code=400, error_code="ZIP_BOMB_DETECTED")

    declared_total = 0
    for info in infos:
        name = info.filename.replace("\\", "/")
        if name.startswith("/") or ".." in name.split("/"):
            zf.close()
            raise MediaWorkerError(f"文档内存在非法路径条目: {info.filename}", status_code=400, error_code="ZIP_PATH_TRAVERSAL")
        declared_total += info.file_size
        if info.file_size > _MAX_MEMBER_BYTES or declared_total > _MAX_UNCOMPRESSED_TOTAL:
            zf.close()
            raise MediaWorkerError("文档解压后体积超限（疑似 Zip Bomb）", status_code=400, error_code="ZIP_BOMB_DETECTED")
        if info.compress_size > 0 and info.file_size > 1024 * 1024:
            if (info.file_size / float(info.compress_size)) > _MAX_COMPRESSION_RATIO:
                zf.close()
                raise MediaWorkerError("文档压缩比异常过高（疑似 Zip Bomb）", status_code=400, error_code="ZIP_BOMB_DETECTED")
    return zf


def _safe_read_zip_member(zf: zipfile.ZipFile, member: str, max_bytes: int = _MAX_MEMBER_BYTES) -> bytes:
    """流式限流读取 ZIP 成员，防止伪造头部 file_size 的解压炸弹。"""
    chunks: list[bytes] = []
    total = 0
    with zf.open(member, "r") as fp:
        while True:
            chunk = fp.read(65536)
            if not chunk:
                break
            total += len(chunk)
            if total > max_bytes:
                raise MediaWorkerError("文档单 XML 条目实际解压体积超限（疑似 Zip Bomb）", status_code=400, error_code="ZIP_BOMB_DETECTED")
            chunks.append(chunk)
    return b"".join(chunks)


def _safe_parse_xml(raw_xml: bytes) -> ET.Element:
    """拦截 DOCTYPE/ENTITY 实体扩展炸弹并解析 XML。"""
    head = raw_xml[:4096].upper()
    if b"<!DOCTYPE" in head or b"<!ENTITY" in head:
        raise MediaWorkerError("检测到不安全的 XML 实体声明，已拒绝解析", status_code=400, error_code="UNSAFE_XML")
    return ET.fromstring(raw_xml)


def _extract_docx(path: Path) -> str:
    with _safe_open_zip(path) as zf:
        names = set(zf.namelist())
        if "word/document.xml" not in names:
            raise MediaWorkerError("DOCX 缺少 word/document.xml", status_code=422)
        targets = ["word/document.xml"] + sorted(
            n for n in names if re.match(r"^word/(header|footer)\d*\.xml$", n)
        )[:10]
        lines: list[str] = []
        for tgt in targets:
            root = _safe_parse_xml(_safe_read_zip_member(zf, tgt))
            for p in root.iter():
                if p.tag.endswith("}p"):
                    parts = [t.text for t in p.iter() if t.tag.endswith("}t") and t.text]
                    if parts:
                        lines.append("".join(parts))
    return _clean_text("\n".join(lines))


def _extract_xlsx(path: Path) -> str:
    with _safe_open_zip(path) as zf:
        names = set(zf.namelist())
        shared: list[str] = []
        if "xl/sharedStrings.xml" in names:
            sroot = _safe_parse_xml(_safe_read_zip_member(zf, "xl/sharedStrings.xml"))
            for si in sroot.iter():
                if si.tag.endswith("}si"):
                    shared.append("".join(t.text for t in si.iter() if t.tag.endswith("}t") and t.text))
        sheets = sorted(
            (n for n in names if n.startswith("xl/worksheets/sheet") and n.endswith(".xml")),
            key=lambda s: int(m.group(1)) if (m := re.search(r"(\d+)\.xml$", s)) else 0,
        )
        out_lines: list[str] = []
        for idx, sname in enumerate(sheets[:20], start=1):
            out_lines.append(f"--- Sheet {idx} ---")
            root = _safe_parse_xml(_safe_read_zip_member(zf, sname))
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
    with _safe_open_zip(path) as zf:
        slides = sorted(
            (n for n in zf.namelist() if re.match(r"^ppt/slides/slide\d+\.xml$", n)),
            key=lambda s: int(m.group(1)) if (m := re.search(r"(\d+)\.xml$", s)) else 0,
        )
        out: list[str] = []
        for idx, name in enumerate(slides[:200], start=1):
            root = _safe_parse_xml(_safe_read_zip_member(zf, name))
            texts = [t.text.strip() for t in root.iter() if t.tag.endswith("}t") and t.text and t.text.strip()]
            if texts:
                out.append(f"[第{idx}页] " + " ".join(texts))
    return _clean_text("\n".join(out))


def _extract_html_text(raw_text: str) -> str:
    cleaned = re.sub(r"(?is)<(script|style)[^>]*>.*?</\1>", " ", raw_text)
    cleaned = re.sub(r"(?i)<(br|p|div|li|tr|h[1-6])[^>]*>", "\n", cleaned)
    cleaned = re.sub(r"<[^>]+>", " ", cleaned)
    return _clean_text(html.unescape(cleaned))


def _extract_srt_vtt(raw_text: str) -> str:
    out_lines: list[str] = []
    for line in raw_text.splitlines():
        s = line.strip()
        if not s or s.upper() == "WEBVTT" or s.isdigit():
            continue
        if re.match(r"^\d{1,2}:\d{2}:\d{2}[,.]\d{3}\s*-->\s*\d{1,2}:\d{2}:\d{2}[,.]\d{3}", s):
            continue
        if re.match(r"^\d{2}:\d{2}\.\d{3}\s*-->\s*\d{2}:\d{2}\.\d{3}", s):
            continue
        s = re.sub(r"<[^>]+>", "", s).strip()
        if s:
            out_lines.append(s)
    return _clean_text("\n".join(out_lines))


def _extract_pdf_fallback(raw: bytes) -> str:
    """无 pdftotext/pypdf 时的纯标准库限流 FlateDecode + 文本操作符安全提取兜底。"""
    chunks: list[str] = []
    streams = re.findall(rb"stream\r?\n(.*?)\r?\nendstream", raw, flags=re.S)
    candidates = [raw[: 2 * 1024 * 1024]]
    total_decomp = 0
    for st in streams[:200]:
        if total_decomp >= 16 * 1024 * 1024:
            break
        try:
            decomp = zlib.decompressobj().decompress(st, 2 * 1024 * 1024)
            total_decomp += len(decomp)
            candidates.append(decomp)
        except Exception:
            if len(st) <= 512 * 1024:
                candidates.append(st)
    for blob in candidates:
        for m in re.findall(rb"\(([^()\\]*(?:\\.[^()\\]*)*)\)\s*(?:Tj|'|\"|\])", blob):
            unesc = re.sub(rb"\\([()\\])", rb"\1", m)
            if unesc.startswith(b"\xfe\xff"):
                s = unesc[2:].decode("utf-16-be", errors="ignore")
            else:
                try:
                    s = unesc.decode("utf-8")
                except UnicodeDecodeError:
                    s = unesc.decode("latin-1", errors="ignore")
            printable = "".join(ch for ch in s if ch.isprintable() or ch in "\n\t")
            if len(printable.strip()) >= 2:
                chunks.append(printable.strip())
    return _clean_text("\n".join(chunks))


def _extract_pdf(path: Path) -> tuple[str, str]:
    if path.stat().st_size > _MAX_PDF_BYTES:
        raise MediaWorkerError("PDF 文件体积超过 64MB 安全上限", status_code=413, error_code="DOC_TOO_LARGE")
    pdftotext = shutil.which("pdftotext")
    if pdftotext:
        proc = subprocess.run([pdftotext, "-layout", str(path), "-"], capture_output=True, timeout=30)
        if proc.returncode == 0 and proc.stdout.strip():
            return _clean_text(_decode_bytes(proc.stdout)), "pdftotext"
    try:
        import pypdf  # type: ignore

        reader = pypdf.PdfReader(str(path))
        text = "\n\n".join((p.extract_text() or "") for p in reader.pages[:500])
        if text.strip():
            return _clean_text(text), "pypdf"
    except Exception:
        pass
    return _extract_pdf_fallback(path.read_bytes()), "pdf_stdlib_fallback"


def extract_document_text(input_path: str, max_chars: int = 24000) -> dict[str, Any]:
    """根据扩展名安全提取可读纯文本，防止 Zip Bomb 与二进制字节污染 LLM 上下文。"""
    p = Path(input_path)
    if not p.is_file():
        raise MediaWorkerError(f"文档文件不存在: {input_path}", status_code=404)
    ext = p.suffix.lower()
    extractor = "text"
    try:
        if ext in {".html", ".htm"}:
            text, extractor = _extract_html_text(_decode_bytes(p.read_bytes()[: 4 * 1024 * 1024])), "html_text"
        elif ext in {".srt", ".vtt"}:
            text, extractor = _extract_srt_vtt(_decode_bytes(p.read_bytes()[: 4 * 1024 * 1024])), "subtitle_text"
        elif ext in _TEXT_EXTS:
            text = _clean_text(_decode_bytes(p.read_bytes()[: 8 * 1024 * 1024]))
        elif ext == ".docx":
            text, extractor = _extract_docx(p), "docx_xml"
        elif ext == ".xlsx":
            text, extractor = _extract_xlsx(p), "xlsx_xml"
        elif ext == ".pptx":
            text, extractor = _extract_pptx(p), "pptx_xml"
        elif ext == ".pdf":
            text, extractor = _extract_pdf(p)
        else:
            raw = p.read_bytes()[: 256 * 1024]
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
