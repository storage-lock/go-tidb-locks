package tidb_locks

import (
	"context"
	"database/sql"
	storage_lock "github.com/storage-lock/go-storage-lock"
	storage_lock_factory "github.com/storage-lock/go-storage-lock-factory"
	tidb_storage "github.com/storage-lock/go-tidb-storage"
)

var dsnStorageLockFactoryBeanFactory *storage_lock_factory.StorageLockFactoryBeanFactory[string, *sql.DB] = storage_lock_factory.NewStorageLockFactoryBeanFactory[string, *sql.DB]()

func NewTidbLockByDsn(ctx context.Context, dsn string, lockId string) (*storage_lock.StorageLock, error) {
	factory, err := GetTidbLockFactoryByDsn(ctx, dsn)
	if err != nil {
		return nil, err
	}
	return factory.CreateLock(lockId)
}

func NewTidbLockByDsnWithOptions(ctx context.Context, uri string, options *storage_lock.StorageLockOptions) (*storage_lock.StorageLock, error) {
	factory, err := GetTidbLockFactoryByDsn(ctx, uri)
	if err != nil {
		return nil, err
	}
	return factory.CreateLockWithOptions(options)
}

func GetTidbLockFactoryByDsn(ctx context.Context, uri string) (*storage_lock_factory.StorageLockFactory[*sql.DB], error) {
	return dsnStorageLockFactoryBeanFactory.GetOrInit(ctx, uri, func(ctx context.Context) (*storage_lock_factory.StorageLockFactory[*sql.DB], error) {
		connectionManager := tidb_storage.NewTidbConnectionManagerFromDsn(uri)
		options := tidb_storage.NewTidbStorageOptions().SetConnectionManager(connectionManager)
		if tp := currentTimeProvider(); tp != nil {
			options.SetTimeProvider(tp)
		}
		storage, err := tidb_storage.NewTidbStorage(ctx, options)
		if err != nil {
			return nil, err
		}
		factory := storage_lock_factory.NewStorageLockFactory(storage, options.ConnectionManager)
		return factory, nil
	})
}

// GetTidbLockFactoryByDsnWithStorageOptions 与 GetTidbLockFactoryByDsn 相同，可额外指定底层 Storage 的可选参数。
//
// 注意：工厂按 dsn 单例缓存，第一次初始化后这些参数不再生效；
// 想换时间源/表名请先 ShutdownAllFactories 再重建。
func GetTidbLockFactoryByDsnWithStorageOptions(ctx context.Context, uri string, options *tidb_storage.TidbStorageOptions) (*storage_lock_factory.StorageLockFactory[*sql.DB], error) {
	if options == nil {
		options = tidb_storage.NewTidbStorageOptions()
	}
	return dsnStorageLockFactoryBeanFactory.GetOrInit(ctx, uri, func(ctx context.Context) (*storage_lock_factory.StorageLockFactory[*sql.DB], error) {
		connectionManager := tidb_storage.NewTidbConnectionManagerFromDsn(uri)
		options.SetConnectionManager(connectionManager)
		storage, err := tidb_storage.NewTidbStorage(ctx, options)
		if err != nil {
			return nil, err
		}
		return storage_lock_factory.NewStorageLockFactory[*sql.DB](storage, connectionManager), nil
	})
}

