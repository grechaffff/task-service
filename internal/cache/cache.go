package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache — обёртка над Redis для кеширования списков задач.
type Cache struct {
	rdb *redis.Client
	ttl time.Duration
}

func New(rdb *redis.Client, ttl time.Duration) *Cache {
	return &Cache{rdb: rdb, ttl: ttl}
}

// TaskListKey формирует ключ кеша для конкретного среза фильтра.
func TaskListKey(teamID int64, status string, assigneeID *int64, limit, offset int) string {
	a := "any"
	if assigneeID != nil {
		a = fmt.Sprintf("%d", *assigneeID)
	}
	st := status
	if st == "" {
		st = "any"
	}
	return fmt.Sprintf("tasks:team:%d:status:%s:assignee:%s:limit:%d:offset:%d",
		teamID, st, a, limit, offset)
}

// Get десериализует значение по ключу в dst. Возвращает (false, nil) при промахе.
func (c *Cache) Get(ctx context.Context, key string, dst any) (bool, error) {
	data, err := c.rdb.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return false, err
	}
	return true, nil
}

// Set сериализует value и кладёт в кеш с TTL.
func (c *Cache) Set(ctx context.Context, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, key, data, c.ttl).Err()
}

// InvalidateTeam удаляет все кеши списков задач команды (после мутаций).
func (c *Cache) InvalidateTeam(ctx context.Context, teamID int64) error {
	pattern := fmt.Sprintf("tasks:team:%d:*", teamID)
	iter := c.rdb.Scan(ctx, 0, pattern, 100).Iterator()
	var keys []string
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(keys) > 0 {
		return c.rdb.Del(ctx, keys...).Err()
	}
	return nil
}
