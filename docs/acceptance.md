# Проверка требований перед сдачей

| Требование | Факт | Доказательство |
|---|---|---|
| Go, goroutines/channels, окно50, порог2σ | Выполнено | cmd/, internal/, tests-final.txt |
| Accuracy >70%, FPR <10% | 100% прогноза в допуске10%, FPR7,96%, recall100% | tests-final.txt, evaluate_test.go |
| Redis общий между репликами | 100 конкурентных записей через2 клиента, кэш согласован | store_integration_test.go |
| K8s, ConfigMap, Helm Redis, Ingress | Развёрнуто и проверено HTTP-запросами | k8s/, helm-releases.txt, smoke |
| HPA2–5, CPU70%, автоматический рост | Рост до4 и5 | hpa-history.txt, *-hpa.txt |
| Образ <300 MB | 13,9 MB | service-image.txt |
| ≥1000 RPS | 1160,7 успешных RPS, 5 минут | 20261226T203235Z-docker1200_stats.csv |
| Целевая нагрузка500 RPS, 5 минут | 497,4 RPS с учётом разгона, 500 на устойчивом участке | docker500 CSV/history |
| ≥99% доступности под нагрузкой | 100% успешных запросов в Docker-прогонах | CSV; не долгосрочный uptime |
| Клиентская latency<50 мс | НЕ ДОСТИГНУТО: p95 150/160 мс | Docker500/1200 CSV |
| Кэш снижает latency на20% | НЕ ДОСТИГНУТО: 2,49% | cache-benchmark.json |
| Prometheus +3 Grafana-дашборда | Работают | monitoring/, screenshots/01–03 |
| >5 аномалий/мин, Alertmanager | firing и active подтверждены | prometheus-alerts.json, alertmanager-alerts.json |
| pprof | 30-секундный CPU-профиль | cpu.pprof, pprof-top.txt |
| Отчёт5–10стр, слайды8–15,10+снимков | 9стр,11слайдов,10снимков | Отчёт.pdf, Презентация.pptx |
| Git | Полный код и материалы проекта | https://github.com/Keeepoo/service_go |

Прогон ingress1200 через оборвавшийся port-forward не является доказательством производительности. Его результаты оставлены для диагностики. Locust предупредил о высокой загрузке CPU генератора в Docker1200; это ограничивает интерпретацию клиентских задержек и предельной мощности сервиса.
