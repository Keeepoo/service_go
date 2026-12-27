#!/usr/bin/env python3
import json,os,urllib.request
from datetime import datetime,timezone
base=os.environ.get('BASE_URL','http://localhost:18080')
def request(path,data=None):
 payload=None if data is None else json.dumps(data).encode()
 req=urllib.request.Request(base+path,data=payload,headers={'Content-Type':'application/json'})
 with urllib.request.urlopen(req,timeout=10) as r:return r.status,json.load(r),dict(r.headers)
assert request('/readyz')[0]==200
for _ in range(51):
 status,result,_=request('/ingest',{'timestamp':datetime.now(timezone.utc).isoformat(),'cpu':40,'rps':500})
 assert status==201
assert result['ready'] and result['rps']['mean']==500 and not result['anomaly']
status,result,_=request('/ingest',{'timestamp':datetime.now(timezone.utc).isoformat(),'cpu':90,'rps':900})
assert result['anomaly'] and result['rps']['mean']==500
_,one,_=request('/analyze');_,two,headers=request('/analyze')
assert one==two and headers.get('X-Cache')=='hit'
_,three,_=request('/analyze?cache=false');assert three==one
print('PASS: readiness, 50-event warmup, causal forecast, spike detection, cache hit and bypass equivalence')
print(json.dumps(result,ensure_ascii=False))
