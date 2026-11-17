#!/usr/bin/env python3
"""run_fixture_tests.py — release pre-flight: the whole platform, one virtual HOME.

Order (each step asserts on the uniform {code,message,data,request_id} envelope):

  boot    sentia serve --data <tmp>/data on a free port, DB pre-seeded from
          fixtures/sentia_fixture.sql + the matching .secret_key — never ~/.sentia
  auth    /auth/login Bearer flow for admin + pm; anonymous 401 envelope
  config  PUT /settings llm.base/llm.model/llm.key from .env (missing LLM_API_KEY
          => [degraded] marker, LLM-dependent assertions switch to rule paths)
  domain  projects / features CRUD (id-based API surface)
  prd     the PRD document channel: upload .md + a generated .docx (multipart),
          list/detail/original-file/download/delete, dedupe (re-upload => duplicated)
  flow    POST /features/:id/runs (B1) — requirements exist (LLM or rule path)
  rbac    pm (no entity:write) denied on a repo write; envelope code asserted
  audit   the audit trail shows feature.prd.upload / feature.create

Run:  uv run run_fixture_tests.py [--keep] [--port N] [--repo-root PATH]
      (fixture regenerates itself via gen_fixture.py when missing/stale)
"""

from __future__ import annotations

import base64
import io
import json
import os
import signal
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
import uuid
import zipfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO_ROOT = HERE.parents[1]
BIN = REPO_ROOT / "bin" / "sentia"
FIXTURE_SQL = HERE / "fixtures" / "sentia_fixture.sql"
FIXTURE_KEY = HERE / "fixtures" / "secret_key.b64"

ADMIN = {"email": "admin@sentia.local", "password": "sentia-admin"}  # cmd/sentia default admin seed
PM = {"email": "pm@jiade.demo", "password": "demo123"}


# ---------- tiny test harness ----------

class Case:
    def __init__(self, name: str):
        self.name = name
        self.failed: list[str] = []


RESULTS: list[Case] = []


def case(name: str):
    c = Case(name)
    RESULTS.append(c)
    return c


def check(c: Case, cond: bool, what: str) -> None:
    if not cond:
        c.failed.append(what)


def eq(c: Case, got, want, what: str) -> None:
    if got != want:
        c.failed.append(f"{what}: got {got!r}, want {want!r}")


# ---------- HTTP client (envelope-aware) ----------

class Api:
    def __init__(self, base: str, token: str | None = None, timeout: float = 30.0):
        self.base = base.rstrip("/")
        self.token = token
        self.timeout = timeout

    def _req(self, method: str, path: str, body=None, raw: bool = False,
             headers: dict | None = None):
        url = self.base + path
        data = None
        hdrs = dict(headers or {})
        if body is not None:
            data = json.dumps(body).encode()
            hdrs.setdefault("Content-Type", "application/json")
        if self.token:
            hdrs["Authorization"] = f"Bearer {self.token}"
        req = urllib.request.Request(url, data=data, method=method, headers=hdrs)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                payload = resp.read()
                return resp.status, payload if raw else json.loads(payload or b"null")
        except urllib.error.HTTPError as e:
            payload = e.read()
            try:
                return e.code, payload if raw else json.loads(payload or b"null")
            except json.JSONDecodeError:
                return e.code, {"_raw": payload.decode("utf-8", "replace")}

    def get(self, path, **kw):
        return self._req("GET", path, **kw)

    def post(self, path, body=None, **kw):
        return self._req("POST", path, body=body, **kw)

    def put(self, path, body=None, **kw):
        return self._req("PUT", path, body=body, **kw)

    def delete(self, path, **kw):
        return self._req("DELETE", path, **kw)

    def upload(self, path: str, filename: str, content: bytes):
        boundary = uuid.uuid4().hex
        body = io.BytesIO()
        body.write(f"--{boundary}\r\n".encode())
        body.write(f'Content-Disposition: form-data; name="file"; filename="{filename}"\r\n'.encode())
        body.write(b"Content-Type: application/octet-stream\r\n\r\n")
        body.write(content)
        body.write(f"\r\n--{boundary}--\r\n".encode())
        return self._post_raw(path, body.getvalue(), boundary)

    def _post_raw(self, path: str, payload: bytes, boundary: str):
        url = self.base + path
        hdrs = {"Content-Type": f"multipart/form-data; boundary={boundary}"}
        if self.token:
            hdrs["Authorization"] = f"Bearer {self.token}"
        req = urllib.request.Request(url, data=payload, method="POST", headers=hdrs)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                return resp.status, json.loads(resp.read() or b"null")
        except urllib.error.HTTPError as e:
            return e.code, json.loads(e.read() or b"null")


def assert_envelope(c: Case, body: dict, where: str) -> None:
    for k in ("code", "message", "data", "request_id"):
        check(c, k in body, f"{where}: envelope missing key {k!r} (body keys: {list(body)})")


# ---------- docx fixture (in-memory, container-complete: docx-preview parses it) ----------

MINIMAL_DOCX = {
    "[Content_Types].xml": (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
        '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
        '<Default Extension="xml" ContentType="application/xml"/>'
        '<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>'
        '<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>'
        "</Types>"
    ),
    "_rels/.rels": (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>'
        "</Relationships>"
    ),
    "word/_rels/document.xml.rels": (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>'
        "</Relationships>"
    ),
    "word/styles.xml": (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
        '<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/></w:style>'
        "</w:styles>"
    ),
}


def build_docx(heading: str, paragraph: str, table_rows: list[list[str]]) -> bytes:
    cells = "".join(
        "<w:tr>" + "".join(f"<w:tc><w:p><w:r><w:t>{v}</w:t></w:r></w:p></w:tc>" for v in row) + "</w:tr>"
        for row in table_rows
    )
    doc = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
        "<w:body>"
        f'<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>{heading}</w:t></w:r></w:p>'
        f"<w:p><w:r><w:t>{paragraph}</w:t></w:r></w:p>"
        f"<w:tbl>{cells}</w:tbl>"
        "</w:body></w:document>"
    )
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as z:
        for name, content in {**MINIMAL_DOCX, "word/document.xml": doc}.items():
            z.writestr(name, content)
    return buf.getvalue()


# ---------- env ----------

def load_env() -> dict[str, str]:
    env: dict[str, str] = {}
    f = REPO_ROOT / ".env"
    if not f.exists():
        return env
    for ln in f.read_text().splitlines():
        ln = ln.strip()
        if not ln or ln.startswith("#") or "=" not in ln:
            continue
        k, v = ln.split("=", 1)
        env[k.strip()] = v.strip().strip('"').strip("'")
    return env


def free_port() -> int:
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def seed_virtual_home(home: Path) -> None:
    data = home / "data"
    data.mkdir(parents=True)
    key = base64.b64decode(FIXTURE_KEY.read_text().strip())
    (data / ".secret_key").write_bytes(key)
    os.chmod(data / ".secret_key", 0o600)
    conn = sqlite3.connect(data / "sentia.db")
    conn.executescript(FIXTURE_SQL.read_text(encoding="utf-8"))
    conn.commit()
    conn.close()


def main() -> int:
    import argparse
    ap = argparse.ArgumentParser()
    ap.add_argument("--keep", action="store_true", help="keep the virtual HOME + server log for inspection")
    ap.add_argument("--port", type=int, default=0)
    ap.add_argument("--repo-root", default=None)
    args = ap.parse_args()

    repo_root = Path(args.repo_root).resolve() if args.repo_root else REPO_ROOT
    bin_path = repo_root / "bin" / "sentia"

    if not FIXTURE_SQL.exists() or not FIXTURE_KEY.exists():
        print("fixture missing — regenerating")
        r = subprocess.run([sys.executable, str(HERE / "gen_fixture.py")])
        if r.returncode != 0:
            return 1

    if not bin_path.exists():
        print("building sentia binary…")
        r = subprocess.run(["go", "build", "-o", str(bin_path), "./cmd/sentia"],
                           cwd=repo_root)
        if r.returncode != 0:
            return 1

    tmp = Path(tempfile.mkdtemp(prefix="sentia-it-home-"))
    home = tmp / "home"
    port = args.port or free_port()
    base = f"http://127.0.0.1:{port}"

    seed_virtual_home(home)
    log = (tmp / "serve.log").open("w")
    serve = subprocess.Popen(
        [str(bin_path), "serve", "--addr", f"127.0.0.1:{port}", "--data", str(home / "data")],
        stdout=log, stderr=subprocess.STDOUT,
    )
    try:
        up = False
        for _ in range(60):
            if serve.poll() is not None:
                break
            try:
                with urllib.request.urlopen(base + "/login", timeout=1) as resp:
                    if resp.status == 200:
                        up = True
                        break
            except Exception:
                time.sleep(0.5)
        if not up:
            print(f"server failed to boot (see {tmp / 'serve.log'})", file=sys.stderr)
            return 1

        run_suite(base, load_env())
    finally:
        serve.send_signal(signal.SIGTERM)
        try:
            serve.wait(timeout=5)
        except subprocess.TimeoutExpired:
            serve.kill()
        log.close()

    failed = [c for c in RESULTS if c.failed]
    print(f"\n{'=' * 64}\nintegration suite: {len(RESULTS) - len(failed)}/{len(RESULTS)} cases passed")
    for c in failed:
        print(f"  FAIL {c.name}")
        for w in c.failed:
            print(f"       - {w}")
    if args.keep:
        print(f"kept virtual home + log: {tmp}")
    else:
        import shutil
        shutil.rmtree(tmp, ignore_errors=True)
    return 1 if failed else 0


def run_suite(base: str, env: dict[str, str]) -> None:
    degraded = not env.get("LLM_API_KEY")

    # ---- auth ----
    c = case("auth: anonymous 401 envelope")
    anon = Api(base)
    st, body = anon.get("/api/projects")
    eq(c, st, 401, "anonymous status")
    assert_envelope(c, body, "401 body")
    eq(c, body.get("code"), "AUTH_UNAUTHENTICATED", "401 code")

    c = case("auth: admin + pm Bearer login")
    st, body = Api(base).post("/api/auth/login", ADMIN)
    eq(c, st, 200, "admin login status")
    assert_envelope(c, body, "login body")
    admin_tok = body["data"]["token"]
    admin = Api(base, admin_tok)
    st, body = admin.get("/api/auth/me")
    eq(c, st, 200, "me status")
    eq(c, body["data"].get("user", {}).get("is_admin"), True, "admin flag")
    st, body = Api(base).post("/api/auth/login", PM)
    pm_tok = body["data"]["token"]
    pm = Api(base, pm_tok)
    check(c, bool(pm_tok), "pm token")

    # ---- config from .env ----
    c = case(f"config: LLM settings from .env{' [degraded: no LLM_API_KEY]' if degraded else ''}")
    if env.get("LLM_BASE"):
        for key, val in (("llm.base", env["LLM_BASE"]), ("llm.model", env.get("LLM_MODEL", ""))):
            st, body = admin.put("/api/settings", {"key": key, "value": val})
            eq(c, st, 200, f"PUT {key}")
            assert_envelope(c, body, f"PUT {key}")
        if not degraded:
            st, body = admin.put("/api/settings", {"key": "llm.key", "value": env["LLM_API_KEY"]})
            eq(c, st, 200, "PUT llm.key")
    else:
        c.failed.append("LLM_BASE missing in .env (fill it from .env.template)")

    # ---- domain ----
    c = case("domain: projects list has demo project")
    st, body = pm.get("/api/projects")
    eq(c, st, 200, "status")
    assert_envelope(c, body, "body")
    check(c, len(body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])) >= 1,
          "demo project present")

    c = case("domain: feature create/list/get")
    title = f"IT-PRD-{int(time.time())}"
    st, body = pm.post("/api/features", {"title": title, "description": "integration fixture 集成测试", "project_id": 1})
    eq(c, st, 200, "create status")
    assert_envelope(c, body, "create body")
    fid = body["data"]["id"]
    check(c, bool(body["data"].get("key")), "created feature carries human key")
    st, body = pm.get(f"/api/features/{fid}")
    eq(c, body["data"].get("title"), title, "get back title")

    # ---- PRD document channel (the PRD-multiformat batch under test) ----
    c = case("prd: upload .md -> parse -> list -> detail -> file -> delete")
    md = f"# {title}\n\n## 要求\n- 手机号验证码登录\n- 余额查询 P99 < 200ms"
    st, body = pm.upload(f"/api/features/{fid}/prd", f"{title}.md", md.encode())
    eq(c, st, 200, "upload status")
    assert_envelope(c, body, "upload body")
    doc = body["data"]
    eq(c, doc.get("status"), "ready", "doc status")
    check(c, doc.get("chars", 0) > 0, "chars extracted")
    doc_id = doc["id"]

    st, body = pm.upload(f"/api/features/{fid}/prd", f"{title}.md", md.encode())
    eq(c, body["data"].get("duplicated"), True, "sha dedupe flag")

    st, body = pm.get(f"/api/features/{fid}/prd")
    eq(c, st, 200, "list status")
    check(c, any(d["id"] == doc_id for d in body["data"]["items"]), "doc in list")

    st, body = pm.get(f"/api/features/{fid}/prd/{doc_id}")
    check(c, "手机号验证码登录" in body["data"].get("parsed_markdown", ""), "parsed_markdown content")

    st, raw = pm.get(f"/api/features/{fid}/prd/{doc_id}/file", raw=True)
    eq(c, st, 200, "file status")
    eq(c, raw[:3], md.encode()[:3], "original bytes round-trip (prefix)")

    st, body = pm.delete(f"/api/features/{fid}/prd/{doc_id}")
    eq(c, st, 200, "delete status")
    st, body = pm.get(f"/api/features/{fid}/prd/{doc_id}")
    eq(c, st, 404, "deleted doc gone")

    c = case("prd: docx upload (heading/table extraction) + preview original")
    docx = build_docx("登录模块", "支持手机号验证码登录。", [["字段", "类型"], ["phone", "string"]])
    st, body = pm.upload(f"/api/features/{fid}/prd", "需求.docx", docx)
    eq(c, st, 200, "docx upload")
    doc2 = body["data"]
    eq(c, doc2.get("tables"), 1, "tables extracted")
    check(c, "wordprocessingml" in doc2.get("mime_type", ""), "docx mime")
    st, body = pm.get(f"/api/features/{fid}/prd/{doc2['id']}")
    check(c, "# 登录模块" in body["data"]["parsed_markdown"], "heading in markdown")
    st, raw = pm.get(f"/api/features/{fid}/prd/{doc2['id']}/file", raw=True)
    eq(c, st, 200, "docx original file")
    check(c, raw[:2] == b"PK", "zip magic preserved")

    c = case("prd: unsupported ext -> PRD_FILE_UNSUPPORTED envelope")
    st, body = pm.upload(f"/api/features/{fid}/prd", "legacy.doc", b"old")
    eq(c, st, 415, "415 status")
    eq(c, body.get("code"), "PRD_FILE_UNSUPPORTED", "code")

    # ---- flow (B1) ----
    c = case(f"flow: start run -> requirements produced{' [degraded: rule path]' if degraded else ''}")
    st, body = pm.post(f"/api/features/{fid}/runs", {})
    eq(c, st, 200, "run start")
    deadline = time.time() + 90
    n = 0
    while time.time() < deadline:
        st, body = pm.get(f"/api/features/{fid}/runs")
        runs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
        if runs and runs[0].get("status") not in ("running",):
            break
        time.sleep(1)
    st, body = pm.get(f"/api/features/{fid}/requirements")
    reqs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
    check(c, len(reqs) >= 1, f"requirements count = {len(reqs)}")

    # ---- rbac ----
    c = case("rbac: pm (no entity:write) denied on repo write")
    st, body = pm.post("/api/repos", {"name": "should-fail", "project_id": 1, "url": ""})
    check(c, st in (403, 400, 422), f"denied status ({st})")
    if isinstance(body, dict):
        check(c, body.get("code") not in (None, "OK"), "denied envelope code")

    # ---- audit ----
    c = case("audit: PRD upload + feature create recorded")
    st, body = admin.get("/api/audit?limit=100")
    txt = json.dumps(body["data"], ensure_ascii=False)
    check(c, "feature.prd.upload" in txt, "prd upload audited")
    check(c, "feature.create" in txt, "feature create audited")


if __name__ == "__main__":
    raise SystemExit(main())
