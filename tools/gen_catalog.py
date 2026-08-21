#!/usr/bin/env python3
"""Generate catalog.json from the kie.ai docs.

Every market model page embeds an OpenAPI spec with the exact `input` schema,
so the model list is derived, never hand-maintained. Chat models are skipped:
they are an OpenAI-compatible chat endpoint, not a generation task.

    uv run --with pyyaml tools/gen_catalog.py            # writes catalog.json
    uv run --with pyyaml tools/gen_catalog.py --out x.json
"""

import argparse
import json
import re
import sys
import time
import urllib.request
from concurrent.futures import ThreadPoolExecutor

import yaml

LLMS_TXT = "https://docs.kie.ai/llms.txt"
UNIFIED_ENDPOINT = "/api/v1/jobs/createTask"

# "- Image    Models > Google [Google - Nano Banana](https://...md): desc"
ENTRY_RE = re.compile(r"^- (?P<cat>[^\[]*?)\s*\[(?P<title>[^\]]*)\]\((?P<url>[^)]+)\):\s*(?P<desc>.*)$")
YAML_BLOCK_RE = re.compile(r"```yaml\n(.*?)\n```", re.S)

KINDS = {"image": "image", "video": "video", "music": "music"}


def fetch(url: str, attempts: int = 3) -> str:
    for i in range(attempts):
        try:
            with urllib.request.urlopen(url, timeout=60) as r:
                return r.read().decode("utf-8", "replace")
        except Exception:
            if i == attempts - 1:
                raise
            time.sleep(1 + i)
    raise RuntimeError("unreachable")


def classify(category: str):
    """-> (kind, vendor) or None when the category is not a generation model."""
    head = category.strip()
    if head.lower().startswith("chat"):
        return None
    parts = [p.strip() for p in head.split(">")]
    first = parts[0].lower().replace("models", "").strip()
    kind = KINDS.get(first)
    if kind is None:
        return None
    vendor = parts[1] if len(parts) > 1 else parts[0]
    return kind, vendor


def parse_index(text: str):
    entries, seen = [], set()
    for line in text.splitlines():
        m = ENTRY_RE.match(line)
        if not m:
            continue
        url = m.group("url")
        if "/cn/" in url or url in seen:
            continue
        kind_vendor = classify(m.group("cat"))
        if kind_vendor is None:
            continue
        seen.add(url)
        entries.append({
            "url": url,
            "title": m.group("title").strip(),
            "desc": m.group("desc").strip(),
            "kind": kind_vendor[0],
            "vendor": kind_vendor[1],
        })
    return entries


def deref(node, spec):
    """Resolve a local $ref one level; docs only use #/components/schemas/*."""
    if isinstance(node, dict) and "$ref" in node:
        path = node["$ref"].lstrip("#/").split("/")
        target = spec
        for step in path:
            target = target.get(step, {}) if isinstance(target, dict) else {}
        merged = dict(target)
        merged.update({k: v for k, v in node.items() if k != "$ref"})
        return merged
    return node


def clean(text):
    if not isinstance(text, str):
        return text
    return " ".join(text.split())


def build_param(name, schema, spec):
    schema = deref(schema, spec) or {}
    param = {"name": name, "type": schema.get("type", "string")}
    if schema.get("description"):
        param["desc"] = clean(schema["description"])[:400]
    for key in ("enum", "default", "minimum", "maximum", "maxLength"):
        if key in schema:
            param[key] = schema[key]
    examples = schema.get("examples")
    if isinstance(examples, list) and examples:
        param["example"] = clean(examples[0])
    if schema.get("deprecated"):
        param["deprecated"] = True
    if schema.get("type") == "array" and isinstance(schema.get("items"), dict):
        param["items"] = deref(schema["items"], spec).get("type", "string")
    return param


def ordered_names(schema):
    """Doc order when the docs provide it, alphabetical otherwise."""
    props = schema.get("properties") or {}
    order = [n for n in (schema.get("x-apidog-orders") or []) if n in props]
    return order + sorted(n for n in props if n not in order)


def body_schema(op, spec):
    body = (((op.get("requestBody") or {}).get("content") or {})
            .get("application/json") or {}).get("schema") or {}
    return deref(body, spec)


def parse_page(entry):
    """-> the createTask operations documented on one page."""
    try:
        page = fetch(entry["url"])
    except Exception as exc:  # a single unreachable page must not kill the run
        print(f"warn: fetch failed {entry['url']}: {exc}", file=sys.stderr)
        return []

    block = YAML_BLOCK_RE.search(page)
    if not block:
        return []
    try:
        spec = yaml.safe_load(block.group(1))
    except Exception as exc:
        print(f"warn: bad yaml {entry['url']}: {exc}", file=sys.stderr)
        return []
    if not isinstance(spec, dict):
        return []

    ops = []
    for path, methods in (spec.get("paths") or {}).items():
        if not isinstance(methods, dict):
            continue
        post = methods.get("post")
        if not post:
            continue
        rec = parse_operation(entry, spec, path, post)
        if rec:
            ops.append(rec)
    return ops


def parse_operation(entry, spec, path, post):
    body = body_schema(post, spec)
    props = body.get("properties") or {}

    # Only the unified task API is supported: one endpoint, one payload shape,
    # one poller. The older per-vendor endpoints (Suno, Veo, Runway, 4o Image,
    # Flux Kontext) each need their own request and status handling, so they
    # are deliberately out of scope.
    if path != UNIFIED_ENDPOINT:
        return None
    model_schema = deref(props.get("model") or {}, spec)
    model_id = (model_schema.get("enum") or [None])[0] or model_schema.get("default")
    if not model_id:
        return None
    schema = deref(props.get("input") or {}, spec)

    params = [build_param(n, (schema.get("properties") or {})[n], spec)
              for n in ordered_names(schema)
              if n != "callBackUrl"]
    required = [r for r in (schema.get("required") or []) if r != "callBackUrl"]

    return {
        "id": model_id,
        "kind": entry["kind"],
        "vendor": entry["vendor"],
        "label": entry["title"],
        "desc": clean(entry["desc"])[:200],
        "doc": entry["url"].removesuffix(".md"),
        "required": required,
        "params": params,
    }


def load_pricing(path):
    """Prices are hand-maintained, not scraped; a missing file is not an error."""
    try:
        with open(path) as f:
            return json.load(f)
    except FileNotFoundError:
        return {"models": {}}


def credit_cell(pricing, model_id):
    entry = pricing.get("models", {}).get(model_id)
    if not entry:
        return "?"
    credits = [v["credits"] for v in entry["variants"]]
    suffix = "/s" if entry.get("unit") == "second" else ""
    fmt = lambda c: f"{c:g}"
    lo, hi = min(credits), max(credits)
    return (fmt(lo) if lo == hi else f"{fmt(lo)}-{fmt(hi)}") + suffix


def write_markdown(path, models, pricing):
    """A browsable model table; `kie model list` is the live version."""
    rate = pricing.get("credit_usd", 0)
    lines = [
        "# Models",
        "",
        f"{len(models)} models, generated from {LLMS_TXT} by `make catalog`.",
        "",
        "Parameters, enums and defaults for any single model: `kie model show <id>`.",
        "",
        f"Credits are the kie.ai billing unit (1 credit = ${rate:.3f}). `/s` means the",
        f"model is billed per second of output; `?` means no published price. Source:",
        f"{pricing.get('source', 'https://kie.ai/pricing')}, checked {pricing.get('updated', 'n/a')}.",
        "",
    ]
    for kind in ("image", "video", "music"):
        group = [m for m in models if m["kind"] == kind]
        if not group:
            continue
        lines += [f"## {kind.title()} ({len(group)})", "", "| model id | credits | name | vendor |", "|---|---|---|---|"]
        for m in group:
            lines.append(
                f"| `{m['id']}` | {credit_cell(pricing, m['id'])} "
                f"| [{m['label']}]({m['doc']}) | {m['vendor']} |"
            )
        lines.append("")
    with open(path, "w") as f:
        f.write("\n".join(lines))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default="catalog.json")
    ap.add_argument("--markdown", default="", help="also write a MODELS.md table")
    ap.add_argument("--pricing", default="internal/catalog/pricing.json")
    ap.add_argument("--workers", type=int, default=12)
    args = ap.parse_args()

    entries = parse_index(fetch(LLMS_TXT))
    print(f"index: {len(entries)} candidate pages", file=sys.stderr)

    models = []
    with ThreadPoolExecutor(max_workers=args.workers) as pool:
        for ops in pool.map(parse_page, entries):
            models.extend(ops)

    # Same model can be documented twice; keep the richer record.
    best = {}
    for m in models:
        prev = best.get(m["id"])
        if prev is None or len(m["params"]) > len(prev["params"]):
            best[m["id"]] = m
    models = sorted(best.values(), key=lambda m: (m["kind"], m["id"]))

    with open(args.out, "w") as f:
        json.dump({"source": LLMS_TXT, "models": models}, f, indent=1, sort_keys=False)
        f.write("\n")

    if args.markdown:
        write_markdown(args.markdown, models, load_pricing(args.pricing))

    by_kind = {}
    for m in models:
        by_kind[m["kind"]] = by_kind.get(m["kind"], 0) + 1
    print(f"wrote {args.out}: {len(models)} models {by_kind}", file=sys.stderr)


if __name__ == "__main__":
    main()
