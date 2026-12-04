#!/usr/bin/env python3
"""把编译好的 LinkStar Linux 二进制打包成飞牛 fnOS 的 x86 fpk 应用包。

用法：
    python fpk-build/pack_fpk.py <linux-amd64-binary> <version>

产物：releases/LinkStar-<version>-x86.fpk

结构参照已验证的 0.7.3 包：
  fpk 根 = tar.gz，含 manifest / app.tgz / cmd/* / config/* / ICON*.PNG
  app.tgz = tar.gz，含 bin/linkstar、ui/{config,images}、config/*、wizard/*
  manifest.checksum = app.tgz 的 md5（十六进制）
"""
import hashlib
import io
import os
import shutil
import sys
import tarfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
STAGE = ROOT / "fpk-build" / "stage"
OUT_DIR = ROOT / "releases"

# manifest 里随版本变化的文案
DESC = (
    "家里没有公网 IP，也能把服务放到外面访问。STUN + UPnP 打洞、DDNS、证书、"
    "反向代理、导航主页，一个 Go 单二进制。新增全部设置数据的备份与还原、"
    "企微/钉钉/邮件通知、证书私钥下载、搜索引擎排序。"
)
CHANGELOG = (
    "0.7.4: 新增备份与还原（打包 config/data 到 data/beifen，可下载可上传还原）；"
    "新增通知设置（企业微信/钉钉群机器人 + SMTP 邮件，STUN 地址变化时推送）；"
    "证书列表支持下载证书链与私钥；Home 搜索引擎支持上下调整排序。"
)


def tar_gz_bytes(files):
    """files: list of (arcname, source_path or bytes, mode)"""
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz", format=tarfile.GNU_FORMAT) as tf:
        for arcname, src, mode in files:
            info = tarfile.TarInfo(arcname)
            info.mode = mode
            info.mtime = int(time.time())
            info.uid = info.gid = 0
            info.uname = info.gname = "root"
            if isinstance(src, bytes):
                data = src
            else:
                data = Path(src).read_bytes()
            info.size = len(data)
            tf.addfile(info, io.BytesIO(data))
    return buf.getvalue()


def main():
    if len(sys.argv) != 3:
        print("用法: pack_fpk.py <linux-amd64-binary> <version>", file=sys.stderr)
        sys.exit(2)
    binary = Path(sys.argv[1]).resolve()
    version = sys.argv[2]
    if not binary.is_file():
        print(f"二进制不存在: {binary}", file=sys.stderr)
        sys.exit(2)

    # --- 1. 组装 app.tgz ---
    app_files = []
    app_files.append(("bin/linkstar", binary, 0o755))
    # app.tgz 内的辅助文件沿用原包（config/privilege、resource、ui/config、图标、wizard）
    app_root = STAGE / "app"
    if not app_root.is_dir():
        print(f"缺少 app 辅助素材目录: {app_root}", file=sys.stderr)
        sys.exit(2)
    for p in sorted(app_root.rglob("*")):
        if p.is_file():
            rel = p.relative_to(app_root).as_posix()
            if rel == "bin/linkstar":
                continue
            app_files.append((rel, p, 0o755 if rel.startswith("wizard/") else 0o644))

    app_tgz = tar_gz_bytes(app_files)
    checksum = hashlib.md5(app_tgz).hexdigest()

    # --- 2. 更新 manifest ---
    manifest = {}
    for line in (STAGE / "manifest").read_text(encoding="utf-8").splitlines():
        if "=" in line:
            k, v = line.split("=", 1)
            manifest[k.strip()] = v.strip()
    manifest["version"] = version
    manifest["desc"] = DESC
    manifest["changelog"] = CHANGELOG
    manifest["checksum"] = checksum
    manifest_text = "".join(
        f"{k:<22} = {v}\n" for k, v in manifest.items()
    )

    # --- 3. 组装 fpk 根 tar.gz ---
    fpk_files = []
    fpk_files.append(("manifest", manifest_text.encode("utf-8"), 0o644))
    fpk_files.append(("app.tgz", app_tgz, 0o644))
    for p in sorted((STAGE / "cmd").glob("*")):
        if p.is_file():
            fpk_files.append((f"cmd/{p.name}", p, 0o755))
    for p in sorted((STAGE / "config").glob("*")):
        if p.is_file():
            fpk_files.append((f"config/{p.name}", p, 0o644))
    for name in ("ICON.PNG", "ICON_256.PNG"):
        p = STAGE / name
        if p.is_file():
            fpk_files.append((name, p, 0o644))

    OUT_DIR.mkdir(parents=True, exist_ok=True)
    out = OUT_DIR / f"LinkStar-{version}-x86.fpk"
    buf = tar_gz_bytes(fpk_files)
    out.write_bytes(buf)

    print(f"打包完成: {out}")
    print(f"  大小: {len(buf)} bytes")
    print(f"  app.tgz md5: {checksum}")
    print(f"  文件数: {len(fpk_files)}")


if __name__ == "__main__":
    main()
