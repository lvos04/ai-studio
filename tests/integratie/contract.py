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
        selected = result["default"]
    typ = msg["type"]
    if typ not in selected["content"]:
        errors[name + " · inhoudstype"] += 1
    elif typ == "application/json":
        checkname = name + (" antwoord" if code.startswith("2") else " weigering")
        if "reply" not in msg:
            skipped[checkname] += 1
        else:
            validate(checkname, selected["content"][typ]["schema"], msg["reply"])


def specification():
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
