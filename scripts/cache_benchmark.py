#!/usr/bin/env python3
"""Paired alternating A/B on one fixed snapshot; no ingestion during this test."""
import http.client,json,os,statistics,time,urllib.parse
base=urllib.parse.urlsplit(os.environ.get('BASE_URL','http://localhost:18080'))
connection=http.client.HTTPConnection(base.hostname,base.port or 80,timeout=10)
results={'cached':[],'bypass':[]};hits=0
for i in range(220):
 for mode in (('cached','bypass') if i%2==0 else ('bypass','cached')):
  path='/analyze' if mode=='cached' else '/analyze?cache=false'
  start=time.perf_counter();connection.request('GET',path,headers={'Host':os.environ.get('TARGET_HOST_HEADER',base.netloc)});response=connection.getresponse();data=response.read();duration=(time.perf_counter()-start)*1000
  assert response.status==200,(response.status,data)
  if i>=20:
   results[mode].append(duration)
   if mode=='cached' and response.getheader('X-Cache')=='hit':hits+=1
connection.close()
summary={mode:{'n':len(v),'mean_ms':statistics.mean(v),'median_ms':statistics.median(v),'p95_ms':sorted(v)[int(len(v)*.95)-1]} for mode,v in results.items()}
summary['cache_hits']=hits
summary['base_url']=base.geturl()
summary['host_header']=os.environ.get('TARGET_HOST_HEADER',base.netloc)
summary['mean_latency_reduction_percent']=(1-summary['cached']['mean_ms']/summary['bypass']['mean_ms'])*100
summary['scope']='200 paired requests per mode after 20 warmup pairs; static shared snapshot; no concurrent ingest'
print(json.dumps(summary,indent=2))
