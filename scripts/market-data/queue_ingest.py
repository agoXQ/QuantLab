"""Render drop-ins using the installed unit commands, without reading env files."""
from pathlib import Path
import sys

timeouts={"market-backfill":"265min","market-history":"15h","chart-history":"190min","chart-daily":"210min","chart-repair":"150min"}

def render(text, name):
    commands=[v for v in text.splitlines() if v.startswith("ExecStart=")]
    if len(commands)!=1 or not commands[0].startswith("ExecStart=/opt/quantlab/bin/market-backfill ") or commands[0].endswith(chr(92)):
        raise ValueError("unexpected ingestion command")
    prefix="[Unit]\nStartLimitIntervalSec=6h\nStartLimitBurst=3\n" if name=="market-backfill" else ""
    return prefix+"[Service]\nExecStart=\nExecStart=/usr/bin/flock -F -w 7500 /opt/quantlab/.ingest-queue "+commands[0][10:]+"\nTimeoutStartSec="+timeouts[name]+"\n"
if __name__=="__main__":
    for name in timeouts:
        raw=(Path(sys.argv[1])/("quantlab-"+name+".service")).read_text()
        (Path(sys.argv[2])/(name+".conf")).write_text(render(raw,name))
