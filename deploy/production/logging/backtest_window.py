"""Read only Grafana instant queries over aggregate terminal events."""
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
from pathlib import Path
import re
import time
from urllib.parse import parse_qs, urlsplit


def window(rows,start,end,pool):
    result = dict(completed=0,failed=0,cancelled=0)
    for ms,p,status,count in rows:
        if start<=ms<end and pool in ('all',p):
            result[status.lower()] += count
    total = result['completed']+result['failed']
    result['success_ratio'] = result['completed']/total if total else None
    return result


class Instant(BaseHTTPRequestHandler):
    def do_GET(self):
        url = urlsplit(self.path)
        size = int(self.headers.get('Content-Length','0'))
        if url.path!='/api/v1/query' or not 0<=size<=4096:
            return self.send_error(400)
        params = parse_qs(url.query or self.rfile.read(size).decode())
        match = re.fullmatch(r'outcomes_(completed|failed|cancelled|success_ratio)\{start="([0-9]{1,14})",end="([0-9]{1,14})",pool="(wide|fixed|all|\.\*)"\}',params.get('query',[''])[0])
        if not match:
            return self.send_error(400)
        field,start,end,pool = match.groups()
        try:
            stamp,rows = json.loads(Path('/data/events.json').read_text())
        except (OSError,ValueError):
            return self.send_error(503)
        result = []
        if 0<=time.time()-stamp<=60 and (stamp-14*86400)*1000<=int(start)<int(end)<=int(time.time()*1000)+1000:
            value = window(rows,int(start),int(end),"all" if pool==".*" else pool)[field]
            if value is not None:
                result.append(dict(metric={},value=[stamp,str(value)]))
        body = json.dumps(dict(status='success',data=dict(resultType='vector',result=result))).encode()
        self.send_response(200)
        self.send_header('Content-Type','application/json')
        self.end_headers()
        self.wfile.write(body)

    do_POST = do_GET


if __name__=='__main__':
    HTTPServer(('',9099),Instant).serve_forever()
