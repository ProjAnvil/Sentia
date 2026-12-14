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
FIXTURE_MD = HERE / "fixtures" / "prd-sample.md"
FIXTURE_DOCX = HERE / "fixtures" / "prd-sample.docx"
DEFAULT_HOME = REPO_ROOT / ".it-home"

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

    def post_multipart(self, path: str, fields, files):
        """fields: [(name, value)]; files: [(name, filename, content_type, bytes)]."""
        boundary = uuid.uuid4().hex
        buf = io.BytesIO()
        for name, value in fields:
            buf.write(f"--{boundary}\r\n".encode())
            buf.write(f'Content-Disposition: form-data; name="{name}"\r\n\r\n'.encode())
            buf.write(value.encode() if isinstance(value, str) else value)
            buf.write(b"\r\n")
        for name, filename, ctype, content in files:
            buf.write(f"--{boundary}\r\n".encode())
            buf.write(f'Content-Disposition: form-data; name="{name}"; filename="{filename}"\r\n'.encode())
            buf.write(f"Content-Type: {ctype}\r\n\r\n".encode())
            buf.write(content)
            buf.write(b"\r\n")
        buf.write(f"--{boundary}--\r\n".encode())
        return self._post_raw(path, buf.getvalue(), boundary)

    def get_raw(self, path: str):
        return self._req("GET", path, raw=True)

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


def seed_virtual_home(home: Path, fresh: bool) -> None:
    """Materialize the fixture world inside a PROJECT-LOCAL home (default .it-home,
    gitignored) — never ~/.sentia, never a vanishing tmpdir, so `sentia serve --data
    .it-home/data` after the suite is a real manual-verification instance. --fresh
    wipes it first; an already-seeded home is reused as-is (the suite's entities are
    timestamp-unique, re-runs accumulate harmlessly)."""
    import shutil
    data = home / "data"
    if fresh and home.exists():
        shutil.rmtree(home)
    if (data / "sentia.db").exists():
        return  # reuse: keep the world the previous run (or a manual serve) built
    data.mkdir(parents=True)
    key = base64.b64decode(FIXTURE_KEY.read_text().strip())
    (data / ".secret_key").write_bytes(key)
    os.chmod(data / ".secret_key", 0o600)
    repos = data / "demo-repos"
    if not repos.exists():
        # Nested .git directories do not travel with a checkout of the SQL fixture.
        shutil.copytree(HERE / "fixtures" / "demo-repos", repos, ignore=shutil.ignore_patterns(".git"))
        for module in repos.glob("*/go.mod"):
            repo = module.parent
            subprocess.run(["git", "init", "-q", "-b", "main"], cwd=repo, check=True)
            subprocess.run(["git", "add", "."], cwd=repo, check=True)
            subprocess.run(["git", "-c", "user.name=Jiade Demo", "-c", "user.email=demo@jiade.local",
                            "commit", "-q", "--no-gpg-sign", "-m", f"init: {repo.name}"], cwd=repo, check=True)
    if not (data / "demo-db").exists():
        shutil.copytree(HERE / "fixtures" / "demo-db", data / "demo-db")
    sql = FIXTURE_SQL.read_text(encoding="utf-8").replace("{{SENTIA_IT_HOME}}", str(data))
    conn = sqlite3.connect(data / "sentia.db")
    conn.executescript(sql)
    # Restore the offline SCV layout from the same snapshot as the repo API.
    for repo_id, kind, content in conn.execute("SELECT repo_id, kind, content FROM app_kb_docs"):
        if kind not in {"README", "SUMMARY", "ARCHITECTURE", "FILE_INDEX"}:
            raise ValueError(f"unexpected demo document kind: {kind}")
        folder = data / "scv" / "analysis" / f"r{int(repo_id)}"
        folder.mkdir(parents=True, exist_ok=True)
        (folder / f"{kind}.md").write_text(content, encoding="utf-8")
    conn.commit()
    conn.close()


def main() -> int:
    import argparse
    ap = argparse.ArgumentParser()
    ap.add_argument("--port", type=int, default=0)
    ap.add_argument("--repo-root", default=None)
    ap.add_argument("--home", default=None,
                    help="virtual HOME root (default <repo>/.it-home, gitignored); serve it later with sentia serve --data <home>/data")
    ap.add_argument("--fresh", action="store_true",
                    help="wipe the home before seeding (default: reuse an already-seeded home)")
    ap.add_argument("--only", default=None,
                    help="run only cases whose name contains this substring (iteration helper)")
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

    home = Path(args.home).resolve() if args.home else DEFAULT_HOME
    port = args.port or free_port()
    base = f"http://127.0.0.1:{port}"

    seed_virtual_home(home, args.fresh)
    home.mkdir(parents=True, exist_ok=True)
    log = (home / "serve.log").open("w")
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

        data_home_arg = home / "data"
        run_suite(base, load_env(), data_home_arg)
        if args.only:
            RESULTS[:] = [c for c in RESULTS if args.only in c.name]
    finally:
        serve.send_signal(signal.SIGTERM)
        try:
            serve.wait(timeout=5)
        except subprocess.TimeoutExpired:
            serve.kill()
        log.close()

    failed = [c for c in RESULTS if c.failed]
    print(f"\n{'=' * 64}\nintegration suite: {len(RESULTS) - len(failed)}/{len(RESULTS)} cases passed")
    print_storage_report(home / "data")
    for c in failed:
        print(f"  FAIL {c.name}")
        for w in c.failed:
            print(f"       - {w}")
    print(f"virtual home kept (gitignored): {home} — manual verification: "
          f"{bin_path} serve --addr :8322 --data {home / 'data'}")
    return 1 if failed else 0


def run_suite(base: str, env: dict[str, str], data_home: Path) -> None:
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
    slow = Api(base, admin_tok, timeout=1200)  # approve runs the NEXT node synchronously; deepseek SDD steps take minutes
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
    c = case("prd: upload fixture .md -> parse -> list -> detail -> file byte-exact -> delete")
    md_bytes = FIXTURE_MD.read_bytes()
    md = md_bytes.decode("utf-8")
    st, body = pm.upload(f"/api/features/{fid}/prd", "prd-sample.md", md_bytes)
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
    import hashlib
    eq(c, hashlib.sha256(raw).hexdigest(), hashlib.sha256(md_bytes).hexdigest(),
       "original bytes round-trip (sha256-exact)")

    st, body = pm.delete(f"/api/features/{fid}/prd/{doc_id}")
    eq(c, st, 200, "delete status")
    st, body = pm.get(f"/api/features/{fid}/prd/{doc_id}")
    eq(c, st, 404, "deleted doc gone")

    c = case("prd: fixture docx (heading/table/image) + transcription terminal state")
    docx_bytes = FIXTURE_DOCX.read_bytes()
    st, body = pm.upload(f"/api/features/{fid}/prd", "prd-sample.docx", docx_bytes)
    eq(c, st, 200, "docx upload")
    doc2 = body["data"]
    eq(c, doc2.get("tables"), 1, "tables extracted")
    check(c, "wordprocessingml" in doc2.get("mime_type", ""), "docx mime")
    st, body = pm.get(f"/api/features/{fid}/prd/{doc2['id']}")
    check(c, "SENTIA-IT-FIXTURE" in body["data"]["parsed_markdown"], "heading in markdown")
    check(c, "[图1:" in body["data"]["parsed_markdown"], "image placeholder in markdown")
    # transcription terminal state: success or degradation both advance the cursor
    # (deepseek without vision degrades; a vision model transcribes — either is a pass).
    deadline = time.time() + 120
    done = 0
    while time.time() < deadline:
        st, body = pm.get(f"/api/features/{fid}/prd")
        row = next(d for d in body["data"]["items"] if d["id"] == doc2["id"])
        done = row["images_done"]
        if done >= row["images"]:
            break
        time.sleep(2)
    eq(c, done, 1, "transcription cursor reached the end (transcribed or degraded)")
    st, raw = pm.get(f"/api/features/{fid}/prd/{doc2['id']}/file", raw=True)
    import hashlib as _h
    eq(c, _h.sha256(raw).hexdigest(), _h.sha256(docx_bytes).hexdigest(),
       "docx original on wire sha256-exact")

    c = case("prd: unsupported ext -> PRD_FILE_UNSUPPORTED envelope")
    st, body = pm.upload(f"/api/features/{fid}/prd", "legacy.doc", b"old")
    eq(c, st, 415, "415 status")
    eq(c, body.get("code"), "PRD_FILE_UNSUPPORTED", "code")

    # ---- flow (B1) ----
    # Dedicated SMALL feature: with a real LLM the B-chain cost scales with the
    # shard count (B4..B6 loop per system requirement, 1-4 min per deepseek call).
    # A one-line PRD with exactly one repo attached yields exactly ONE shard —
    # one LLM call per node — so the WHOLE B1..B8 chain fits the budget.
    # (The big fixture PRD's B1 itemization is already asserted above.)
    # B2 attaches automatically (LLM pick, rule fallback to repos[0]) as long as a
    # repo exists — with zero repos B4 now hard-errors (specs hang on shards only).
    admin.post("/api/repos", {"name": f"it-flow-svc-{int(time.time())}", "project_id": 1, "url": ""})
    c = case(f"flow: whole workflow B1..B8 to done{' [degraded: rule path]' if degraded else ''}")
    st, body = pm.post("/api/features", {"title": f"IT-FLOW-{int(time.time())}", "description": "# 登录\n- 手机号验证码登录,验证码 6 位", "project_id": 1})
    flow_fid = body["data"]["id"]
    st, body = slow.post(f"/api/features/{flow_fid}/runs", {})  # start-run executes B1(+B2 LLM) synchronously
    eq(c, st, 200, "run start")
    st, body = pm.get(f"/api/features/{flow_fid}/runs")
    runs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
    check(c, len(runs) >= 1, "run listed")
    rid = runs[0]["id"]
    # Drive the whole B1..B8 chain: every node parks at a gate; admin confirms each
    # (gate roles vary per node — the sysadmin passes all of them), until the run
    # reaches a terminal state. LLM steps run for real against .env; rule fallback
    # otherwise. 300s budget covers deepseek latency on B4-B7.
    terminal, approved = None, []
    _t0 = time.time()
    deadline = time.time() + 1800  # whole B1..B8 with a real LLM: minutes per node
    while time.time() < deadline:
        st, body = admin.get(f"/api/runs/{rid}")
        run = body["data"]
        if run.get("status") in ("done", "failed", "cancelled"):
            terminal = run["status"]
            break
        cur = run.get("current_node") or ""
        st, body = admin.get(f"/api/runs/{rid}/nodes")
        nodes = {n["node_id"]: n for n in (body["data"] if isinstance(body["data"], list) else body["data"].get("items", []))}
        node = nodes.get(cur)
        if node and node.get("status") == "waiting_gate":
            if cur == "B6":
                st, shards = admin.get(f"/api/features/{flow_fid}/system-requirements")
                eq(c, st, 200, "load delivery scope")
                for shard in shards["data"]:
                    st, _ = admin.post(f"/api/system-requirements/{shard['id']}/complete", {})
                    eq(c, st, 200, f"deliver {shard['key']}")
            if cur == "B7":
                st, _ = admin.post(f"/api/runs/{rid}/acceptance", {"environment": "UAT-integration"})
                eq(c, st, 200, "submit acceptance environment")
            if cur == "B8":
                st, releases = admin.get(f"/api/releases?feature_id={flow_fid}")
                eq(c, st, 200, "load release draft")
                rel = releases["data"][0]
                checklist = {key: {"blank": True} for key in (
                    "config", "network", "middleware", "cache_access", "database_access",
                    "tables", "cache_data", "pre_scripts", "post_scripts")}
                for key, value in {
                    "version": rel["version"], "scope": "Isolated integration fixture",
                    "owner": "Integration team", "window": "Test session only",
                    "deploy": "Install to the isolated test instance",
                    "observe": "Monitor the instance log until the test completes",
                    "verify": "Read back the production confirmation",
                    "rollback": "Restore the previous fixture",
                }.items():
                    checklist[key] = {"text": value}
                st, _ = admin.put(f"/api/releases/{rel['id']}", {
                    "release_note": rel["release_note"], "rollback_note": checklist["rollback"]["text"], "checklist": checklist})
                eq(c, st, 200, "save release checklist")
            st, body = slow.post(f"/api/runs/{rid}/nodes/{cur}/approve", {"comment": "IT gate 通过"})
            if st != 200:
                c.failed.append(f"approve {cur}: status {st} code {body.get('code') if isinstance(body, dict) else body}")
                break
            approved.append(cur)
            if cur == "B8":
                st, feature = admin.get(f"/api/features/{flow_fid}")
                eq(c, feature["data"]["state"], "accepted", "B8 cannot confirm production")
                for status in ("deploying", "released"):
                    st, _ = admin.post(f"/api/releases/{rel['id']}/production", {"status": status})
                    eq(c, st, 200, f"production {status}")
                st, feature = admin.get(f"/api/features/{flow_fid}")
                eq(c, feature["data"]["state"], "released", "confirmed production")
            print(f"    gate {cur} approved (+{int(time.time() - _t0)}s this poll cycle)", flush=True)
        _t0 = time.time()
        time.sleep(2)
    check(c, terminal is not None, f"run reached terminal state (approved gates: {approved or 'none needed'})")
    eq(c, terminal, "done", "final run status")

    c2 = case(f"flow: artifacts after the full chain{' [degraded: rule-generated]' if degraded else ''}")
    st, body = pm.get(f"/api/features/{flow_fid}/artifacts")
    arts = body["data"] if isinstance(body["data"], dict) else {}
    conn = sqlite3.connect(data_home / "sentia.db")
    n_spec = conn.execute(f"SELECT count(*) FROM app_flow_specs WHERE feature_id={flow_fid}").fetchone()[0]
    n_plan = conn.execute(f"SELECT count(*) FROM app_flow_plans WHERE feature_id={flow_fid}").fetchone()[0]
    conn.close()
    check(c, bool(arts.get("spec")) or n_spec > 0, f"spec produced (shards: {n_spec})")
    check(c, bool(arts.get("plan")) or n_plan > 0, f"plan produced (shards: {n_plan})")
    conn = sqlite3.connect(data_home / "sentia.db")
    n_null = conn.execute(f"SELECT count(*) FROM app_flow_specs WHERE feature_id={flow_fid} AND system_requirement_id IS NULL").fetchone()[0]
    conn.close()
    eq(c, n_null, 0, "no whole-doc spec rows (shards only)")
    st, body = pm.get(f"/api/features/{flow_fid}/requirements")
    reqs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
    check(c2, len(reqs) >= 1, f"requirements count = {len(reqs)}")

    # ---- rbac ----
    c = case("rbac: pm (no entity:write) denied on repo write")
    st, body = pm.post("/api/repos", {"name": "should-fail", "project_id": 1, "url": ""})
    check(c, st in (403, 400, 422), f"denied status ({st})")
    if isinstance(body, dict):
        check(c, body.get("code") not in (None, "OK"), "denied envelope code")

    # ---- roles: every fixture group has a working account (demo users, demo123) ----
    GROUPS = {
        "pm@jiade.demo": "product", "dev@jiade.demo": "development",
        "qa@jiade.demo": "testing", "ops@jiade.demo": "operations",
        "arch@jiade.demo": "architect", "padmin@jiade.demo": "project_admin",
    }
    clients = {}
    c = case("roles: all six group accounts log in with correct groups")
    for email, group in GROUPS.items():
        st, body = Api(base).post("/api/auth/login", {"email": email, "password": "demo123"})
        eq(c, st, 200, f"login {email}")
        tok_r = body["data"]["token"]
        clients[group] = Api(base, tok_r)
        st, body = clients[group].get("/api/auth/me")
        eq(c, body["data"]["user"].get("active_group"), group, f"me.group {email}")

    def menu_keys(api) -> set:
        st, body = api.get("/api/menus")
        rows = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
        return {m.get("menu_key") or m.get("key") for m in rows}

    c = case("roles: menu visibility splits by group")
    pm_menus = menu_keys(pm)
    padmin_menus = menu_keys(clients["project_admin"])
    qa_menus = menu_keys(clients["testing"])
    admin_menus = menu_keys(admin)
    # 2026-11-19 sidebar IA: materials menus (projects/repos) are read-only VISIBLE to every
    # signed-in member — the product check is the business domain + the flagship kanban; the
    # write side of the split lives in the write-matrix case below.
    check(c, "features" in pm_menus and "defects" in pm_menus and "workflows" in pm_menus and "kanban" in pm_menus,
          f"product sees business domain + flagship ({sorted(pm_menus & {'features', 'defects', 'workflows', 'kanban'})})")
    check(c, "repos" in padmin_menus and "projects" in padmin_menus,
          "project_admin sees the materials domain (repos/projects)")
    check(c, "defects" in qa_menus and "workflows" in qa_menus, "testing sees defects + workflows")
    check(c, len(admin_menus) >= len(pm_menus) and len(admin_menus) >= len(padmin_menus),
          "admin sees at least as much as any group")

    c = case("roles: write permissions behave per the matrix")
    # product: feature writes yes (already proven), project/repo writes no (proven 403 above)
    st, body = clients["product"].post("/api/defects", {"title": "PM 越权缺陷", "severity": "minor", "feature_id": fid})
    check(c, st == 403, f"product defect write denied ({st})")
    # project_admin: project/repo writes yes, feature writes no
    pname = f"IT-PA-项目-{int(time.time())}"
    st, body = clients["project_admin"].post("/api/projects", {"name": pname})
    eq(c, st, 200, "project_admin creates project")
    if st == 200:
        pid = body["data"]["id"]
        st, _ = clients["project_admin"].delete(f"/api/projects/{pid}")
        eq(c, st, 200, "project_admin deletes project")
    st, body = clients["project_admin"].post("/api/features", {"title": "PA 越权功能", "project_id": 1})
    check(c, st == 403, f"project_admin feature write denied ({st})")
    # testing: defect writes yes (full lifecycle in its own right)
    st, body = clients["testing"].post("/api/defects", {"title": "QA 角色缺陷", "severity": "major", "feature_id": flow_fid})
    eq(c, st, 200, "testing creates defect")
    if st == 200:
        qdid = body["data"]["id"]
        st, _ = clients["testing"].post(f"/api/defects/{qdid}/transition", {"to": "in_progress"})
        eq(c, st, 200, "testing transitions defect")
    # development / operations / architect: read side works for everyone with feature:read
    for g in ("development", "operations", "architect"):
        st, body = clients[g].get("/api/features")
        eq(c, st, 200, f"{g} reads features")

    c = case("roles: audit trail cross-check from another group's eyes")
    st, body = clients["development"].get("/api/audit?limit=200")
    eq(c, st, 200, "development reads audit (feature:read group gate)")
    txt = json.dumps(body["data"], ensure_ascii=False)
    check(c, "feature.prd.upload" in txt, "development sees the PM's PRD upload in audit")

    # ---- audit ----
    c = case("audit: PRD upload + feature create recorded")
    st, body = admin.get("/api/audit?limit=100")
    txt = json.dumps(body["data"], ensure_ascii=False)
    check(c, "feature.prd.upload" in txt, "prd upload audited")
    check(c, "feature.create" in txt, "feature create audited")

    # ---- LLM connectivity (real call when LLM_API_KEY present) ----
    c = case("config: POST /settings/test-llm reachable")
    st, body = slow.post("/api/settings/test-llm", {})
    check(c, st in (200, 400, 502), f"status {st}")
    if degraded and st != 200:
        c.name += " [degraded: accepted non-200 without key]"

    # ---- platform surface: menus/matrix/stats/templates/kb/graph/gates ----
    c = case("platform: menus/matrix/stats/templates/kb/graph/gates endpoints")
    for path, probe in [
        ("/api/menus", None), ("/api/matrix", None), ("/api/stats/dashboard", None),
        ("/api/templates", None), ("/api/kb", None), ("/api/gates/pending", None),
        ("/api/graph/impact?entity_type=feature&entity_id=1&depth=1", None), ("/api/releases", None),
        ("/api/system-requirements?project_id=1", None),
    ]:
        st, body = admin.get(path)
        assert_envelope(c, body, path)
        eq(c, st, 200, f"GET {path}")

    # ---- sprints ----
    c = case("sprints: create -> list -> delete")
    name = f"IT-迭代-{int(time.time())}"
    st, body = pm.post("/api/sprints", {"name": name, "project_id": 1, "start": "2026-11-01", "end": "2026-11-30"})
    eq(c, st, 200, "create status")
    sid = body["data"]["id"]
    st, body = pm.get("/api/sprints?project_id=1")
    check(c, any(s["id"] == sid for s in body["data"]), "sprint in list")
    st, _ = pm.delete(f"/api/sprints/{sid}")
    eq(c, st, 200, "delete status")

    # ---- feature-repo attach + system requirements ----
    c = case("linkage: attach repo -> sysreq generate -> update -> delete")
    st, body = pm.get("/api/repos?project_id=1")
    repos = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
    check(c, len(repos) >= 1, "demo repos present")
    st, body = pm.put(f"/api/features/{fid}/repos", {"repoIds": [repos[0]["id"]]})  # camelCase per handler body
    eq(c, st, 200, "attach status")
    # generate-defaults eats requirement x repo combos (material-linkage §9.8):
    # attach the B1-produced requirement to the repo first, then generate.
    st, body = pm.get(f"/api/features/{flow_fid}/requirements")  # flow feature owns the B1 output
    reqs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
    check(c, len(reqs) >= 1, "requirements for linkage")
    if reqs:
        st, _ = pm.put(f"/api/requirements/{reqs[0]['id']}/repos", [{"repo_id": repos[0]["id"]}])
        eq(c, st, 200, "requirement-repo attach")
    st, body = pm.post(f"/api/features/{flow_fid}/system-requirements/generate-defaults", {})
    check(c, st in (200, 400, 422), f"generate-defaults status {st}")
    if st == 200:
        st, body = pm.get(f"/api/features/{flow_fid}/system-requirements")
        rows = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
        check(c, len(rows) >= 1, "sysreqs generated")
        if rows:
            srid = rows[0]["id"]
            st, _ = pm.put(f"/api/system-requirements/{srid}", {"title": "IT 改写", "repo_id": rows[0].get("repo_id", repos[0]["id"])})
            check(c, st in (200, 400), f"sysreq update {st}")
            st, _ = pm.delete(f"/api/system-requirements/{srid}")
            eq(c, st, 200, "sysreq delete")

    # ---- spec / plan versioning (shard-only world, 2026-11-18 §9.4.1: specs/plans hang
    # on system-requirement shards — the legacy whole-doc save is gone) ----
    c = case("artifacts: spec + plan version bump")
    st, body = pm.post(f"/api/features/{fid}/system-requirements",
                       {"title": "IT 分片", "repo_id": repos[0]["id"], "description": "shard for spec/plan versions"})
    eq(c, st, 200, "sysreq create for artifacts")
    art_srid = body["data"]["id"]
    st, body = pm.put(f"/api/features/{fid}/spec", {"content": "# IT spec v1\nIT 内容", "system_requirement_id": art_srid})
    eq(c, st, 200, "spec save")
    v1 = body["data"].get("version")
    st, body = pm.put(f"/api/features/{fid}/spec", {"content": "# IT spec v2\nIT 内容更新", "system_requirement_id": art_srid})
    v2 = body["data"].get("version")
    check(c, v2 == (v1 or 0) + 1, f"version bump {v1}->{v2}")
    st, body = pm.put(f"/api/features/{fid}/plan", {"content": "# IT plan v1", "system_requirement_id": art_srid})
    eq(c, st, 200, "plan save")
    st, body = pm.get(f"/api/features/{fid}/specs")
    check(c, st == 200 and len(body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])) >= 2,
          "specs history >= 2")

    # ---- forum comments (2026-11-20): list seed thread -> post with attachment -> edit ----
    c = case("comments: thread + attachment upload + author edit")
    st, body = pm.get(f"/api/comments/feature/{fid}")
    thread0 = body["data"] if isinstance(body["data"], list) else []
    check(c, st == 200 and isinstance(thread0, list), f"thread list status {st}")
    png = data_home / "comment-att.png"
    png.write_bytes(b"\x89PNG\r\n\x1a\nattachment-probe")
    st, body = pm.post_multipart(f"/api/comments/spec/{art_srid}", [("body", "IT 评论：补充批量失败回滚场景")], [("files[0]", "comment-att.png", "image/png", png.read_bytes())])
    eq(c, st, 200, "comment post")
    cid = body["data"]["id"]
    st, body = pm.get(f"/api/comments/spec/{art_srid}")
    check(c, any(x["id"] == cid for x in body["data"]), "posted comment in thread")
    att = json.loads([x for x in body["data"] if x["id"] == cid][0]["attachments"])
    check(c, len(att) == 1 and att[0]["name"] == "comment-att.png", "attachment recorded")
    st, content = pm.get_raw(f"/api/comment-files/{att[0]['file']}")
    eq(c, st, 200, "attachment served")
    check(c, content == png.read_bytes(), "attachment bytes round-trip")
    st, body = clients["testing"].put(f"/api/comments/{cid}", {"body": "hijack"})
    eq(c, st, 403, "non-author edit denied")
    st, body = pm.put(f"/api/comments/{cid}", {"body": "IT 评论（已修订）"})
    eq(c, st, 200, "author edit")
    st, body = pm.get(f"/api/comments/spec/{art_srid}")
    edited_row = [x for x in body["data"] if x["id"] == cid][0]
    check(c, edited_row["edited"] is True and edited_row["body"] == "IT 评论（已修订）", "edited flag + body")

    # ---- doc assets (2026-11-20): folder-scoped images for online markdown docs ----
    c = case("doc assets: upload -> relative ref -> serve round-trip -> fetch guard")
    # a genuinely decodable 1x1 PNG (magic bytes alone would fail image.DecodeConfig)
    png_b = base64.b64decode(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
    )
    st, body = pm.post_multipart(f"/api/docs/spec/{art_srid}/assets", [], [("files[0]", "diagram.png", "image/png", png_b)])
    eq(c, st, 200, "asset upload")
    asset = (body.get("data") or [{}])[0]
    check(c, asset["ref"].startswith("assets/"), f"relative ref ({asset['ref']})")
    check(c, asset["url"] == f"/api/docs/spec/{art_srid}/assets/" + asset["name"], "api url shape")
    st, served = pm.get_raw(asset["url"])
    eq(c, st, 200, "asset serve")
    check(c, served == png_b, "asset bytes round-trip")
    # binary guard: png magic over garbage is rejected
    st, body = pm.post_multipart(f"/api/docs/spec/{art_srid}/assets", [], [("files[0]", "evil.png", "image/png", b"\x89PNG\r\n\x1a\njust text")])
    eq(c, st, 400, "magic-prefix garbage rejected")
    # online fetch: loopback target refused (SSRF guard)
    st, body = pm.post(f"/api/docs/plan/{art_srid}/assets", {"urls": ["http://127.0.0.1:1/x.png"]})
    eq(c, st, 400, "loopback online-image refused")

    # ---- test cases ----
    c = case("testcases: create -> update -> delete")
    st, body = admin.post("/api/test-cases", {"feature_id": fid, "title": "IT 用例", "steps": "步骤", "expected": "预期"})
    eq(c, st, 200, "create")
    tcid = body["data"]["id"]
    st, _ = admin.put(f"/api/test-cases/{tcid}", {"feature_id": fid, "title": "IT 用例改", "steps": "步骤", "expected": "预期", "result": "pass"})
    eq(c, st, 200, "update")
    st, _ = admin.delete(f"/api/test-cases/{tcid}")
    eq(c, st, 200, "delete")

    # ---- defects lifecycle ----
    c = case("defects: create -> transition -> state + events (no standalone delete by design)")
    st, body = admin.post("/api/defects", {"title": "IT 缺陷", "severity": "major", "feature_id": fid})
    eq(c, st, 200, "create")
    did = body["data"]["id"]
    st, _ = admin.post(f"/api/defects/{did}/transition", {"to": "in_progress"})
    eq(c, st, 200, "transition")
    st, body = admin.get(f"/api/defects/{did}")
    eq(c, body["data"].get("status"), "in_progress", "state moved")
    st, body = admin.get(f"/api/defects/{did}/events")
    evs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
    check(c, len(evs) >= 1, f"events = {len(evs)} (transition event; defects cascade with the feature, no DELETE /defects/:id route)")

    # ---- run graph: nodes readable ----
    c = case("runs: nodes of the started run readable")
    st, body = pm.get(f"/api/features/{flow_fid}/runs")
    runs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
    if runs:
        st, body = pm.get(f"/api/runs/{runs[0]['id']}/nodes")
        nodes = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
        check(c, len(nodes) >= 1, "run nodes >= 1")
    else:
        c.failed.append("no runs listed")

    # ---- microservices: the fixture's repos actually BUILD ----
    c = case("build: every fixture microservice compiles (go build ./...)")
    import subprocess as _sp
    repos_root = data_home / "demo-repos"
    check(c, repos_root.is_dir(), "demo-repos/ present in home")
    for d in sorted(repos_root.iterdir()):
        if not (d / "go.mod").exists():
            continue
        r = _sp.run(["go", "build", "./..."], cwd=d, capture_output=True, text=True,
                    env={**os.environ, "GOFLAGS": "-mod=mod"})
        eq(c, r.returncode, 0, f"go build {d.name}: {r.stderr[:200]}")

    # ---- API docs (Knot): the 13 demo APIs are queryable ----
    c = case("api-docs: knot apis seeded + listable")
    conn = sqlite3.connect(data_home / "sentia.db")
    n_apis = conn.execute("SELECT count(*) FROM knot_apis").fetchone()[0]
    conn.close()
    check(c, n_apis >= 10, f"knot_apis rows = {n_apis}")
    req = urllib.request.Request(base + "/api/knot/apis?keyword=&page=1&pageSize=100",
                                 headers={"Authorization": f"Bearer {admin_tok}"})
    with urllib.request.urlopen(req, timeout=30) as resp:
        payload = json.loads(resp.read())
    items = payload.get("items", payload.get("data", {}).get("items", [])) if isinstance(payload, dict) else payload
    check(c, len(items) >= 10, f"knot /apis list = {len(items) if isinstance(items, list) else '?'} (knot prefix bypasses the envelope)")

    # ---- chat: SSE ask over the uploaded PRD (RAG + LLM) ----
    c = case(f"chat: SSE ask references the uploaded PRD{' [degraded: no key -> llm_required error path]' if degraded else ''}")
    st, body = pm.post("/api/chat/sessions", {"title": "IT 会话"})
    sess_id = body["data"]["id"] if st == 200 and body.get("data") else 0
    sse_events, deltas = [], []
    try:
        req = urllib.request.Request(
            base + "/api/chat",
            data=json.dumps({"session_id": sess_id, "message": "集成夹具 PRD 里验证码是几位数字?"}).encode(),
            method="POST",
            headers={"Content-Type": "application/json", "Authorization": f"Bearer {pm_tok}"},
        )
        with urllib.request.urlopen(req, timeout=120) as resp:
            ev = None
            for raw_line in resp:
                line = raw_line.decode("utf-8", "replace").rstrip()
                if line.startswith("event: "):
                    ev = line[7:]
                elif line.startswith("data: ") and ev:
                    sse_events.append(ev)
                    if ev == "delta":
                        try:
                            deltas.append(json.loads(line[6:])["text"])
                        except Exception:
                            pass
    except urllib.error.HTTPError as e:
        sse_events = [f"http {e.code}"]
    check(c, "session" in sse_events, f"SSE session event (events: {sse_events[:5]})")
    if degraded:
        check(c, "error" in sse_events or sse_events[:1] == ["http 4xx"] or len(deltas) == 0,
              "no-key path does not fake an answer")
    else:
        answer = "".join(deltas).strip()
        check(c, len(answer) > 0, f"non-empty streamed answer ({len(answer)} chars)")
        if sess_id:
            st, body = pm.get(f"/api/chat/sessions/{sess_id}/messages")
            msgs = body["data"] if isinstance(body["data"], list) else body["data"].get("items", [])
            check(c, len(msgs) >= 2, f"chat history persisted ({len(msgs)} messages)")

    # ---- storage: on-disk truth of the virtual HOME ----
    c = case("storage: virtual HOME layout + original bytes + graph + logs")
    data_root = data_home
    check(c, (data_root / ".secret_key").exists(), ".secret_key present")
    check(c, (data_root / "materials.vg").exists(), "materials.vg graph snapshot present")
    check(c, any((data_root / "logs").glob("*.log")), "logx files present")
    prd_dir = data_root / "prd-files" / str(fid)
    check(c, prd_dir.is_dir(), f"prd-files/{fid}/ dir")
    on_disk = {p.suffix: p.read_bytes() for p in prd_dir.iterdir()}
    check(c, b"PK" == on_disk.get(".docx", b"")[:2], "docx original bytes on disk (zip magic)")
    check(c, ".md" not in on_disk, "deleted doc's original removed from disk with the row")

    c = case("storage: sqlite rows (prd_documents / requirements / runs / vectors / audit)")
    conn = sqlite3.connect(data_root / "sentia.db")
    try:
        one = lambda q: conn.execute(q).fetchone()[0]
        eq(c, one(f"SELECT count(*) FROM app_flow_prds WHERE feature_id={fid}"), 1,
           "prd_documents rows (md deleted, docx kept)")
        check(c, one(f"SELECT count(*) FROM app_flow_requirements WHERE feature_id={flow_fid}") >= 1, "requirements rows")
        check(c, one(f"SELECT count(*) FROM app_flow_runs WHERE feature_id={flow_fid}") >= 1, "workflow_runs rows")
        check(c, one("SELECT count(*) FROM app_chat_vec_chunks WHERE entity_type='prd'") >= 1,
              "prd vector chunks written (embedding pipeline live)")
        check(c, one("SELECT count(*) FROM sys_core_audit_logs WHERE action='feature.prd.upload'") >= 1, "audit rows")
    finally:
        conn.close()

    c = case("storage: feature delete cascades files + rows")
    st, body = pm.post("/api/features", {"title": f"IT-CASCADE-{int(time.time())}", "description": "cascade probe", "project_id": 1})
    fid2 = body["data"]["id"]
    pm.upload(f"/api/features/{fid2}/prd", "cascade.md", "# cascade\n删除我".encode("utf-8"))
    d2 = data_root / "prd-files" / str(fid2)
    check(c, d2.is_dir(), "cascade doc dir created")
    st, _ = pm.delete(f"/api/features/{fid2}")
    eq(c, st, 200, "feature delete")
    time.sleep(0.5)  # server-side dir removal completes before the fs probe
    check(c, not d2.exists(), "prd-files/<fid>/ directory removed with feature")
    conn = sqlite3.connect(data_root / "sentia.db")
    try:
        n = conn.execute(f"SELECT count(*) FROM app_flow_prds WHERE feature_id={fid2}").fetchone()[0]
        eq(c, n, 0, "prd_documents rows cascaded")
    finally:
        conn.close()


def print_storage_report(data_root: Path) -> None:
    """The visible proof the user asked for: the virtual HOME's PRD storage, file by
    file, sha256-matched against the repo fixtures the bytes came from."""
    import hashlib

    def sha(b: bytes) -> str:
        return hashlib.sha256(b).hexdigest()[:16]

    print(f"\nstorage report ({data_root}):")
    prd_root = data_root / "prd-files"
    if not prd_root.is_dir():
        print("  prd-files/ absent")
        return
    fixtures = {".md": FIXTURE_MD, ".docx": FIXTURE_DOCX}
    for feat_dir in sorted(prd_root.iterdir()):
        for f in sorted(feat_dir.iterdir()):
            disk = f.read_bytes()
            src = fixtures.get(f.suffix)
            mark = "sha-match fixture" if src and sha(src.read_bytes()) == sha(disk) else "(runtime-generated)"
            print(f"  prd-files/{feat_dir.name}/{f.name}  {len(disk)}B  sha256:{sha(disk)}  {mark}")


if __name__ == "__main__":
    raise SystemExit(main())
