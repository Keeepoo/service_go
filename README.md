# Потоковая аналитика на Go в Kubernetes

Итоговый проект по высоконагруженным системам. Подготовлен 27.12.2026; нагрузочные измерения выполнены 26.12.2026. Домашняя работа `go-microservice` сохранена отдельно.

## Измеренные результаты

Источник таблицы: последние записи `*_stats.csv`. Средний RPS включает разгон. Финальные HTML/логи содержат ещё несколько завершившихся запросов и немного отличаются от последнего периодического CSV-снимка.

| Прогон, 5 минут | RPS | Успех | Среднее, мс | p95, мс |
|---|---:|---:|---:|---:|
| FastHttpUser на macOS, GOMAXPROCS=16 | 486,5 | 99,933% | 115,23 | 290 |
| FastHttpUser на macOS, GOMAXPROCS=1 | 497,7 | 100% | 104,20 | 230 |
| Docker, 500 пользователей | 497,4 | 100% | 57,99 | 150 |
| Docker, 1200 пользователей | **1160,7** | **100%** | 75,58 | 160 |

**Подтверждены:** ≥1000 успешных запросов/с, успешность ≥99% в измеренных интервалах, автоматический рост HPA до 4 и 5 реплик, прогноз в допуске10% на синтетике100%, FPR7,96%, Redis, три дашборда и получение алерта Alertmanager. Образ Go —13,9 MB.

**Не достигнуты:** клиентский p95<50 мс и снижение среднего времени `/analyze` на20% с кэшем. Измеренный эффект кэша2,49%. Locust сообщил о высокой загрузке CPU генератора на1200 пользователях, поэтому тест не определяет максимальную мощность сервиса. Репозиторий проекта: [Keeepoo/service_go](https://github.com/Keeepoo/service_go). Полный код, зависимости vendor, конфигурация и материалы испытаний включены в репозиторий.

## Запуск на Mac

Открыть Terminal в каталоге проекта. Docker Desktop должен работать.

```sh
source scripts/env-local.sh
kubectl --context kind-telemetry-final -n telemetry get pods,hpa
python3 scripts/smoke.py
curl http://localhost:18080/analyze
```

`env-local.sh` содержит пути инструментов текущего Mac. На другом компьютере используйте стандартные Go, Docker, kind, kubectl и Helm из PATH.

## Установка на другом компьютере

Нужны Docker, kind, kubectl, Helm3, Go1.24+ и Python3. Сценарий закрепляет версии Helm-чартов и образ Kind. Порт18080 должен быть свободен.

```sh
bash scripts/install.sh
python3 scripts/smoke.py
go test -v ./...
go vet ./...
```

Сценарий создаёт отдельный кластер `telemetry-final`. Redis устанавливается чартом Bitnami. Ingress NGINX работает через NodePort30080, который Kind публикует только на127.0.0.1:18080. `kubelet-insecure-tls` применяется только для локального Kind с self-signed сертификатом. Это не готовая конфигурация для облачной эксплуатации.

## Мониторинг

В двух отдельных окнах Terminal, с правильным KUBECONFIG:

```sh
kubectl -n monitoring port-forward svc/grafana 13000:80
kubectl -n monitoring port-forward svc/monitoring-prometheus-server 19090:80
```

Grafana: http://localhost:13000, папка Telemetry; Prometheus: http://localhost:19090. Alertmanager: `kubectl -n monitoring port-forward svc/monitoring-alertmanager 19093:9093`, затем http://localhost:19093. Port-forward нужен только для просмотра, нагрузка идёт через постоянный порт18080. Внешние уведомления не настроены.

## Воспроизведение нагрузки

```sh
python3 -m venv .venv
source .venv/bin/activate
pip install -r loadtest/requirements.txt
bash scripts/load.sh 500
bash scripts/load_docker.sh 500
bash scripts/load_docker.sh 1200
python3 scripts/summarize.py
```

Запускать последовательно. Каждый сценарий сохраняет CSV, HTML, лог и историю HPA. Docker-генератор подключён к сети Kind и использует тот же NGINX с Host:localhost. Генератор и сервер делят ресурсы Docker VM. 500 пользователей задают целевые500 RPS; фактическое значение за5 минут немного ниже из-за разгона. 99% здесь — доля успешных запросов, не годовой SLA.

## API и аналитика

- `POST /ingest`: `{"timestamp":"2026-12-26T20:00:00Z","cpu":40,"rps":500}`. Ответ201 содержит результат обработки.
- `GET /analyze`, `GET /analyze?cache=false`: последний снимок, заголовок X-Cache.
- `GET /metrics`; `/healthz` и `/readyz`: метрики и проверки состояния.

8 goroutines читают bounded channel ёмкостью1024. Redis Lua атомарно увеличивает sequence, добавляет событие, ограничивает историю51 точкой и возвращает снимок. Go вычисляет среднее предыдущих50 точек и population stddev. Аномалия: абсолютное отклонение больше2σ хотя бы по CPU или RPS. Текущая точка исключается из собственного порога. Первые50 событий — прогрев. При нулевой дисперсии изменение постоянного сигнала считается аномалией.

Порядок определяется Redis, а не timestamp клиента. Это один общий поток. Timeout может возникнуть после записи, exactly-once не реализован. `MaxRetries=-1` отключает автоматические повторы неидемпотентной записи в go-redis. Новый запрос пользователя всё ещё может дублировать событие.

Кэш привязан к sequence, TTL5с, immutable snapshot. На hit Redis не возвращает историю51 точки. Постоянные sequence/window не вытесняются: Redis использует volatile-lru и maxmemory128mb. Persistence отключён, после перезапуска Redis данные теряются.

## Проверки и профилирование

`go test ./...` проверяет алгоритм и HTTP-валидацию. Интеграционный тест включается через `REDIS_TEST_ADDR`, использует БД15 **только отдельного одноразового Redis** и изменяет ключи `telemetry:{demo}:*` в ней. Не указывать рабочий Redis.

```sh
REDIS_TEST_ADDR=127.0.0.1:16379 go test -count=1 -v ./internal/api
python3 scripts/cache_benchmark.py
go tool pprof -top evidence/cpu.pprof
```

A/B кэша запускать без ingest. Профиль снимался30с при500 пользователях. pprof отключён по умолчанию в манифесте; для повторной диагностики временно установить PPROF_ADDR=127.0.0.1:6060 и использовать port-forward6060. Не публиковать debug-порт через Ingress.
