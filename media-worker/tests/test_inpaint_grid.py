"""纯 CPU 宫格高级拆格与局部重绘遮罩（inpaint-prepare / inpaint-composite）实测套件。"""

from __future__ import annotations

from pathlib import Path
from typing import Any

import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image, ImageDraw


def _make_trim_grid_png(out_path: Path, cell_w: int = 300, cell_h: int = 200, cols: int = 3, rows: int = 3) -> Path:
    """生成带上下多层彩色说明条带的 3x3 宫格测试图，用于校验 0~30% 裁边尺寸与像素精度。"""
    canvas = Image.new("RGB", (cell_w * cols, cell_h * rows), (0, 0, 0))
    arr = np.array(canvas, dtype=np.uint8)
    for r in range(rows):
        for c in range(cols):
            x0, y0 = c * cell_w, r * cell_h
            # 0~10%: 洋红顶部标题条; 10~30%: 琥珀顶部说明区; 30~70%: 蓝色核心画面; 70~90%: 绿松底部说明区; 90~100%: 紫红底条
            b1 = int(round(cell_h * 0.10))
            b2 = int(round(cell_h * 0.30))
            b3 = int(round(cell_h * 0.70))
            b4 = int(round(cell_h * 0.90))
            arr[y0 : y0 + b1, x0 : x0 + cell_w] = (230, 30, 170)
            arr[y0 + b1 : y0 + b2, x0 : x0 + cell_w] = (240, 175, 20)
            arr[y0 + b2 : y0 + b3, x0 : x0 + cell_w] = (35 + r * 15, 115 + c * 15, 195)
            arr[y0 + b3 : y0 + b4, x0 : x0 + cell_w] = (20, 190, 125)
            arr[y0 + b4 : y0 + cell_h, x0 : x0 + cell_w] = (175, 25, 225)
    Image.fromarray(arr, mode="RGB").save(out_path, format="PNG")
    return out_path


def _make_badge_grid_png(out_path: Path, cell_w: int = 300, cell_h: int = 200, cols: int = 3, rows: int = 3) -> tuple[Path, list[tuple[int, int, int]]]:
    """生成带左上角白色圆形镜号与中央高对比主体块的 3x3 宫格图，并返回每格背景基准 RGB。"""
    canvas = Image.new("RGB", (cell_w * cols, cell_h * rows), (0, 0, 0))
    draw = ImageDraw.Draw(canvas)
    bg_colors: list[tuple[int, int, int]] = []
    for r in range(rows):
        for c in range(cols):
            idx = r * cols + c
            bg = (45 + idx * 10, 100 + idx * 6, 165 - idx * 7)
            bg_colors.append(bg)
            x0, y0 = c * cell_w, r * cell_h
            draw.rectangle((x0, y0, x0 + cell_w - 1, y0 + cell_h - 1), fill=bg)
            # 主体细节块（位于 [x>=75, y>=55]，含纯白高光块检验擦除不越界）
            draw.rectangle((x0 + 75, y0 + 55, x0 + 235, y0 + 165), fill=(215, 75, 45))
            draw.rectangle((x0 + 110, y0 + 80, x0 + 160, y0 + 125), fill=(252, 252, 252))
            # 左上角圆形镜号（直径 ~20px，白圆内含深色编号横杠）
            draw.ellipse((x0 + 8, y0 + 8, x0 + 28, y0 + 28), fill=(254, 254, 254))
            draw.rectangle((x0 + 15, y0 + 13, x0 + 21, y0 + 23), fill=(20, 20, 20))
    canvas.save(out_path, format="PNG")
    return out_path, bg_colors


def _make_inpaint_bundle(root: Path, width: int = 320, height: int = 240) -> dict[str, Any]:
    """生成带纹理原图、居中矩形 PNG Alpha 遮罩及多类重绘对比图（正常/偷懒/仅框外变化/边界阈值）。"""
    yy, xx = np.mgrid[0:height, 0:width]
    orig = np.stack(
        [
            ((xx * 3 + yy) % 180 + 30).astype(np.uint8),
            ((yy * 2 + 40) % 170 + 35).astype(np.uint8),
            (((xx ^ yy) * 2) % 160 + 40).astype(np.uint8),
        ],
        axis=2,
    )
    # 保证全图有足够余量执行 +2 / +3 / +6 无溢出整数偏移测试
    orig = np.clip(orig, 20, 170).astype(np.uint8)
    orig_path = root / "orig.png"
    Image.fromarray(orig, mode="RGB").save(orig_path, format="PNG")

    x0, y0, x1, y1 = 96, 72, 224, 168
    alpha = np.zeros((height, width), dtype=np.uint8)
    alpha[y0:y1, x0:x1] = 255
    mask_rgba = np.zeros((height, width, 4), dtype=np.uint8)
    mask_rgba[:, :, :3] = 255
    mask_rgba[:, :, 3] = alpha
    mask_path = root / "mask.png"
    Image.fromarray(mask_rgba, mode="RGBA").save(mask_path, format="PNG")

    # 正常重绘输出：框内替换为高对比暖橙色，框外故意大幅篡改以检验遮罩外 100% 原始无损
    edited_valid = np.clip(orig.astype(np.int32) + 75, 0, 255).astype(np.uint8)
    edited_valid[y0:y1, x0:x1] = np.array([245, 115, 35], dtype=np.uint8)
    edited_valid_path = root / "edited_valid.png"
    Image.fromarray(edited_valid, mode="RGB").save(edited_valid_path, format="PNG")

    # 仅框外大幅变动、框内 0 变化的偷懒图
    edited_outer_only = np.clip(orig.astype(np.int32) + 80, 0, 255).astype(np.uint8)
    edited_outer_only[y0:y1, x0:x1] = orig[y0:y1, x0:x1]
    edited_outer_only_path = root / "edited_outer_only.png"
    Image.fromarray(edited_outer_only, mode="RGB").save(edited_outer_only_path, format="PNG")

    return {
        "orig": orig,
        "alpha": alpha,
        "box": (x0, y0, x1, y1),
        "orig_path": orig_path,
        "mask_path": mask_path,
        "edited_valid_path": edited_valid_path,
        "edited_outer_only_path": edited_outer_only_path,
    }


def test_grid_split_trim_percent_precision(client: TestClient, auth_headers: dict[str, str], tmp_path: Path) -> None:
    """校验宫格 0~30% 上下裁边、非对称裁边、兼容 /frames 路由与超界参数校验精度。"""
    grid_path = _make_trim_grid_png(tmp_path / "trim_grid.png")

    for trim, exp_h in ((0.0, 200), (0.10, 160), (0.30, 80)):
        out_dir = tmp_path / f"trim_{int(trim * 100)}"
        resp = client.post(
            "/internal/v1/media/grid-split",
            headers=auth_headers,
            json={"input_path": str(grid_path), "output_dir": str(out_dir), "grid_count": 9, "trim_percent": trim},
        )
        assert resp.status_code == 200, resp.text
        data = resp.json()
        assert data["count"] == 9 and data["trim_percent"] == pytest.approx(trim, abs=1e-4)
        for frame in data["frames"]:
            assert frame["width"] == 300 and frame["height"] == exp_h
            with Image.open(frame["path"]) as im:
                arr = np.array(im.convert("RGB"))
                assert arr.shape == (exp_h, 300, 3)
                if trim >= 0.10:
                    # 0~10% 洋红与 90~100% 紫红说明条带应被完整裁除
                    assert not np.any((arr[:, :, 0] > 210) & (arr[:, :, 1] < 50) & (arr[:, :, 2] > 150))
                if trim == 0.30:
                    # 30% 裁边后仅剩纯蓝核心画面（B >= 190）
                    assert int(arr[:, :, 2].min()) >= 190


def test_grid_split_asymmetric_trim_and_validation(client: TestClient, auth_headers: dict[str, str], tmp_path: Path) -> None:
    """校验非对称上下裁边、/frames 兼容路由与 trim_percent > 0.30 参数拦截。"""
    grid_path = _make_trim_grid_png(tmp_path / "asym_grid.png")

    r_asym = client.post(
        "/internal/v1/frames",
        headers=auth_headers,
        json={
            "input_path": str(grid_path),
            "output_dir": str(tmp_path / "asym_cells"),
            "mode": "grid_split",
            "grid_count": 9,
            "trim_top_percent": 0.10,
            "trim_bottom_percent": 0.30,
        },
    )
    assert r_asym.status_code == 200, r_asym.text
    d_asym = r_asym.json()
    assert d_asym["trim_top_percent"] == pytest.approx(0.10, abs=1e-4)
    assert d_asym["trim_bottom_percent"] == pytest.approx(0.30, abs=1e-4)
    assert d_asym["frames"][0]["width"] == 300 and d_asym["frames"][0]["height"] == 120
    with Image.open(d_asym["frames"][0]["path"]) as im0:
        arr0 = np.array(im0.convert("RGB"))
        # 顶行应为 10~30% 琥珀色 (240, 175, 20)，底行应为 30~70% 蓝色 (35, 115, 195)
        assert arr0[0, 150].tolist() == [240, 175, 20]
        assert arr0[-1, 150].tolist() == [35, 115, 195]

    r_bad = client.post(
        "/internal/v1/media/grid-split",
        headers=auth_headers,
        json={"input_path": str(grid_path), "output_dir": str(tmp_path / "bad_trim"), "trim_percent": 0.31},
    )
    assert r_bad.status_code == 422


def test_grid_split_remove_corner_badge_bounded(
    client: TestClient, auth_headers: dict[str, str], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验左上角圆镜号平滑抹除（含纯 NumPy 降级）有效清除镜号且不越界破坏画面主体。"""
    grid_path, bg_colors = _make_badge_grid_png(tmp_path / "badge_grid.png")

    r_raw = client.post(
        "/internal/v1/media/grid-split",
        headers=auth_headers,
        json={"input_path": str(grid_path), "output_dir": str(tmp_path / "raw"), "remove_corner_badge": False},
    )
    assert r_raw.status_code == 200 and r_raw.json()["badges_removed_count"] == 0

    for label, force_numpy in (("opencv", False), ("numpy_fallback", True)):
        if force_numpy:
            monkeypatch.setattr("src.image_inpaint_ops.cv2", None)
        r_clean = client.post(
            "/internal/v1/media/grid-split",
            headers=auth_headers,
            json={"input_path": str(grid_path), "output_dir": str(tmp_path / f"clean_{label}"), "remove_corner_badge": True},
        )
        assert r_clean.status_code == 200, r_clean.text
        dc = r_clean.json()
        assert dc["remove_corner_badge"] is True and dc["badges_removed_count"] == 9
        for idx, frame in enumerate(dc["frames"]):
            assert frame["badge_removed"] is True
            with Image.open(r_raw.json()["frames"][idx]["path"]) as im_raw, Image.open(frame["path"]) as im_clean:
                raw_arr = np.array(im_raw.convert("RGB"))
                clean_arr = np.array(im_clean.convert("RGB"))
                # 圆镜号中心区域 [10:26, 10:26] 应平滑趋近周边背景色，无残余纯白像素
                badge_patch = clean_arr[10:26, 10:26].astype(np.float32)
                bg_diff = np.abs(badge_patch - np.array(bg_colors[idx], dtype=np.float32)).mean()
                assert bg_diff < 12.0, f"{label} cell {idx + 1} 圆镜号未充分抹除: bg_diff={bg_diff}"
                assert int(badge_patch.max()) < 220
                # 严禁越界：左上角 20%x20% 以外全部像素（含中央白高光主体）须 100% 原样保留
                assert np.array_equal(clean_arr[42:, :], raw_arr[42:, :])
                assert np.array_equal(clean_arr[:, 48:], raw_arr[:, 48:])


def test_inpaint_prepare_erasure_and_validation(client: TestClient, auth_headers: dict[str, str], tmp_path: Path) -> None:
    """校验 inpaint-prepare 框内擦除（gray/white/black/transparent）、框外保真与 PNG Alpha 异常拦截。"""
    b = _make_inpaint_bundle(tmp_path)
    x0, y0, x1, y1 = b["box"]
    outside = b["alpha"] == 0

    for fill_mode, expected_rgb in (("gray", [192, 192, 192]), ("white", [255, 255, 255]), ("black", [0, 0, 0])):
        out_p = tmp_path / f"prep_{fill_mode}.png"
        resp = client.post(
            "/internal/v1/media/inpaint-prepare",
            headers=auth_headers,
            json={"original_path": str(b["orig_path"]), "mask_path": str(b["mask_path"]), "output_path": str(out_p), "fill_mode": fill_mode},
        )
        assert resp.status_code == 200, resp.text
        body = resp.json()
        assert body["fill_rgb"] == expected_rgb
        assert body["masked_pixels"] == (x1 - x0) * (y1 - y0)
        assert body["mask_ratio"] == pytest.approx(0.16, abs=1e-5)
        with Image.open(out_p) as im:
            arr = np.array(im.convert("RGB"))
            assert np.all(arr[y0:y1, x0:x1] == np.array(expected_rgb, dtype=np.uint8))
            assert np.array_equal(arr[outside], b["orig"][outside])

    # transparent 模式下框内 Alpha 须置 0，框外保持 255 不透明
    out_trans = tmp_path / "prep_trans.png"
    r_tr = client.post(
        "/internal/v1/media/inpaint-prepare",
        headers=auth_headers,
        json={"input_path": str(b["orig_path"]), "mask_path": str(b["mask_path"]), "output_path": str(out_trans), "fill_mode": "transparent"},
    )
    assert r_tr.status_code == 200, r_tr.text
    with Image.open(out_trans) as im_tr:
        rgba = np.array(im_tr.convert("RGBA"))
        assert np.all(rgba[y0:y1, x0:x1, 3] == 0)
        assert np.all(rgba[outside, 3] == 255)
        assert np.array_equal(rgba[outside, :3], b["orig"][outside])

    # 校验异常遮罩精准拦截：无 Alpha、全零空遮罩、尺寸不匹配、非 PNG、缺失令牌
    rgb_mask = tmp_path / "mask_no_alpha.png"
    Image.new("RGB", (320, 240), (255, 255, 255)).save(rgb_mask, format="PNG")
    assert client.post("/internal/v1/media/inpaint-prepare", headers=auth_headers, json={"original_path": str(b["orig_path"]), "mask_path": str(rgb_mask), "output_path": str(tmp_path / "e1.png")}).status_code == 400

    empty_mask = tmp_path / "mask_empty.png"
    Image.new("RGBA", (320, 240), (0, 0, 0, 0)).save(empty_mask, format="PNG")
    assert client.post("/internal/v1/media/inpaint-prepare", headers=auth_headers, json={"original_path": str(b["orig_path"]), "mask_path": str(empty_mask), "output_path": str(tmp_path / "e2.png")}).status_code == 400

    wrong_size_mask = tmp_path / "mask_64x64.png"
    Image.new("RGBA", (64, 64), (255, 255, 255, 255)).save(wrong_size_mask, format="PNG")
    assert client.post("/internal/v1/media/inpaint-prepare", headers=auth_headers, json={"original_path": str(b["orig_path"]), "mask_path": str(wrong_size_mask), "output_path": str(tmp_path / "e3.png")}).status_code == 400

    jpg_mask = tmp_path / "mask.jpg"
    Image.new("RGB", (320, 240), (255, 255, 255)).save(jpg_mask, format="JPEG")
    assert client.post("/internal/v1/media/inpaint-prepare", headers=auth_headers, json={"original_path": str(b["orig_path"]), "mask_path": str(jpg_mask), "output_path": str(tmp_path / "e4.png")}).status_code == 400

    assert client.post("/internal/v1/media/inpaint-prepare", json={"original_path": str(b["orig_path"]), "mask_path": str(b["mask_path"]), "output_path": str(tmp_path / "e5.png")}).status_code == 401


def test_inpaint_composite_feather_and_lossless_outer(
    client: TestClient, auth_headers: dict[str, str], tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """校验 inpaint-composite 边界羽化融合、遮罩外 100% 无损一致、异分辨率缩放、RGBA 与纯 NumPy 降级。"""
    b = _make_inpaint_bundle(tmp_path)
    x0, y0, x1, y1 = b["box"]
    outside = b["alpha"] == 0

    for label, force_numpy in (("opencv", False), ("numpy_fallback", True)):
        if force_numpy:
            monkeypatch.setattr("src.image_inpaint_ops.cv2", None)
        out_p = tmp_path / f"comp_{label}.png"
        resp = client.post(
            "/internal/v1/media/inpaint-composite",
            headers=auth_headers,
            json={
                "original_path": str(b["orig_path"]),
                "edited_path": str(b["edited_valid_path"]),
                "mask_path": str(b["mask_path"]),
                "output_path": str(out_p),
                "feather_px": 8.0,
            },
        )
        assert resp.status_code == 200, resp.text
        body = resp.json()
        assert body["low_change"] is False and body["mad"] > 40.0 and body["mae"] == body["mad"]
        assert body["changed_fraction"] > 0.99 and body["edited_resized"] is False

        with Image.open(out_p) as im_out:
            out_arr = np.array(im_out.convert("RGB"))
            # 1. 即使 edited_valid 在框外有 +75 像素篡改，遮罩外仍必须 100% 逐像素无损一致
            assert np.array_equal(out_arr[outside], b["orig"][outside]), f"{label} 遮罩外像素发生泄露"
            # 2. 遮罩核心深处（距边界 >= 8px）应 100% 等于重绘颜色 [245, 115, 35]
            core = out_arr[y0 + 10 : y1 - 10, x0 + 10 : x1 - 10]
            assert np.all(core == np.array([245, 115, 35], dtype=np.uint8))
            # 3. 边界羽化过渡区（x=96, 99, 102）红色通道应严格递增并处于中间过渡值
            r_edge = int(out_arr[120, 96, 0])
            r_mid = int(out_arr[120, 99, 0])
            r_inner = int(out_arr[120, 102, 0])
            assert int(b["orig"][120, 96, 0]) < r_edge < r_mid < r_inner < 245
            expected_mid = 0.5 * float(b["orig"][120, 99, 0]) + 0.5 * 245.0
            assert abs(r_mid - expected_mid) <= 2.0

    # 校验 feather_px=0.0 硬边、异尺寸重绘输出自动 LANCZOS 对齐、以及 RGBA 原图通道保真
    small_edited = tmp_path / "edited_160x120.png"
    Image.new("RGB", (160, 120), (15, 225, 140)).save(small_edited, format="PNG")
    orig_rgba_arr = np.dstack([b["orig"], np.full((240, 320), 200, dtype=np.uint8)])
    orig_rgba_path = tmp_path / "orig_rgba.png"
    Image.fromarray(orig_rgba_arr, mode="RGBA").save(orig_rgba_path, format="PNG")

    out_rgba = tmp_path / "comp_rgba_hard.png"
    r_hard = client.post(
        "/internal/v1/media/inpaint-composite",
        headers=auth_headers,
        json={
            "original_path": str(orig_rgba_path),
            "edited_path": str(small_edited),
            "mask_path": str(b["mask_path"]),
            "output_path": str(out_rgba),
            "feather_px": 0.0,
        },
    )
    assert r_hard.status_code == 200, r_hard.text
    assert r_hard.json()["edited_resized"] is True
    with Image.open(out_rgba) as im_rgba:
        res_rgba = np.array(im_rgba.convert("RGBA"))
        assert np.array_equal(res_rgba[outside], orig_rgba_arr[outside])
        assert np.all(res_rgba[y0:y1, x0:x1, :3] == np.array([15, 225, 140], dtype=np.uint8))


def test_inpaint_composite_low_change_interception(
    client: TestClient, auth_headers: dict[str, str], tmp_path: Path
) -> None:
    """校验 low_change 对零变化图、仅框外变动偷懒图及 min_mad 边界阈值的精准拦截。"""
    b = _make_inpaint_bundle(tmp_path)
    x0, y0, x1, y1 = b["box"]

    # 1. 完全未改动偷懒图 -> mad == 0.0, low_change=True
    r_same = client.post(
        "/internal/v1/media/inpaint-composite",
        headers=auth_headers,
        json={
            "original_path": str(b["orig_path"]),
            "edited_path": str(b["orig_path"]),
            "mask_path": str(b["mask_path"]),
            "output_path": str(tmp_path / "out_same.png"),
        },
    )
    assert r_same.status_code == 200, r_same.text
    ds = r_same.json()
    assert ds["low_change"] is True and ds["mad"] == 0.0 and ds["mae"] == 0.0

    # 2. 仅遮罩外剧烈变色、遮罩内未改动 -> 仍须精准拦截 (mad == 0.0, low_change=True)
    r_outer = client.post(
        "/internal/v1/media/inpaint-composite",
        headers=auth_headers,
        json={
            "original_path": str(b["orig_path"]),
            "edited_path": str(b["edited_outer_only_path"]),
            "mask_path": str(b["mask_path"]),
            "output_path": str(tmp_path / "out_outer.png"),
        },
    )
    assert r_outer.status_code == 200, r_outer.text
    assert r_outer.json()["low_change"] is True and r_outer.json()["mad"] == 0.0

    # 3. 精准阈值边界：默认 min_mad=2.5，框内 +2 (mad=2.0 -> 拦截) vs +3 (mad=3.0 -> 放行)
    for delta, expect_low in ((2, True), (3, False)):
        arr = b["orig"].copy()
        arr[y0:y1, x0:x1] = (arr[y0:y1, x0:x1].astype(np.int16) + delta).astype(np.uint8)
        ep = tmp_path / f"edited_delta_{delta}.png"
        Image.fromarray(arr, mode="RGB").save(ep, format="PNG")
        r_b = client.post(
            "/internal/v1/media/inpaint-composite",
            headers=auth_headers,
            json={
                "original_path": str(b["orig_path"]),
                "edited_path": str(ep),
                "mask_path": str(b["mask_path"]),
                "output_path": str(tmp_path / f"out_delta_{delta}.png"),
            },
        )
        assert r_b.status_code == 200, r_b.text
        db = r_b.json()
        assert db["mad"] == pytest.approx(float(delta), abs=1e-4)
        assert db["low_change"] is expect_low

    # 4. 校验 mae_threshold 与 input_path / inpainted_path 兼容别名
    arr6 = b["orig"].copy()
    arr6[y0:y1, x0:x1] = (arr6[y0:y1, x0:x1].astype(np.int16) + 6).astype(np.uint8)
    ep6 = tmp_path / "edited_delta_6.png"
    Image.fromarray(arr6, mode="RGB").save(ep6, format="PNG")
    r_alias = client.post(
        "/internal/v1/media/inpaint-composite",
        headers=auth_headers,
        json={
            "input_path": str(b["orig_path"]),
            "inpainted_path": str(ep6),
            "mask_path": str(b["mask_path"]),
            "output_path": str(tmp_path / "out_alias.png"),
            "mae_threshold": 10.0,
        },
    )
    assert r_alias.status_code == 200, r_alias.text
    da = r_alias.json()
    assert da["min_mad"] == 10.0 and da["mad"] == pytest.approx(6.0, abs=1e-4) and da["low_change"] is True
