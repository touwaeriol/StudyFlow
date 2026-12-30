package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net"
	"strconv"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/touwaeriol/StudyFlow/backend/internal/config"
	"github.com/valkey-io/valkey-go"
)

type ValkeyStore struct {
	Client     valkey.Client
	MiniServer *miniredis.Miniredis
	ModeDetail string
}

func InitValkey(cfg config.Config) (*ValkeyStore, error) {
	switch cfg.ValkeyMode {
	case "valkey":
		cli, err := connectValkeyAddr(cfg.ValkeyAddr, cfg.ValkeyPassword)
		if err != nil {
			return nil, fmt.Errorf("connect valkey %s failed: %w", cfg.ValkeyAddr, err)
		}
		return &ValkeyStore{
			Client:     cli,
			ModeDetail: fmt.Sprintf("valkey (%s)", cfg.ValkeyAddr),
		}, nil

	case "embedded":
		return startEmbeddedValkey()

	default: // "auto"
		if conn, err := net.DialTimeout("tcp", cfg.ValkeyAddr, 800*time.Millisecond); err == nil {
			_ = conn.Close()
			if cli, err := connectValkeyAddr(cfg.ValkeyAddr, cfg.ValkeyPassword); err == nil {
				log.Printf("[Valkey] Connected to Valkey server at %s", cfg.ValkeyAddr)
				return &ValkeyStore{
					Client:     cli,
					ModeDetail: fmt.Sprintf("valkey (%s)", cfg.ValkeyAddr),
				}, nil
			}
		}
		log.Printf("[Valkey] Local %s unreachable; booting embedded miniredis RESP server with valkey-go client", cfg.ValkeyAddr)
		return startEmbeddedValkey()
	}
}

func connectValkeyAddr(addr, password string) (valkey.Client, error) {
	cli, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:  []string{addr},
		Password:     password,
		DisableCache: true,
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	if err := cli.Do(ctx, cli.B().Ping().Build()).Error(); err != nil {
		cli.Close()
		return nil, err
	}
	return cli, nil
}

func startEmbeddedValkey() (*ValkeyStore, error) {
	mr, err := miniredis.Run()
	if err != nil {
		return nil, fmt.Errorf("start embedded miniredis failed: %w", err)
	}
	cli, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:  []string{mr.Addr()},
		DisableCache: true,
	})
	if err != nil {
		mr.Close()
		return nil, fmt.Errorf("connect valkey-go to embedded RESP server failed: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := cli.Do(ctx, cli.B().Ping().Build()).Error(); err != nil {
		cli.Close()
		mr.Close()
		return nil, fmt.Errorf("embedded RESP ping failed: %w", err)
	}
	return &ValkeyStore{
		Client:     cli,
		MiniServer: mr,
		ModeDetail: fmt.Sprintf("embedded-resp (%s via valkey-go)", mr.Addr()),
	}, nil
}

func (v *ValkeyStore) PingLatencyMs(ctx context.Context) (float64, string) {
	if v == nil || v.Client == nil {
		return 0, "disconnected"
	}
	start := time.Now()
	err := v.Client.Do(ctx, v.Client.B().Ping().Build()).Error()
	elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		return 0, "degraded"
	}
	if elapsedMs < 0.01 {
		elapsedMs = 0.05
	}
	return math.Round(elapsedMs*100) / 100, "connected"
}

func (v *ValkeyStore) GetJSON(ctx context.Context, key string, dest any) bool {
	if v == nil || v.Client == nil {
		return false
	}
	raw, err := v.Client.Do(ctx, v.Client.B().Get().Key(key).Build()).ToString()
	if err != nil || raw == "" {
		return false
	}
	return json.Unmarshal([]byte(raw), dest) == nil
}

func (v *ValkeyStore) SetJSON(ctx context.Context, key string, val any, ttl time.Duration) error {
	if v == nil || v.Client == nil {
		return nil
	}
	b, err := json.Marshal(val)
	if err != nil {
		return err
	}
	sec := int64(ttl.Seconds())
	if sec <= 0 {
		sec = 60
	}
	return v.Client.Do(ctx, v.Client.B().Set().Key(key).Value(string(b)).ExSeconds(sec).Build()).Error()
}

func (v *ValkeyStore) Del(ctx context.Context, keys ...string) error {
	if v == nil || v.Client == nil || len(keys) == 0 {
		return nil
	}
	if len(keys) == 1 {
		return v.Client.Do(ctx, v.Client.B().Del().Key(keys[0]).Build()).Error()
	}
	cmds := make(valkey.Commands, 0, len(keys))
	for _, k := range keys {
		cmds = append(cmds, v.Client.B().Del().Key(k).Build())
	}
	for _, resp := range v.Client.DoMulti(ctx, cmds...) {
		if err := resp.Error(); err != nil {
			return err
		}
	}
	return nil
}

func (v *ValkeyStore) Incr(ctx context.Context, key string) (int64, error) {
	if v == nil || v.Client == nil {
		return 0, nil
	}
	return v.Client.Do(ctx, v.Client.B().Incr().Key(key).Build()).AsInt64()
}

func (v *ValkeyStore) TouchUserOnline(ctx context.Context, userID uint) {
	if v == nil || v.Client == nil || userID == 0 {
		return
	}
	key := fmt.Sprintf("sf:online:%d", userID)
	val := strconv.FormatInt(time.Now().Unix(), 10)
	_ = v.Client.Do(ctx, v.Client.B().Set().Key(key).Value(val).ExSeconds(900).Build()).Error()
}

func (v *ValkeyStore) IsUserOnline(ctx context.Context, userID uint) bool {
	if v == nil || v.Client == nil || userID == 0 {
		return false
	}
	key := fmt.Sprintf("sf:online:%d", userID)
	n, err := v.Client.Do(ctx, v.Client.B().Exists().Key(key).Build()).AsInt64()
	return err == nil && n > 0
}

func ClusterCacheKey(userID uint, subject string) string {
	if subject == "" {
		subject = "all"
	}
	return fmt.Sprintf("sf:cluster:%d:%s", userID, subject)
}

func SessionCacheKey(sessionID string) string {
	return fmt.Sprintf("sf:session:%s", sessionID)
}

const AdminDashboardCacheKey = "sf:admin:dashboard"

func (v *ValkeyStore) InvalidateUserCaches(ctx context.Context, userID uint) {
	if v == nil || v.Client == nil {
		return
	}
	subjects := []string{"all", "物理", "数学", "语文", "英语", "化学"}
	keys := make([]string, 0, len(subjects)+1)
	for _, s := range subjects {
		keys = append(keys, ClusterCacheKey(userID, s))
	}
	keys = append(keys, AdminDashboardCacheKey)
	_ = v.Del(ctx, keys...)
}

func (v *ValkeyStore) InvalidateAdminCache(ctx context.Context) {
	_ = v.Del(ctx, AdminDashboardCacheKey)
}

func (v *ValkeyStore) Close() {
	if v == nil {
		return
	}
	if v.Client != nil {
		v.Client.Close()
	}
	if v.MiniServer != nil {
		v.MiniServer.Close()
	}
}
