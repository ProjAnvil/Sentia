#!/usr/bin/env python3
"""gen_fixture.py — regenerate the integration fixture bundle (PRD-multiformat batch T11).

Runs `sentia demo` into a throwaway directory, then snapshots that world into two
committed files under fixtures/:

  sentia_fixture.sql  — the whole demo DB as portable SQL. The vec0 virtual table
                        family (app_chat_vec_chunks_vec*) is EXCLUDED: those need the
                        sqlite-vec extension to even CREATE, which a plain python
                        sqlite3 (used by the runner to seed the virtual HOME)
                        cannot load; sentia's own migration recreates the vec0
                        table at boot, and nothing in the suite asserts on
                        pre-existing vectors. `app_chat_vec_chunks` (the plain GORM row
                        table) IS kept.
  secret_key.b64      — the demo instance's .secret_key (base64). The fixture DB
                        carries enc:-prefixed secrets (llm.key) bound to this key;
                        without it the vault in the virtual HOME cannot decrypt
                        them and every settings read of a secret value errors.

Regenerate after any demo-data or schema change:  uv run gen_fixture.py
"""

from __future__ import annotations

import base64
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO_ROOT = HERE.parents[1]
BIN = REPO_ROOT / "bin" / "sentia"
FIXTURES = HERE / "fixtures"

# vec0 shadow + virtual tables: created by sqlite-vec, unreadable/uncreatable
# without the extension — always dropped from the dump (see module docstring).
VEC0_PREFIXES = ('CREATE VIRTUAL TABLE "app_chat_vec_chunks_vec', 'INSERT INTO "app_chat_vec_chunks_vec')


def main() -> int:
    if not BIN.exists():
        print(f"binary missing: {BIN} (run `make build` first)", file=sys.stderr)
        return 1
    with tempfile.TemporaryDirectory(prefix="sentia-fixture-gen-") as tmp:
        data = Path(tmp) / "data"
        # Keep regenerated demo DSNs paired with the existing test-only vault.
        fixture_key = FIXTURES / "secret_key.b64"
        if fixture_key.exists():
            data.mkdir(mode=0o700)
            (data / ".secret_key").write_bytes(base64.b64decode(fixture_key.read_text().strip(), validate=True))
        # --lang zhcn: the IT suite asserts the Chinese fixture world (demo i18n batch
        # 2026-11-19: `sentia demo` defaults to English content).
        r = subprocess.run([str(BIN), "demo", "--lang", "zhcn", "--data", str(data)],
                           capture_output=True, text=True)
        if r.returncode != 0:
            print(f"sentia demo failed:\n{r.stdout}\n{r.stderr}", file=sys.stderr)
            return 1

        key = (data / ".secret_key").read_bytes()
        # Python's sqlite3 cannot even iterdump a DB holding vec0 virtual tables
        # (PRAGMA table_info on them needs the extension). So: ATTACH the demo DB,
        # copy every non-vec table (schema + rows) into a clean scratch DB, then
        # dump THAT — a plain stdlib-replayable SQL file.
        scratch = Path(tmp) / "scratch.db"
        out = sqlite3.connect(scratch)
        out.execute(f"ATTACH DATABASE '{data / 'sentia.db'}' AS src")
        rows = out.execute(
            "SELECT name, sql FROM src.sqlite_master "
            "WHERE type='table' AND name NOT LIKE 'app_chat_vec_chunks_vec%' "
            "AND name NOT LIKE 'sqlite_%'").fetchall()
        skipped = 0
        for name, ddl in rows:
            out.execute(ddl)
            out.execute(f'INSERT INTO "{name}" SELECT * FROM src."{name}"')
        out.commit()
        # vec0 family count, for the header note
        skipped = out.execute(
            "SELECT count(*) FROM src.sqlite_master WHERE name LIKE 'app_chat_vec_chunks_vec%'").fetchone()[0]
        out.execute("DETACH DATABASE src")
        lines = list(out.iterdump())
        out.close()

        FIXTURES.mkdir(parents=True, exist_ok=True)
        # iterdump already emits its own BEGIN/COMMIT pair — no extra wrapper, or
        # executescript() trips over "cannot start a transaction within a transaction".
        header = (
            "-- Sentia integration fixture (generated; do not hand-edit)\n"
            f"-- source: `sentia demo` snapshot, vec0 tables excluded ({skipped} tables)\n"
            f"-- regen: cd tests/integration && uv run gen_fixture.py\n"
        )
        # Portability: repos.local_path / databases rows embed the generation-time
        # absolute path. Rewrite those prefixes to a placeholder the runner substitutes
        # with the real (project-local) home at seed time.
        old_prefix = str(data.resolve())
        ported = [ln.replace(old_prefix, "{{SENTIA_IT_HOME}}").replace(str(data), "{{SENTIA_IT_HOME}}") for ln in lines]
        (FIXTURES / "sentia_fixture.sql").write_text(
            header + "\n".join(ported) + "\n", encoding="utf-8")
        # The buildable microservice workspaces + the per-service schema DBs the
        # rows above point into travel with the fixture bundle.
        for sub in ("demo-repos", "demo-db"):
            dst = FIXTURES / sub
            if dst.exists():
                shutil.rmtree(dst)
            shutil.copytree(data / sub, dst)
        (FIXTURES / "secret_key.b64").write_text(
            base64.b64encode(key).decode() + "\n", encoding="utf-8")

        kb = (FIXTURES / "sentia_fixture.sql").stat().st_size
        print(f"fixture written: sentia_fixture.sql ({kb // 1024}KB, "
              f"{len(lines)} statements, {skipped} vec0 tables skipped), "
              f"secret_key.b64 ({len(key)}B key)")

    write_prd_file_fixtures()
    shutil.rmtree(tmp, ignore_errors=True)
    return 0


# ---------- real PRD upload fixtures (storage-truth round trip) ----------

# tinyPNG: a 1x1 transparent PNG embedded into the docx so the upload exercises the
# image-extraction -> transcription pipeline (a non-vision model degrades to a
# placeholder, which is equally a pass — the cursor must still advance).
TINY_PNG = bytes.fromhex(
    "89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d"
    "4944415478da63fcffff3f0300050201cfa02d0d0000000049454e44ae426082")

PRD_MD = """# 集成夹具 PRD — 登录与余额查询(SENTIA-IT-FIXTURE)

## Login module
- 支持手机号验证码登录,验证码 6 位数字,120 秒有效
- 连续 5 次失败锁定 15 分钟

## Balance query
- 按账户 ID 查询实时余额,P99 < 200ms
- 多币种:CNY/USD/HKD

## Acceptance criteria
- 缓存命中与回源结果一致
"""


def write_prd_file_fixtures() -> None:
    import io
    import zipfile

    FIXTURES.mkdir(parents=True, exist_ok=True)
    (FIXTURES / "prd-sample.md").write_text(PRD_MD, encoding="utf-8")

    doc = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" '
        'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
        "<w:body>"
        '<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>集成夹具 PRD — 登录(SENTIA-IT-FIXTURE)</w:t></w:r></w:p>'
        "<w:p><w:r><w:t>支持手机号验证码登录,验证码 6 位数字。</w:t></w:r></w:p>"
        '<w:p><w:r><w:drawing><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">'
        '<a:graphicData><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">'
        '<pic:blipFill><a:blip r:embed="rId7"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></w:drawing></w:r></w:p>'
        "<w:tbl>"
        "<w:tr><w:tc><w:p><w:r><w:t>字段</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>类型</w:t></w:r></w:p></w:tc></w:tr>"
        "<w:tr><w:tc><w:p><w:r><w:t>phone</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>string</w:t></w:r></w:p></w:tc></w:tr>"
        "</w:tbl></w:body></w:document>"
    )
    rels = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>'
        '<Relationship Id="rId7" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>'
        "</Relationships>"
    )
    content_types = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
        '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
        '<Default Extension="xml" ContentType="application/xml"/>'
        '<Default Extension="png" ContentType="image/png"/>'
        '<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>'
        '<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>'
        "</Types>"
    )
    styles = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
        '<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/></w:style>'
        "</w:styles>"
    )
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as z:
        z.writestr("[Content_Types].xml", content_types)
        z.writestr("_rels/.rels",
                   '<?xml version="1.0" encoding="UTF-8"?>'
                   '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                   '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>'
                   "</Relationships>")
        z.writestr("word/document.xml", doc)
        z.writestr("word/_rels/document.xml.rels", rels)
        z.writestr("word/styles.xml", styles)
        z.writestr("word/media/image1.png", TINY_PNG)
    (FIXTURES / "prd-sample.docx").write_bytes(buf.getvalue())
    print(f"PRD fixtures written: prd-sample.md ({len(PRD_MD.encode())}B), "
          f"prd-sample.docx ({len(buf.getvalue())}B, 1 embedded png)")


if __name__ == "__main__":
    raise SystemExit(main())
