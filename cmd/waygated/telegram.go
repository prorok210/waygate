package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/server"
)

var (
	_ metrics.Notifier    = (*reloadableTelegramManager)(nil)
	_ server.NotifyTester = (*reloadableTelegramManager)(nil)
)

// reloadableTelegramManager safely manages a hot-reloadable notify.TelegramBot,
// draining any previous polling goroutine before activating a new bot instance.
type reloadableTelegramManager struct {
	statusProvider  notify.StatusProvider
	controlProvider notify.ControlProvider
	pollTimeout     time.Duration
	onError         func(error)

	reloadMu sync.Mutex
	mu       sync.RWMutex
	current  *notify.TelegramBot
	started  bool
	parent   context.Context
	botStop  context.CancelFunc
	wg       sync.WaitGroup
}

func newReloadableTelegramManager(statusProvider notify.StatusProvider, pollTimeout time.Duration, onError func(error)) *reloadableTelegramManager {
	return &reloadableTelegramManager{
		statusProvider: statusProvider,
		pollTimeout:    pollTimeout,
		onError:        onError,
	}
}

// SetControlProvider attaches ctrl to the active TelegramBot and preserves it across reloads.
func (m *reloadableTelegramManager) SetControlProvider(ctrl notify.ControlProvider) {
	if m == nil {
		return
	}
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()

	m.mu.Lock()
	m.controlProvider = ctrl
	cur := m.current
	m.mu.Unlock()

	if cur != nil {
		cur.SetControlProvider(ctrl)
	}
}

func (m *reloadableTelegramManager) buildBot(cfg server.TelegramRuntimeConfig) (*notify.TelegramBot, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	m.mu.RLock()
	ctrl := m.controlProvider
	m.mu.RUnlock()

	bot, err := notify.NewTelegramBot(notify.TelegramConfig{
		Token:             cfg.BotToken,
		BaseURL:           cfg.APIBaseURL,
		AllowLoopbackHTTP: cfg.AllowLoopbackHTTP,
		AllowedChatIDs:    cfg.AllowedChatIDs,
		AllowedUserIDs:    cfg.AllowedUserIDs,
		AllowMutations:    cfg.AllowMutations,
		PollTimeout:       m.pollTimeout,
		OnError:           m.onError,
		Control:           ctrl,
	}, m.statusProvider)
	if err != nil {
		return nil, fmt.Errorf("waygated: init telegram bot: %w", err)
	}
	return bot, nil
}

// ValidateConfig checks whether cfg produces a valid TelegramBot fail-closed without side effects.
func (m *reloadableTelegramManager) ValidateConfig(cfg server.TelegramRuntimeConfig) error {
	bot, err := m.buildBot(cfg)
	if bot != nil {
		bot.CloseIdleConnections()
	}
	return err
}

// Start activates polling for the configured TelegramBot (if enabled) under ctx.
func (m *reloadableTelegramManager) Start(ctx context.Context) {
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()

	m.mu.Lock()
	m.started = true
	m.parent = ctx
	cur := m.current
	alreadyRunning := m.botStop != nil
	if cur != nil && !alreadyRunning && ctx != nil && ctx.Err() == nil {
		m.spawnLoopLocked(ctx, cur)
	}
	m.mu.Unlock()
}

// Reload validates cfg fail-closed, stops any running polling loop and waits for exit,
// swaps the active bot instance atomically, and starts the new polling loop if App is started.
func (m *reloadableTelegramManager) Reload(_ context.Context, cfg server.TelegramRuntimeConfig) error {
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()

	nextBot, err := m.buildBot(cfg)
	if err != nil {
		return err
	}

	m.mu.Lock()
	prevStop := m.botStop
	prevBot := m.current
	m.botStop = nil
	m.mu.Unlock()

	if prevStop != nil {
		prevStop()
	}
	m.wg.Wait()
	if prevBot != nil {
		prevBot.CloseIdleConnections()
	}

	m.mu.Lock()
	m.current = nextBot
	if m.started && nextBot != nil && m.parent != nil && m.parent.Err() == nil {
		m.spawnLoopLocked(m.parent, nextBot)
	}
	m.mu.Unlock()
	return nil
}

// Stop halts any active Telegram polling goroutine, waits for exit, and closes idle HTTP connections.
func (m *reloadableTelegramManager) Stop() {
	if m == nil {
		return
	}
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()

	m.mu.Lock()
	m.started = false
	prevStop := m.botStop
	cur := m.current
	m.botStop = nil
	m.parent = nil
	m.mu.Unlock()

	if prevStop != nil {
		prevStop()
	}
	m.wg.Wait()
	if cur != nil {
		cur.CloseIdleConnections()
	}
}

func (m *reloadableTelegramManager) spawnLoopLocked(parent context.Context, bot *notify.TelegramBot) {
	botCtx, cancel := context.WithCancel(parent)
	m.botStop = cancel
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		_ = bot.Run(botCtx)
	}()
}

// Bot returns the currently active TelegramBot instance (or nil when disabled).
func (m *reloadableTelegramManager) Bot() *notify.TelegramBot {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// SendAlert delivers an alert event to the currently active TelegramBot, if enabled.
func (m *reloadableTelegramManager) SendAlert(ctx context.Context, ev metrics.AlertEvent) error {
	bot := m.Bot()
	if bot == nil {
		return nil
	}
	return bot.SendAlert(ctx, ev)
}

// SendTestNotification delivers a test message via the active TelegramBot, or returns ErrNotifyDisabled.
func (m *reloadableTelegramManager) SendTestNotification(ctx context.Context) (int, error) {
	bot := m.Bot()
	if bot == nil {
		return 0, server.ErrNotifyDisabled
	}
	return bot.SendTestNotification(ctx)
}
