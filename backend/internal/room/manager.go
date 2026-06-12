package room

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

type Manager struct {
	rdb *redis.Client
	pre string
}

func NewManager(rdb *redis.Client) *Manager {
	return &Manager{
		rdb: rdb,
		pre: "mifi:room",
	}
}

func (m *Manager) keyMember(rid string) string {
	return m.pre + ":" + rid + ":members"
}

func (m *Manager) AddMember(ctx context.Context, rid, uid string) error {
	if rid == "" || uid == "" {
		return errors.New("invalid params")
	}

	k := m.keyMember(rid)

	if err := m.rdb.SAdd(ctx, k, uid).Err(); err != nil {
		return err
	}

	return m.rdb.Expire(ctx, k, 24*time.Hour).Err()
}

func (m *Manager) RemoveMember(ctx context.Context, rid, uid string) error {
	if rid == "" || uid == "" {
		return errors.New("invalid params")
	}

	key := m.keyMember(rid)

	err := m.rdb.SRem(ctx, key, uid).Err()

	if err != nil {
		return err
	}

	count, _ := m.rdb.SCard(ctx, key).Result()

	if count == 0 {
		_ = m.rdb.Del(ctx, key).Err()
	}

	return nil
}

func (m *Manager) Members(ctx context.Context, rid string) ([]string, error) {
	if rid == "" {
		return nil, errors.New("invalid params")
	}

	return m.rdb.SMembers(ctx, m.keyMember(rid)).Result()
}

func (m *Manager) MemberCount(ctx context.Context, rid string) (int64, error) {
	if rid == "" {
		return 0, errors.New("invalid params")
	}

	return m.rdb.SCard(ctx, m.keyMember(rid)).Result()
}

func (m *Manager) Ping(ctx context.Context) error {
	return m.rdb.Ping(ctx).Err()
}
