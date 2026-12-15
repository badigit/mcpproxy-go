package managed

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/smart-mcp-proxy/mcpproxy-go/internal/config"
)

// Регрессия p0be.19: проверка здоровья переводила апстрим в Error по своему же
// 5-секундному дедлайну tools/list, и его тулы на секунды выпадали из поиска.
// Одиночный таймаут Error не ставит; ставит только серия подряд.
func TestNoteHealthTimeout_MarksErrorOnlyAfterStrikes(t *testing.T) {
	mc := &Client{}
	for i := int32(1); i < healthCheckTimeoutStrikes; i++ {
		if n, mark := mc.noteHealthTimeout(); mark || n != i {
			t.Fatalf("timeout %d: got n=%d mark=%v, want no error yet", i, n, mark)
		}
	}
	if _, mark := mc.noteHealthTimeout(); !mark {
		t.Fatalf("timeout %d must mark the upstream as error", healthCheckTimeoutStrikes)
	}
	if n, mark := mc.noteHealthTimeout(); mark || n != 1 {
		t.Fatalf("streak must restart after marking: n=%d mark=%v", n, mark)
	}
}

// Успешная проверка или ошибка не по дедлайну обнуляет серию: два редких таймаута
// с успехом между ними не складываются в Error.
func TestNoteHealthTimeout_ResetBreaksStreak(t *testing.T) {
	mc := &Client{}
	for i := int32(1); i < healthCheckTimeoutStrikes; i++ {
		mc.noteHealthTimeout()
	}
	mc.healthTimeouts.Store(0) // как после успешного ListTools
	if _, mark := mc.noteHealthTimeout(); mark {
		t.Fatal("a reset streak must not mark error on the next single timeout")
	}
}

func expiredCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	t.Cleanup(cancel)
	<-ctx.Done()
	return ctx
}

// ownContextEnd отличает конец нашего контекста от настоящей ошибки транспорта,
// даже если она пришла в момент истечения дедлайна.
func TestOwnContextEnd(t *testing.T) {
	deadline := errors.New("failed to list tools: transport error: context deadline exceeded")
	if got := ownContextEnd(expiredCtx(t), deadline); got != context.DeadlineExceeded {
		t.Fatalf("own deadline: got %v", got)
	}
	if got := ownContextEnd(expiredCtx(t), errors.New("connection refused")); got != nil {
		t.Fatalf("real transport error at deadline must stay a transport error, got %v", got)
	}
	if got := ownContextEnd(context.Background(), deadline); got != nil {
		t.Fatalf("live context: deadline text came from the transport, got %v", got)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if got := ownContextEnd(cancelled, context.Canceled); got != context.Canceled {
		t.Fatalf("cancel: got %v", got)
	}
}

// Вне проверки здоровья свой дедлайн не ставит Error, кроме Docker-серверов:
// для них проверка здоровья пропускается, и этот путь — единственный детектор зависания.
func TestListToolsMarksError(t *testing.T) {
	deadline := errors.New("transport error: context deadline exceeded")
	plain := &Client{Config: &config.ServerConfig{Name: "astral", URL: "http://astral:1/mcp"}}
	docker := &Client{Config: &config.ServerConfig{Name: "d", Command: "docker"}}
	if plain.listToolsMarksError(expiredCtx(t), deadline) {
		t.Fatal("own deadline must not mark a non-docker upstream Error")
	}
	if !plain.listToolsMarksError(context.Background(), errors.New("connection refused")) {
		t.Fatal("real connection error must still mark Error")
	}
	if !docker.listToolsMarksError(expiredCtx(t), deadline) {
		t.Fatal("docker upstream keeps deadline-based detection")
	}
}
