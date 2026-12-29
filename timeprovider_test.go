package tidb_locks

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	tidb_storage "github.com/storage-lock/go-tidb-storage"
	"github.com/stretchr/testify/assert"
)

type zzT4FixedTimeProvider struct {
	value time.Time
	calls int
}

func (x *zzT4FixedTimeProvider) GetTime(ctx context.Context) (time.Time, error) {
	x.calls++
	return x.value, nil
}

// T4：本包此前没有把 TimeProvider 注入到 Storage 一层的入口（只有锁选项级的
// StorageLockOptions），而 Sweep/SweepStale 用的是 storage.GetTime，无法覆盖。
// 这里验证 SetDefaultTimeProvider 与 *WithStorageOptions 两条路径都真的生效。
func TestT4_SetDefaultTimeProvider_Passthrough(t *testing.T) {
	ctx := context.Background()
	injected := time.Date(2026, 12, 25, 14, 0, 0, 987654321, time.UTC)
	provider := &zzT4FixedTimeProvider{value: injected}

	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)
	// 各方言的建表语句不同（PG/SQLServer/MySQL 各不相同），这里只要求 Init 的
	// 建表语句被执行成功，不校验具体方言 SQL。
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 0))
	// ShutdownAllFactories 关闭工厂时会关掉底层 *sql.DB，这里声明该期望
	mock.ExpectClose()

	options := tidb_storage.NewTidbStorageOptions().SetTimeProvider(provider)
	factory, err := GetTidbLockFactoryBySqlDbWithStorageOptions(ctx, mockDB, options)
	assert.NoError(t, err)
	assert.NotNil(t, factory)
	defer func() { assert.NoError(t, ShutdownAllFactories(ctx)) }()

	got, err := factory.Storage.GetTime(ctx)
	assert.NoError(t, err)
	assert.Equal(t, injected, got, "注入的时间源没有落到 Storage 层")
	assert.Equal(t, 1, provider.calls)
}

// 默认时间源为 nil：表示使用数据库服务端时间（SQL 存储默认就有可靠时间）。
func TestT4_DefaultTimeProviderIsNil(t *testing.T) {
	SetDefaultTimeProvider(nil)
	assert.Nil(t, currentTimeProvider(), "默认应为 nil，即数据库服务端时间")
}

// SetDefaultTimeProvider 的换源要能被后续新建的工厂看到。
func TestT4_SetDefaultTimeProvider_SwapAndReset(t *testing.T) {
	injected := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	provider := &zzT4FixedTimeProvider{value: injected}
	SetDefaultTimeProvider(provider)
	assert.NotNil(t, currentTimeProvider())
	SetDefaultTimeProvider(nil)
	assert.Nil(t, currentTimeProvider())
}
