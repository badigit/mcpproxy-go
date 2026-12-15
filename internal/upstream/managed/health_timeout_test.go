package managed

import "testing"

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
