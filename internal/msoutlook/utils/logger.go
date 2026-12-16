package utils

import (
	"fmt"
	"os"
	"strings"
)

type LogLevel string

const (
	LevelError LogLevel = "error"
	LevelWarn  LogLevel = "warn"
	LevelInfo  LogLevel = "info"
	LevelDebug LogLevel = "debug"
)

var levelPriority = map[LogLevel]int{
	LevelError: 0,
	LevelWarn:  1,
	LevelInfo:  2,
	LevelDebug: 3,
}

func configuredLevel() LogLevel {
	env := strings.ToLower(os.Getenv("LOG_LEVEL"))
	if _, ok := levelPriority[LogLevel(env)]; ok && env != "" {
		return LogLevel(env)
	}
	return LevelInfo
}

var currentLevel = configuredLevel()

func SetLogLevel(level LogLevel) {
	currentLevel = level
}

func shouldLog(level LogLevel) bool {
	return levelPriority[level] <= levelPriority[currentLevel]
}

func logf(level LogLevel, context, message string) {
	if shouldLog(level) {
		fmt.Fprintf(os.Stderr, "[%s] %s\n", context, message)
	}
}

func Error(context, message string) { logf(LevelError, context, message) }
func Warn(context, message string)  { logf(LevelWarn, context, message) }
func Info(context, message string)  { logf(LevelInfo, context, message) }
func Debug(context, message string) { logf(LevelDebug, context, message) }
