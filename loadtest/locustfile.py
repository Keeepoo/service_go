"""500 users * 1 task/s targets 500 RPS when response time permits it.
Use -u 1000 for the separate 1000 RPS run; report achieved RPS, not configured users.
"""
from datetime import datetime, timezone
import random
from locust import HttpUser, task, constant_throughput

class TelemetryUser(HttpUser):
    wait_time = constant_throughput(1)

    @task
    def ingest(self):
        payload = {"timestamp": datetime.now(timezone.utc).isoformat(),
                   "cpu": random.uniform(35, 45), "rps": random.uniform(475, 525)}
        with self.client.post("/ingest", json=payload, catch_response=True) as response:
            if response.status_code != 201:
                response.failure(str(response.error) if response.status_code == 0 else f"HTTP {response.status_code}")
