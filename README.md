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

### Local Postgres, Redis, and Pulp

`make compose-up` starts Postgres, Redis, and the Pulp stack from `compose_files/pulp/docker-compose.yml`, the same split content-sources uses. It waits until Postgres and Pulp accept connections, then runs migrations. Postgres listens on `localhost:5433` (database `lightwell`, user `lightwell`, password `lightwell`). Pulp listens on `https://localhost:8443` (user `admin`, password `password`). `make compose-down` stops them. `make compose-clean` stops them and removes their volumes.

Distribution content URLs use the `pulp.content` host. Add it once:

```sh
sudo echo "<your-host-ip> pulp.content" | sudo tee -a /etc/hosts
```

```sh
make compose-up
make compose-down
make compose-clean
```

### Import the Lightwell catalog

`make lightwell-repos` creates the `lightwell` and `public-lightwell-demo` domains and the allowlist distributions on that Pulp, imports the allowlists, loads the package catalog, uploads those packages into Pulp, and mirrors Maven and Python back into the package tables. The catalog is the validated list plus the remediated and predisclosure rebuilds content-sources derives from Lightwell Network published versions. npm packages are uploaded to Pulp and are not imported. Demo distributions are left empty. `make repos-import` runs only the repository import. `make import-lightwell-packages` reads Maven and Python content already in Pulp into the package tables. It skips npm. Names in `options.lightwell_ignore_repos` are skipped by the repository import. `demo=true` on the list API returns the demo catalog (org `-4`) instead of the shared catalog (org `-3`).

```sh
make lightwell-repos
```

### Run the server

`make run` starts the API and the local RBAC mock on `:8800`. The example config grants repository read to `snapUser`, which is the default user from `scripts/header.sh`.

```sh
make run
```

### Hit the API

```sh
curl http://localhost:8000/ping
curl -H "$(./scripts/header.sh 12345)" http://localhost:8000/api/lightwell/v1.0/repositories/
```

### Metrics

Prometheus metrics are exposed on a separate scrape endpoint: `:9000/metrics`.

```sh
curl http://localhost:9000/metrics
```