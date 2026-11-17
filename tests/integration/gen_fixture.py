#!/usr/bin/env python3
"""gen_fixture.py — regenerate the integration fixture bundle (PRD-multiformat batch T11).

Runs `sentia demo` into a throwaway directory, then snapshots that world into two
committed files under fixtures/:

  sentia_fixture.sql  — the whole demo DB as portable SQL. The vec0 virtual table
                        family (vec_chunks_vec*) is EXCLUDED: those need the
                        sqlite-vec extension to even CREATE, which a plain python
                        sqlite3 (used by the runner to seed the virtual HOME)
                        cannot load; sentia's own migration recreates the vec0
                        table at boot, and nothing in the suite asserts on
                        pre-existing vectors. `vec_chunks` (the plain GORM row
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
VEC0_PREFIXES = ('CREATE VIRTUAL TABLE "vec_chunks_vec', 'INSERT INTO "vec_chunks_vec')


def main() -> int:
    if not BIN.exists():
        print(f"binary missing: {BIN} (run `make build` first)", file=sys.stderr)
        return 1
    with tempfile.TemporaryDirectory(prefix="sentia-fixture-gen-") as tmp:
        data = Path(tmp) / "data"
        r = subprocess.run([str(BIN), "demo", "--data", str(data)],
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
            "WHERE type='table' AND name NOT LIKE 'vec_chunks_vec%' "
            "AND name NOT LIKE 'sqlite_%'").fetchall()
        skipped = 0
        for name, ddl in rows:
            out.execute(ddl)
            out.execute(f'INSERT INTO "{name}" SELECT * FROM src."{name}"')
        out.commit()
        # vec0 family count, for the header note
        skipped = out.execute(
            "SELECT count(*) FROM src.sqlite_master WHERE name LIKE 'vec_chunks_vec%'").fetchone()[0]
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
        (FIXTURES / "sentia_fixture.sql").write_text(
            header + "\n".join(lines) + "\n", encoding="utf-8")
        (FIXTURES / "secret_key.b64").write_text(
            base64.b64encode(key).decode() + "\n", encoding="utf-8")

        kb = (FIXTURES / "sentia_fixture.sql").stat().st_size
        print(f"fixture written: sentia_fixture.sql ({kb // 1024}KB, "
              f"{len(lines)} statements, {skipped} vec0 tables skipped), "
              f"secret_key.b64 ({len(key)}B key)")
    shutil.rmtree(tmp, ignore_errors=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
