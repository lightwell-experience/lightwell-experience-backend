# Backend for the Lightwell Experience UI

## Local development

### Requirements

- Go 1.26

### Create your configuration

Create a config file from the example: 

```sh
cp configs/config.yaml.example configs/config.yaml
```

### Linting

```sh
make lint
```

### Unit tests

```sh
make test-unit
```

### Local Postgres and Redis

`make compose-up` starts Postgres and Redis, waits until Postgres accepts connections, and runs migrations. `make compose-down` stops both. `make compose-clean` stops them and removes their volumes.

```sh
make compose-up
make compose-down
make compose-clean
```

### Run the server 

```sh
make run
```

### Hit the API

```sh
curl http://localhost:8000/ping
```

### Metrics

Prometheus metrics are exposed on a separate scrape endpoint: `:9000/metrics`.

```sh
curl http://localhost:9000/metrics
```