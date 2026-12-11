#!/usr/bin/env python3
"""Build an isolated Compose stack and verify saved state across API replacement."""

import json
import os
import subprocess
import time
import urllib.request
from urllib.error import URLError

PORT = os.environ.get("TIMELAPSE_SMOKE_PORT", "31479")
ORIGIN = f"http://127.0.0.1:{PORT}"
REPOSITORY = "golang/example"
ENV = dict(os.environ, TIMELAPSE_WEB_PORT=PORT, TIMELAPSE_HIDE_RECENT="false")
COMPOSE = ["docker", "compose", "-p", f"timelapse-smoke-{os.getpid()}"]


def compose(*args, capture=False, check=True):
    return subprocess.run([*COMPOSE, *args], env=ENV, check=check, text=True,
                          stdout=subprocess.PIPE if capture else None).stdout


def get(path, body=None):
    request = urllib.request.Request(ORIGIN + path, data=None if body is None else json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(request, timeout=20) as response:
        return response.status, response.read()


def api(path, body=None):
    return json.loads(get("/api" + path, body)[1])


def wait_for_proxy():
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        try:
            if get("/api/healthz")[0] == 204:
                return
        except URLError:
            pass
        time.sleep(0.25)
    raise RuntimeError("Next.js proxy did not reconnect to the API")


def analyze(saved_only):
    job = api("/repositories/analyze", {"repository": REPOSITORY, "savedOnly": saved_only})
    deadline = time.monotonic() + 90
    while job["status"] == "running" and time.monotonic() < deadline:
        time.sleep(0.2)
        job = api("/jobs/" + job["jobId"])
    assert job["status"] == "complete", job
    path = "/repositories/" + job["analysisId"]
    meta = api(path)
    meta.pop("analysisId")
    latest = api(path + "/state/" + str(meta["commitCount"] - 1))
    oldest = api(path + "/state/0")
    stats = api(path + "/statistics")
    assert oldest["tree"] != latest["tree"] and stats["treeBranches"]
    return meta, oldest, latest, stats


def main():
    try:
        compose("up", "--build", "--wait", "--wait-timeout", "120")
        assert get("/")[0] == 200
        wait_for_proxy()
        assert api("/repositories/recent") == []
        original = analyze(False)
        before = compose("ps", "-q", "api", capture=True).strip()
        compose("up", "--wait", "--wait-timeout", "120", "--no-deps", "--force-recreate", "api")
        after = compose("ps", "-q", "api", capture=True).strip()
        assert before and after and before != after
        wait_for_proxy()
        assert api("/repositories/recent")[0]["tip"] == original[0]["tip"]
        assert analyze(True) == original
        print(f"API container recreated. Restored {original[0]['commitCount']} commits and matching view data.")
    except Exception:
        compose("logs", "--tail", "100", check=False)
        raise
    finally:
        compose("down", "--volumes", check=False)


if __name__ == "__main__":
    main()
