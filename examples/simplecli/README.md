This is a simple cli application demo with ServiceContext.

## 1. Build the code
```shell
go build -o app
```

## 2. Output all ENV
```shell
./app outenv
```

You would see like this:
```
## Env for service. Ex: dev | stg | prd (-app-env)
#APP_ENV="dev"

## Listen host (empty = all interfaces) (-gin-host)
#GIN_HOST=

## Keep-alive idle timeout (-gin-idle-timeout)
#GIN_IDLE_TIMEOUT=2m0s

## Gin mode: debug | release | test (-gin-mode)
#GIN_MODE="debug"

## Listen port (0 = random) (-gin-port)
#GIN_PORT=3000

## Max time to read request headers (-gin-read-header-timeout)
#GIN_READ_HEADER_TIMEOUT=10s

## Max time to read the whole request (0 = none) (-gin-read-timeout)
#GIN_READ_TIMEOUT=

## Max time to write the response (0 = none) (-gin-write-timeout)
#GIN_WRITE_TIMEOUT=
```

These ENVs are generated from your components in ServiceContext.

### 3. Use .env file
```shell
./app outenv > .env
```

Open and edit `.env` file as you want. For example, I change `gin server port` to `3001`.
```
GIN_PORT=3001
```


### 4. Start the service (GIN HTTP)

```shell
./app
```

The result:

```
...
[GIN-debug] Listening and serving HTTP on :3001
```

