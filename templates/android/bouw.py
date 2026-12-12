#!/usr/bin/env python3
"""Bouw twee offline APK's met dezelfde tijdelijke testsleutel."""
from pathlib import Path
import hashlib
import os
import secrets
import subprocess as sp
import tempfile
import zipfile

root = Path(os.environ["KETEN"]).resolve()
sdk = Path(os.environ["ANDROID_HOME"]).resolve()
source = Path(__file__).resolve().parent
tools = sdk / "build-tools/36.0.0"
jar = sdk / "platforms/android-35/android.jar"
out = root / "android"


def run(*args, cwd):
    r = sp.run(args, cwd=cwd, stdin=sp.DEVNULL, capture_output=True, timeout=90)
    if r.returncode:
        # Geen persoonlijke paden, sleutels of omgevingsgegevens in de uitvoer.
        print("Bouwstap", Path(args[0]).name, "exitcode", r.returncode)
        for raw in r.stderr.decode(errors="replace").splitlines()[:8]:
            if raw.lower().startswith("picked up"):
                continue
            print(raw.replace(str(root), "keten").replace(str(source), "bron").replace(str(sdk), "SDK")[:180])
        raise SystemExit(1)
    return r.stdout.decode()


def build(path):
    classes = path / "classes"
    classes.mkdir()
    dex = path / "dex"
    dex.mkdir()
    key = path / "lokaal.p12"
    pw = path / "toegang"
    pw.write_text(secrets.token_urlsafe(27))
    run("javac", "-encoding", "UTF-8", "-g:none", "-source", "8", "-target", "8",
        "-bootclasspath", jar, "-d", classes, source / "MainActivity.java", cwd=path)
    run(tools / "d8", "--release", "--lib", jar, "--min-api", "26", "--output", dex,
        *sorted(classes.rglob("*.class")), cwd=path)
    run("keytool", "-genkeypair", "-alias", "proef", "-keyalg", "RSA", "-keysize", "3072",
        "-validity", "30", "-storetype", "PKCS12", "-dname", "CN=LDS lokale bouwproef",
        "-keystore", key, "-storepass:file", pw, cwd=path)
    for version in (1, 2):
        part = path / "basis.apk"
        run(tools / "aapt2", "link", "-o", part, "-I", jar, "--manifest", source / "AndroidManifest.xml",
            "--version-code", str(version), "--version-name", f"0.1.{version}", cwd=path)
        with zipfile.ZipFile(part, "a") as z:
            z.writestr(zipfile.ZipInfo("classes.dex"), (dex / "classes.dex").read_bytes())
        aligned = path / "uitgelijnd.apk"
        run(tools / "zipalign", "-f", "-P", "16", "4", part, aligned, cwd=path)
        signed = path / f"proef-{version}.apk"
        run(tools / "apksigner", "sign", "--ks", key, "--ks-pass", "file:" + str(pw),
            "--v4-signing-enabled", "false", "--out", signed, aligned, cwd=path)
        run(tools / "apksigner", "verify", "--verbose", signed, cwd=path)
        run(tools / "zipalign", "-c", "-P", "16", "4", signed, cwd=path)
        fields = run(tools / "aapt2", "dump", "badging", signed, cwd=path)
        if "local.lds.proef" not in fields or "uses-permission:" in fields or f"versionCode='{version}'" not in fields:
            raise RuntimeError("Verkeerd Android-contract")
        target = out / signed.name
        signed.replace(target)
        print(f"Android 0.1.{version} · uitlijning, handtekening en rechten gecontroleerd · SHA-256",
              hashlib.sha256(target.read_bytes()).hexdigest())


if __name__ == "__main__":
    os.umask(0o077)
    out.mkdir(exist_ok=True)
    env = os.environ
    env["JAVA_TOOL_OPTIONS"] = (f"-Duser.home={root}/home -Djava.io.tmpdir={root}/tmp "
                                "-XX:ActiveProcessorCount=2 -XX:-UsePerfData -Xmx512m")
    env["ANDROID_USER_HOME"] = str(root / "home/android")
    with tempfile.TemporaryDirectory(dir=root / "tmp") as work:
        build(Path(work))
    print("Beide pakketten gecontroleerd en de tijdelijke testsleutel verwijderd")
