# loglint

Линтер лог-сообщений для `log/slog` и `go.uber.org/zap`.

Проверки:
1) сообщение начинается со строчной буквы
2) сообщение только на латинице
3) в сообщении нет спецсимволов/эмодзи (разрешены буквы/цифры/пробел + `'` и `-`, для `*f`-логов также разрешён `%`)
4) в сообщении/ключах полей нет потенциально чувствительных данных (по ключевым словам)

## Go

Go 1.22+

## Тесты

```bash
go test ./...
```

## Запуск как vet-tool (binary)

```bash
go build -o ./bin/loglint ./cmd/loglint
./bin/loglint ./...
```

## Плагин для golangci-lint

Сборка `.so`:

```bash
CGO_ENABLED=1 go build -buildmode=plugin -o ./bin/loglint.so ./plugin
```

Пример `.golangci.yml`:

```yaml
linters-settings:
  custom:
    loglint:
      path: /ABS/PATH/TO/bin/loglint.so
      settings:
        sensitive_words: password,token,api_key,secret
        allow_runes: " '-"

linters:
  enable:
    - loglint
```

Запуск:

```bash
golangci-lint run
```

Примечание: для go-плагинов golangci-lint нужен `CGO_ENABLED=1`, и плагин должен быть собран под ту же среду, что и бинарный файл `golangci-lint`.
