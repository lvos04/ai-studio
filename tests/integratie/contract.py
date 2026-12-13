#!/usr/bin/env python3
"""Valideer waargenomen HTTP-berichten in het geheugen. Bewaar geen invoer of sessies."""

from collections import Counter
import json
from pathlib import Path
import re
import sys
import warnings

from jsonschema import Draft202012Validator

base = Path(__file__).resolve().parents[2] / "packages" / "contracts"
api = json.loads((base / "openapi.json").read_text())
routes = {
    (method.upper(), path): op
    for path, methods in api["paths"].items()
    for method, op in methods.items()
}
patterns = [
    (m, path, re.compile(re.escape(path).replace(r"\{id\}", r"[^/]+")))
    for m, path in routes
]
errors = Counter()
observed = Counter()
validated = Counter()
skipped = Counter()
cache = {}


def validate(name, schema, data):
    if name not in cache:
        cache[name] = Draft202012Validator({"components": api["components"], **schema})
    for issue in cache[name].iter_errors(data):
        # Alleen bekende schemanamen en het type afwijking opnemen.
        errors[name + " · " + str(issue.validator)] += 1
        return
    validated[name] += 1


def response(msg):
    method, path = msg["method"], msg["path"]
    match = next(
        (p for m, p, pattern in patterns if m == method and pattern.fullmatch(path)),
        None,
    )
    if not match:
        errors["Bewerking ontbreekt"] += 1
        return
    name = method + " " + match
    code = str(msg["status"])
    observed[name + " " + code] += 1
    op = routes[(method, match)]
    result = op["responses"]
    if code.startswith("2"):
        if code not in result:
            errors[name + " · status"] += 1
            return
        for param in op.get("parameters", []):
            if (
                param.get("in") == "header"
                and param.get("required")
                and param["name"].lower() not in msg["headers"]
            ):
                errors[name + " · verplichte kop ontbreekt"] += 1
        if (
            any("csrf" in role for role in op["security"])
            and "x-lds-csrf" not in msg["headers"]
        ):
            errors[name + " · CSRF"] += 1
        if "requestBody" in op:
            validate(
                name + " invoer",
                op["requestBody"]["content"]["application/json"]["schema"],
                msg["body"],
            )
        selected = result[code]
    else:
        selected = result.get(code, result["default"])
    typ = msg["type"]
    if typ not in selected["content"]:
        errors[name + " · inhoudstype"] += 1
    elif typ == "application/json":
        checkname = name + (" antwoord" if code.startswith("2") else " weigering " + code)
        if "reply" not in msg:
            skipped[checkname] += 1
        else:
            validate(checkname, selected["content"][typ]["schema"], msg["reply"])


def foutantwoorden():
    weigering = {
        "code": "unauthorized", "message": "Geweigerd",
        "trace_id": "00000000-0000-4000-8000-000000000000",
        "details": {"reason": "not_linked"},
    }
    storing = {"status": "unavailable", "version": "proef"}
    gevallen = [
        ("/connector/v1/discover", 401, weigering),
        ("/connector/v1/hub-link/unlink", 503, {
            "code": "replay_check_unavailable", "message": "Geweigerd",
            "trace_id": weigering["trace_id"],
        }),
        ("/healthz", 503, {"status": "DATABASE_UNAVAILABLE"}),
        ("/readyz", 503, storing),
        ("/lifecycle/v1/status", 503, {
            **storing, "app_id": "ai-studio", "contract_version": "1.5",
            "observed_at": "2026-01-01T00:00:00Z", "reason_code": "database",
            "portal": "/", "capabilities": ["web", "read"],
            "last_error": {"code": "koppelstatus_onleesbaar"},
        }),
        ("/v1/integrations/status", 401, {"error": "Geweigerd"}),
    ]
    for path, code, reply in gevallen:
        method = "POST" if path.endswith("/unlink") else "GET"
        response(dict(method=method, path=path, status=code, type="application/json", reply=reply))
        entry = routes[method, path]["responses"][str(code)]
        schema = entry["content"]["application/json"]["schema"]
        check = Draft202012Validator({"components": api["components"], **schema})
        if check.is_valid({**reply, "onverwacht": True}) or check.is_valid({}):
            raise SystemExit("Te ruim foutschema voor " + path)
    if errors:
        raise SystemExit("Onjuiste foutschema’s " + str(errors))
    print("Zes foutantwoorden met HTTP 401 en 503 en hun negatieve controles getoetst")


def specification():
    foutantwoorden()
    for path in base.glob("*.schema.json"):
        Draft202012Validator.check_schema(json.loads(path.read_text()))
    for tool in json.loads((base / "tools.json").read_text())["tools"]:
        Draft202012Validator.check_schema(tool["inputSchema"])
    if "--openapi" in sys.argv:
        from openapi_spec_validator import validate as validate_doc

        validate_doc(api)
    print(
        f"{len(routes)} HTTP-bewerkingen, twee objectschema’s en negen gereedschappen gecontroleerd"
    )


if __name__ == "__main__":
    if "--schema" in sys.argv:
        specification()
    else:
        warnings.simplefilter("ignore")
        for raw in sys.stdin.buffer:
            try:
                response(json.loads(raw))
            except Exception:
                errors["Onleesbare meting"] += 1
        print(
            json.dumps(
                {
                    "routes": observed,
                    "gevalideerd": validated,
                    "niet_gecontroleerd": skipped,
                    "afwijkingen": errors,
                },
                sort_keys=True,
            )
        )
        sys.exit(1 if errors else 0)
