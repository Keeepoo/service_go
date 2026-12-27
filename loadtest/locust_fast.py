"""Same workload with a lower-overhead client and staggered user start times.
Run separately from locustfile.py. Compare achieved RPS and server metrics.
"""
from datetime import datetime, timezone
import random
import os
import gevent
from locust import FastHttpUser, task, constant_throughput

class TelemetryUser(FastHttpUser):
    wait_time = constant_throughput(1)
    connection_timeout = 5
    network_timeout = 5

    def on_start(self):
        gevent.sleep(random.uniform(0, 1))

    @task
    def ingest(self):
        payload = {"timestamp": datetime.now(timezone.utc).isoformat(),
                   "cpu": random.uniform(35, 45), "rps": random.uniform(475, 525)}
        with self.client.post("/ingest", json=payload, headers={"Host": os.environ.get("TARGET_HOST_HEADER", "localhost")}, catch_response=True) as response:
            if response.status_code != 201:
                response.failure(str(response.error) if response.status_code == 0 else f"HTTP {response.status_code}")
