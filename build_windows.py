#!/usr/bin/env python3
"""Build an unsigned DBX Portainer Windows x64 plugin using local Go."""
import hashlib
import json
import os
import re
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile

root = Path(__file__).resolve().parent
backend = root / "backend"
manifest = json.loads((root / "manifest.json").read_text(encoding="utf-8"))
assert re.fullmatch(r"\d+\.\d+\.\d+", manifest["version"])
assert re.search(r'pluginVersion\s*=\s*"([^"]+)"', (backend / "main.go").read_text(encoding="utf-8")).group(1) == manifest["version"]

def run(args, cwd=None, env=None):
    print(">", " ".join(map(str, args)), flush=True)
    subprocess.run(list(map(str, args)), cwd=cwd, env=env, check=True)

def digest(data):
    return hashlib.sha256(data).hexdigest()

def json_bytes(obj):
    return (json.dumps(obj, indent=2, ensure_ascii=False) + "\n").encode("utf-8")

def main():
    go = shutil.which("go")
    if not go:
        raise SystemExit("Go 1.22+ is required: winget install GoLang.Go")
    run([go, "version"])
    # Both modules are local; no downloading unreviewed Go dependencies.
    env = dict(os.environ, GOPROXY="off", GOSUMDB="off", GOTOOLCHAIN="local", GOWORK="off")
    gofmt = shutil.which("gofmt")
    if gofmt:
        run([gofmt, "-w", backend / "main.go", backend / "login.go", backend / "login_test.go", backend / "readonly_resources.go", backend / "stacks.go", backend / "stacks_test.go", backend / "container_routing.go", backend / "container_routing_test.go", backend / "logs.go", backend / "connection_check.go", backend / "connection_check_test.go", backend / "stack_editor.go", backend / "stack_editor_test.go", backend / "stack_services.go", backend / "stack_services_test.go", backend / "container_actions.go", backend / "container_actions_test.go"])
    run([go, "test", "./..."], cwd=backend, env=env)
    run([go, "vet", "./..."], cwd=backend, env=env)
    node = shutil.which("node")
    if node:
        run([node, "--check", root / "ui/app.js"])
        run([node, "--check", root / "ui/stack_ui.js"])
        run([node, "--check", root / "ui/container_actions.js"])
        run([node, root / "tools/verify-manifest.mjs"])
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "dbx-plugin-portainer.exe"
        win_env = dict(env, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")
        run([go, "build", "-trimpath", "-ldflags=-s -w", "-o", binary, "."], cwd=backend, env=win_env)
        exe = binary.read_bytes()
        if exe[:2] != b"MZ":
            raise RuntimeError("Not a Windows PE executable")
        m = json.loads(json.dumps(manifest))
        rel = "bin/windows-x64/dbx-plugin-portainer.exe"
        m["entrypoints"]["backend"]["executable"] = rel
        files = {"manifest.json": json_bytes(m), rel: exe}
        for directory in ("assets", "ui"):
            for p in sorted((root / directory).rglob("*")):
                if p.is_symlink():
                    raise RuntimeError("Unexpected symlink: " + str(p))
                if p.is_file():
                    files[p.relative_to(root).as_posix()] = p.read_bytes()
        for name in ("LICENSE", "THIRD_PARTY_NOTICES.md"):
            files[name] = (root / name).read_bytes()
        files["checksums.json"] = json_bytes({"algorithm": "sha256", "files": {n: digest(b) for n, b in files.items()}})
        output = root / "dist"
        output.mkdir(exist_ok=True)
        path = output / (m["id"] + "-" + m["version"] + "-windows-x64.dbxp")
        temp = path.with_suffix(".tmp")
        with zipfile.ZipFile(temp, "w", zipfile.ZIP_DEFLATED, compresslevel=6) as z:
            for n, b in sorted(files.items()):
                z.writestr(n, b)
        with zipfile.ZipFile(temp) as z:
            assert not z.testzip()
            assert json.loads(z.read("checksums.json"))["files"] == {n: digest(z.read(n)) for n in z.namelist() if n != "checksums.json"}
        temp.replace(path)
        print("Unsigned Windows package:", path)
        print("SHA-256:", digest(path.read_bytes()))

if __name__ == "__main__":
    main()
