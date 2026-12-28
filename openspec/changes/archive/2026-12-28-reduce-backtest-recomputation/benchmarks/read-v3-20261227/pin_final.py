"""Tie the recheck to the same cases, replacing only the candidate after a SQL regression."""
import json
from run import HERE, ROOT, sha

def pin(name):
    assert sha("plan.json") == "5ea42caffcd48d5d078978b5751cc9b0e77f8ee73b0bdcb4dd18e8e5fa891de5"
    plan = json.loads((HERE/"plan.json").read_text())
    for k, v in plan["inputs"].items():
        assert sha(HERE/k) == v
    assert sha(ROOT/"base/worker.test") == plan["files"]["base"]
    plan["candidate"] = sha(ROOT/"candidate/source.json")
    assert plan["candidate"] == (ROOT/"candidate/source.sha").read_text().strip()
    plan["files"]["candidate"] = sha(ROOT/"candidate/worker.test")
    with (HERE/name).open("x") as f:
        json.dump(plan,f,indent=2)
    print(sha(HERE/name))

if __name__ == "__main__":
    import sys
    pin(sys.argv[1])
