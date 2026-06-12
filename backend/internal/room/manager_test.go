package room

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRoomManager(t *testing.T) {
	// Поднимаем фейковый редис для тестов
	srv, _ := miniredis.Run()
	defer srv.Close()

	rdb := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	m := NewManager(rdb)
	ctx := context.Background()
	rid := "test-uuid-123"

	// 1. Добавляем Таню и Ваню
	_ = m.AddMember(ctx, rid, "tanya")
	_ = m.AddMember(ctx, rid, "vanya")

	count, _ := m.MemberCount(ctx, rid)
	if count != 2 {
		t.Errorf("expected 2 members, got %d", count)
	}

	list, _ := m.Members(ctx, rid)
	if len(list) != 2 {
		t.Errorf("list length mismatch: %d", len(list))
	}

	// 2. Удаляем по одному
	if err := m.RemoveMember(ctx, rid, "tanya"); err != nil {
		t.Fatal("failed to remove tanya:", err)
	}

	count, _ = m.MemberCount(ctx, rid)
	if count != 1 {
		t.Fatalf("after tanya removed, count should be 1, got %d", count)
	}

	_ = m.RemoveMember(ctx, rid, "vanya")
	count, _ = m.MemberCount(ctx, rid)
	if count != 0 {
		t.Errorf("room should be empty, got %d", count)
	}

	// 3. Проверяем, что ключ в редисе реально выпилен (чистка хвостов)
	if srv.Exists(m.keyMember(rid)) {
		t.Error("redis key still exists after last member left")
	}
}
