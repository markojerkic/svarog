package svaroglog

import (
	"errors"
	"log/slog"
	"time"
)

// Option configures Setup. Defaults require only SVAROG_CONN_STRING.
type Option func(*setupConfig) error

type setupConfig struct {
	connectionString  string
	instanceID        string
	level             slog.Leveler
	console           slog.Handler
	drainTimeout      time.Duration
	dropQueueCapacity int
	maxPending        int
	onPublishAck      func(int, time.Time, time.Time)
}

// WithConnectionString overrides SVAROG_CONN_STRING.
func WithConnectionString(value string) Option {
	return func(config *setupConfig) error {
		config.connectionString = value
		return nil
	}
}

// WithDropQueueCapacity sets the best-effort queue size (1024 by default).
// A positive capacity up to 65536 drops records when the slot or 16 MiB byte
// limit is reached. Dropped records still reach the console if enabled. Zero
// selects a blocking 16-slot queue, which waits for space to accept records.
func WithDropQueueCapacity(capacity int) Option {
	return func(config *setupConfig) error {
		config.dropQueueCapacity = capacity
		return nil
	}
}

// WithMaxPending limits simultaneous unconfirmed JetStream publications.
// The default is 32 (also selected by zero). The maximum is 1024.
func WithMaxPending(n int) Option {
	return func(config *setupConfig) error {
		config.maxPending = n
		return nil
	}
}

// WithPublishAck observes each broker confirmation on the publisher goroutine.
// The timestamps span the first publish attempt to the observed confirmation,
// including retries. The callback must return promptly and must not log.
func WithPublishAck(observe func(sequence int, published, acknowledged time.Time)) Option {
	return func(config *setupConfig) error {
		config.onPublishAck = observe
		return nil
	}
}

// WithInstanceID overrides the client's environment/hostname instance default.
func WithInstanceID(value string) Option {
	return func(config *setupConfig) error {
		config.instanceID = value
		return nil
	}
}

// WithLevel sets the minimum level sent to Svarog. Nil means INFO.
// The console's level is configured separately through its handler.
func WithLevel(value slog.Leveler) Option {
	return func(config *setupConfig) error {
		config.level = value
		return nil
	}
}

// WithConsole replaces the default INFO text handler on stderr. Nil disables it.
// Do not pass the initial slog.Default().Handler(), which can cause a log loop.
func WithConsole(value slog.Handler) Option {
	return func(config *setupConfig) error {
		config.console = value
		return nil
	}
}

// WithDrainTimeout sets a positive drain deadline. The default is five seconds.
func WithDrainTimeout(value time.Duration) Option {
	return func(config *setupConfig) error {
		if value <= 0 {
			return errors.New("logging drain timeout must be positive")
		}
		config.drainTimeout = value
		return nil
	}
}
