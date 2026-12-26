"""Record V2 in-memory paired diagnostics. This does not certify a release.

By default a single local test binary compares full-series and last-point
evaluation. To run two native builds, compile the same worker probe into each
with "go test -c -tags replaybench -o <binary> ./app/backtest/tests".
"""
import argparse
import hashlib
import json
import select
import subprocess
import tempfile
from contextlib import ExitStack, contextmanager
from pathlib import Path

from replay_bench import STATES, VERSIONS, pairs, summarize, validate_sample


ROOT = Path(__file__).resolve().parents[1]


@contextmanager
def worker(binary):
    with subprocess.Popen(
        [str(binary), "-test.run=^TestReplayMAWorker$"],
        cwd=ROOT, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT, text=True, bufsize=1,
    ) as proc:
        try:
            yield proc
            proc.stdin.close()
            if proc.wait(timeout=10):
                raise ValueError(proc.stdout.read() or "worker exited unsuccessfully")
        finally:
            if proc.poll() is None:
                proc.kill()


def observe(proc, mode):
    print(mode, file=proc.stdin, flush=True)
    if not select.select([proc.stdout], [], [], 120)[0]:
        raise TimeoutError(f"worker {proc.pid} exceeded 120s")
    line = proc.stdout.readline()
    if not line.startswith("{"):
        raise ValueError(f"worker {proc.pid} did not produce a sample: {line.strip()}")
    row = json.loads(line)
    if row["process"] != str(proc.pid) or not 0 < row["stages"]["evaluate"] <= row["elapsed_ns"]:
        raise ValueError("bad worker identity or strategy duration")
    return row


def run_pairs(log, builds):
    data = []
    operations = set()

    def record(state, pair, order, version, proc=None, warmup=None):
        binary, mode, digest = builds[version]
        sample = dict(profile="diagnostic", workload="v2", state=state, pair=pair,
                      order=order, version=version, binary_sha256=digest, mode=mode,
                      warmup_ns=0)
        if warmup:
            sample.update(warmup=warmup, warmup_ns=warmup["elapsed_ns"])
        try:
            if proc is None:
                with worker(binary) as cold:
                    sample.update(observe(cold, mode))
            else:
                sample.update(observe(proc, mode))
            sample["elapsed_with_warmup_ns"] = sample["elapsed_ns"] + sample["warmup_ns"]
            validate_sample(sample)
            ids = sample["operation_ids"]
            if len(ids) != 1 or ids[0] in operations:
                raise ValueError("missing or repeated execution ID")
            operations.update(ids)
            for key in ("input_digest", "output_digest", "resource_digest"):
                if data and sample[key] != data[0][key]:
                    raise ValueError(f"mismatch in {key}")
            c = sample["counters"]
            if version == "base":
                if not c["converted_bars"] or c["fast_evals"]:
                    raise ValueError("expected full-series baseline")
            elif not c["fast_evals"] or c["converted_bars"]:
                raise ValueError("expected last-point evaluation")
        except Exception as exc:
            sample.update(ok=False, failures=[str(exc)])
            print(json.dumps(sample, sort_keys=True), file=log, flush=True)
            raise
        if state != "warmup":
            print(json.dumps(sample, sort_keys=True), file=log, flush=True)
            data.append(sample)
        return sample

    for state in STATES:
        with ExitStack() as stack:
            workers, warmups = {}, {}
            if state == "warm":
                # Finish BOTH warmups before measuring either version. Each
                # first warm sample includes the full independent warmup trace.
                for order, version in enumerate(VERSIONS, 1):
                    proc = stack.enter_context(worker(builds[version][0]))
                    workers[version] = proc
                    warmups[version] = record("warmup", 0, order, version, proc)
            for pair in range(1, 6):
                versions = VERSIONS if pair % 2 else VERSIONS[::-1]
                for order, version in enumerate(versions, 1):
                    record(state, pair, order, version, workers.get(version),
                           warmups.pop(version, None))
    pairs(data, ["v2"], diagnostic=True)
    return data


def report(data):
    for state in STATES:
        result = {"profile": "diagnostic", "state": state}
        for version in VERSIONS:
            rows = [s for s in data if s["state"] == state and s["version"] == version]
            result[version] = summarize(rows)
        result["ratios"] = {k: result["candidate"][k] / result["base"][k]
                            for k in ("elapsed_ns", "active_ns", "rss_bytes", "allocated_bytes")}
        print(json.dumps(result, sort_keys=True))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True, help="new JSONL file")
    parser.add_argument("--base-binary", type=Path)
    parser.add_argument("--candidate-binary", type=Path)
    args = parser.parse_args()
    if bool(args.base_binary) != bool(args.candidate_binary):
        parser.error("supply both --base-binary and --candidate-binary or neither")
    with tempfile.TemporaryDirectory() as temp:
        if args.base_binary:
            binaries = [args.base_binary.resolve(), args.candidate_binary.resolve()]
            modes = ["native", "native"]
        else:
            path = Path(temp) / "replay.test"
            subprocess.run(["go", "test", "-c", "-tags", "replaybench", "-o",
                            str(path), "./app/backtest/tests"], check=True, cwd=ROOT)
            binaries, modes = [path, path], ["series", "native"]
        builds = {v: (p, m, hashlib.sha256(p.read_bytes()).hexdigest())
                  for v, p, m in zip(VERSIONS, binaries, modes)}
        with args.output.open("x", encoding="utf-8") as log:
            report(run_pairs(log, builds))


if __name__ == "__main__":
    main()
