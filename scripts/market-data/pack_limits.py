"""Build immutable SH/SZ lookup records. The output directory must be unpublished."""
import datetime as dt
from decimal import Decimal
import gzip
import hashlib
import json
from pathlib import Path
import re
import struct
import sys


def encode(row, stamp):
    if row["trade_date"] != stamp:
        raise ValueError("date mismatch")
    code = row["ts_code"]
    if not re.fullmatch(r"(6[0-9]{5}\.SH|[03][0-9]{5}\.SZ)", code):
        return None
    if not row["up_limit"] or not row["down_limit"]:
        return None
    hi, lo = (Decimal(str(row[k])) * 100 for k in ("up_limit", "down_limit"))
    if not (0 < lo < hi < 2**32) or int(hi) != hi or int(lo) != lo:
        return None
    return code[:6].encode("ascii"), int(hi), int(lo)


def build(root, out):
    files = sorted(root.glob("*-stk_limit.json.gz"))
    total = skipped = 0
    with (out / "levels.bin").open("xb") as stream:
        for path in files:
            with gzip.open(path) as f:
                data = json.load(f, parse_float=Decimal)
            stamp = data["Date"]
            day = dt.datetime.strptime(stamp, "%Y%m%d").date()
            if (data["Source"] != "daoshare" or data["Dataset"] != "stk_limit" or
                    not 2020 <= day.year <= 2024 or path.name != stamp + "-stk_limit.json.gz"):
                raise ValueError("source mismatch")
            records = sorted(v for row in data["Rows"] if (v := encode(row, stamp)))
            if len(records) < 3000 or len(set(v[0] for v in records)) != len(records):
                raise ValueError("invalid session " + stamp)
            stream.write(struct.pack(">10sI", day.isoformat().encode(), len(records)))
            for entry in records:
                stream.write(struct.pack(">6sII", *entry))
            total += len(records)
            skipped += len(data["Rows"]) - len(records)
    if not files:
        raise ValueError("empty archive")
    digest = hashlib.sha256((out / "levels.bin").read_bytes()).hexdigest()
    with (out / "sha256").open("x") as f:
        f.write(digest + "\n")
    print("sessions", len(files), "levels", total, "excluded", skipped, "sha256", digest)


if __name__ == "__main__":
    build(Path(sys.argv[1]), Path(sys.argv[2]))
