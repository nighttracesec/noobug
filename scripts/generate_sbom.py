#!/usr/bin/env python3
"""Create a minimal SPDX 2.3 module inventory from Go's resolved module graph."""
from __future__ import annotations

import argparse
import datetime as dt
import json
import subprocess
import sys
import urllib.parse
import uuid
from pathlib import Path


def module_records() -> list[dict[str, object]]:
    completed = subprocess.run(["go", "list", "-m", "-json", "all"], check=True, text=True, stdout=subprocess.PIPE)
    decoder = json.JSONDecoder()
    text = completed.stdout
    records: list[dict[str, object]] = []
    index = 0
    while index < len(text):
        while index < len(text) and text[index].isspace():
            index += 1
        if index == len(text):
            break
        record, end = decoder.raw_decode(text, index)
        records.append(record)
        index = end
    return records


def component_ref(path: str, version: str) -> tuple[str, str]:
    encoded = urllib.parse.quote(path, safe="/.-_~")
    purl = f"pkg:golang/{encoded}"
    if version:
        purl += "@" + urllib.parse.quote(version, safe=".-_~")
    return "SPDXRef-" + str(uuid.uuid5(uuid.NAMESPACE_URL, purl)), purl


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    modules = module_records()
    main_module = next((module for module in modules if module.get("Main")), None)
    if not main_module:
        raise SystemExit("go list did not identify the main module")

    created = dt.datetime.now(dt.timezone.utc).replace(microsecond=0).isoformat().replace("+00:00", "Z")
    root_ref = "SPDXRef-NOOBUG"
    components: list[dict[str, object]] = [{
        "name": str(main_module["Path"]),
        "SPDXID": root_ref,
        "versionInfo": args.version,
        "downloadLocation": "NOASSERTION",
        "filesAnalyzed": False,
        "licenseConcluded": "MIT",
        "licenseDeclared": "MIT",
        "copyrightText": "Copyright (c) 2026 Sleyther Javier Perez Delgado",
        "primaryPackagePurpose": "APPLICATION",
    }]
    relationships = [{"spdxElementId": "SPDXRef-DOCUMENT", "relationshipType": "DESCRIBES", "relatedSpdxElement": root_ref}]
    seen: set[str] = set()
    for module in modules:
        if module.get("Main"):
            continue
        path = str(module["Path"])
        version = str(module.get("Version", ""))
        ref, purl = component_ref(path, version)
        if ref in seen:
            continue
        seen.add(ref)
        components.append({
            "name": path,
            "SPDXID": ref,
            "versionInfo": version,
            "downloadLocation": "NOASSERTION",
            "filesAnalyzed": False,
            "licenseConcluded": "NOASSERTION",
            "licenseDeclared": "NOASSERTION",
            "copyrightText": "NOASSERTION",
            "externalRefs": [{
                "referenceCategory": "PACKAGE-MANAGER",
                "referenceType": "purl",
                "referenceLocator": purl,
            }],
        })
        if not module.get("Indirect", False):
            relationships.append({"spdxElementId": root_ref, "relationshipType": "DEPENDS_ON", "relatedSpdxElement": ref})

    document = {
        "spdxVersion": "SPDX-2.3",
        "dataLicense": "CC0-1.0",
        "SPDXID": "SPDXRef-DOCUMENT",
        "name": f"NOOBUG-{args.version}",
        "documentNamespace": f"https://spdx.org/spdxdocs/noobug-{urllib.parse.quote(args.version, safe='.-_')}+{uuid.uuid4()}",
        "creationInfo": {
            "creators": ["Tool: NOOBUG generate_sbom.py", "Organization: NightTrace"],
            "created": created,
        },
        "packages": components,
        "relationships": relationships,
    }
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(document, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
