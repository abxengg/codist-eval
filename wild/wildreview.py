"""Step 3: Codist (main build) reviews the last commits of active projects with the model, and saves every finding."""
import json, os, subprocess, sys, time, urllib.request

S = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
BIN, PORT = os.path.join(S, "codist-main"), 8097
BASE = f"http://localhost:{PORT}"
HISTORY, CAP = sys.argv[1], int(sys.argv[2]) * 60
projects = sys.argv[3:]


def get(p, timeout=60):
    with urllib.request.urlopen(BASE + p, timeout=timeout) as r:
        return json.load(r)


def log(*a):
    print(time.strftime("%H:%M:%S"), *a, flush=True)


for name in projects:
    repo = os.path.join(S, "wild", "history", name)
    data = os.path.join(S, "wild", "data-" + name)
    subprocess.run(["rm", "-rf", data])
    env = dict(os.environ, PORT=str(PORT), CODIST_DATA_DIR=data, CODIST_NO_BROWSER="1", CODIST_HISTORY=HISTORY)
    srv = subprocess.Popen([BIN], cwd=repo, env=env, stdout=open(os.path.join(S, "wild", f"server-{name}.log"), "w"), stderr=subprocess.STDOUT)
    start = time.time()
    try:
        for _ in range(120):
            try:
                get("/api/status"); break
            except Exception:
                time.sleep(1)
        quiet = 0
        while time.time() - start < CAP:
            try:
                lanes = get("/api/activity/lanes")
                busy = sum(len(l.get("waiting") or []) + (1 if l.get("running") else 0) for l in lanes)
                read = sum(1 for c in get("/api/commits") if c.get("model"))
            except Exception as e:
                log(name, "status failed:", e); busy, read = 1, -1
            quiet = quiet + 1 if busy == 0 else 0
            # The model lane starts a little after the checks; stop only once it has read the commits, or after 10 quiet minutes.
            if quiet >= 3 and (read >= int(HISTORY) or time.time() - start > 600):
                break
            log(name, f"{busy} jobs left, {read} commits read by the model")
            time.sleep(30)
        log(name, "stopped after", int(time.time() - start), "s", "(time cap)" if time.time() - start >= CAP else "")
        out = []
        for c in get("/api/commits"):
            sha = c["commit"]["sha"]
            d = get(f"/api/commits/{sha}")
            review = d.get("review") or {}
            fs = [dict(f, path=fl["path"]) for fl in review.get("files", []) for f in fl.get("findings", [])]
            out.append({"sha": sha, "subject": c["commit"].get("message"), "status": c.get("status"), "model": bool(c.get("model")), "findings": fs})
        try:
            issues = get("/api/issues")
        except Exception:
            issues = None
        json.dump({"project": name, "history": HISTORY, "secs": int(time.time() - start), "commits": out, "issues": issues},
                  open(os.path.join(S, "wild", f"review-{name}.json"), "w"), indent=1)
        alarms = sum(1 for c in out for f in c["findings"] if not f.get("doubt"))
        log(name, f"saved: {len(out)} commits, {sum(c['model'] for c in out)} read by the model, {alarms} alarms")
    finally:
        srv.terminate(); srv.wait()
log("all done")
