package zap

type Field struct{}

type Logger struct{}

func (l *Logger) Debug(msg string, fields ...Field) {}
func (l *Logger) Info(msg string, fields ...Field)  {}
func (l *Logger) Warn(msg string, fields ...Field)  {}
func (l *Logger) Error(msg string, fields ...Field) {}
func (l *Logger) DPanic(msg string, fields ...Field) {}
func (l *Logger) Panic(msg string, fields ...Field)  {}
func (l *Logger) Fatal(msg string, fields ...Field)  {}

type SugaredLogger struct{}

func (s *SugaredLogger) Debugf(template string, args ...any) {}
func (s *SugaredLogger) Infof(template string, args ...any)  {}
func (s *SugaredLogger) Warnf(template string, args ...any)  {}
func (s *SugaredLogger) Errorf(template string, args ...any) {}
func (s *SugaredLogger) DPanicf(template string, args ...any) {}
func (s *SugaredLogger) Panicf(template string, args ...any)  {}
func (s *SugaredLogger) Fatalf(template string, args ...any)  {}

func (s *SugaredLogger) Debugw(msg string, keysAndValues ...any) {}
func (s *SugaredLogger) Infow(msg string, keysAndValues ...any)  {}
func (s *SugaredLogger) Warnw(msg string, keysAndValues ...any)  {}
func (s *SugaredLogger) Errorw(msg string, keysAndValues ...any) {}
func (s *SugaredLogger) DPanicw(msg string, keysAndValues ...any) {}
func (s *SugaredLogger) Panicw(msg string, keysAndValues ...any)  {}
func (s *SugaredLogger) Fatalw(msg string, keysAndValues ...any)  {}

func String(key, val string) Field { return Field{} }
