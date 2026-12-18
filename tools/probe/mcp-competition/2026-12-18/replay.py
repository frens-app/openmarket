"""Offline only. Pass the path to the pinned Fetchaller checkout."""
from pathlib import Path
import json
import os
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
module = HERE.parents[3] / "apps/mcp"
feeds = Path(sys.argv[1]).resolve() / "tests/fixtures/facebook_marketplace"
points = HERE.parent / "2026-12-03/detail-results.json"

with tempfile.TemporaryDirectory() as tmp:
    overlay = Path(tmp) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {
        str(module / "internal/marketplace/competitor_replay_test.go"): str(HERE / "replay_test.go")
    }}))
    subprocess.run(
        ["go", "test", "-overlay", str(overlay), "./internal/marketplace",
         "-run", "^TestAudit(Feeds|Radius)$", "-count=1", "-v"],
        cwd=module, check=True,
        env=dict(os.environ, GOPROXY="off", AUDIT_FEEDS=str(feeds), AUDIT_POINTS=str(points))
    )
