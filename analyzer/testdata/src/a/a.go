package a

import (
	"context"
	"log/slog"

	"go.uber.org/zap"
)

func slogRules() {
	slog.Info("Starting server") // want "log message must start with a lowercase letter"
	slog.Error("Failed to connect") // want "log message must start with a lowercase letter"

	slog.Info("запуск сервера") // want "log message must be in English"

	slog.Info("server started!🚀") // want "log message contains disallowed characters"
	slog.Warn("warning: something went wrong...") // want "log message contains disallowed characters"

	password := "secret"
	slog.Info("user password: " + password) // want "may contain sensitive data"
	slog.Debug("api_key=" + password)        // want "may contain sensitive data"

	slog.Info("ok", "password", password) // want "may contain sensitive data"

	slog.Log(context.Background(), slog.LevelInfo, "Starting") // want "log message must start with a lowercase letter"
}

func zapRules(logger *zap.Logger, sugar *zap.SugaredLogger) {
	logger.Info("Server started") // want "log message must start with a lowercase letter"
	logger.Info("server started")
	logger.Error("ошибка") // want "log message must be in English"
	logger.Warn("bad!!!")  // want "log message contains disallowed characters"

	apiKey := "k"
	logger.Info("api_key=" + apiKey) // want "may contain sensitive data"

	logger.Info("ok", zap.String("token", apiKey)) // want "may contain sensitive data"

	sugar.Infof("Starting %s", "server") // want "log message must start with a lowercase letter"
	sugar.Infow("ok", "api_key", apiKey) // want "may contain sensitive data"
}
