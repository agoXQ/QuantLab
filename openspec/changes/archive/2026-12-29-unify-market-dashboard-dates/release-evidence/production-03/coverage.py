import subprocess,struct
def field(n,s):
 b=s.encode()
 return bytes([8*n+2,len(b)])+b
msg=field(1,'600000')+field(2,'2025-12-29')+field(3,'2025-12-29')+bytes([32,1])+field(5,'tushare-daily-raw-v1')
r=subprocess.run(['curl','--noproxy','*','--http2-prior-knowledge','-fsS','--max-time','10','-H','Content-Type: application/grpc','-H','TE: trailers','--data-binary','@-','http://127.0.0.1:8082/market.MarketDataService/CheckResearchCoverage'],input=b'\0'+struct.pack('>I',len(msg))+msg,stdout=subprocess.PIPE,check=True)
data=r.stdout
if len(data)<7 or data[0]!=0 or int.from_bytes(data[1:5],'big')!=len(data)-5 or not data[5:].startswith(b'\x08\x01') or b'\x18\x01' not in data[5:]:
 raise RuntimeError('coverage reply not ready (bytes=%d)'%len(data))
print('CheckResearchCoverage: historical sample ready, 1 session',flush=True)
