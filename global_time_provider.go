package tidb_locks

import (
	"context"
	"database/sql"
	"errors"
	"sync"

	"github.com/storage-lock/go-storage"
	storage_lock_factory "github.com/storage-lock/go-storage-lock-factory"
)

// SQL 存储本身有服务端时钟（GetTime 走数据库的 NOW()/CURRENT_TIMESTAMP 等），
// 默认即可满足 go-storage 的 CapabilityReliableTime，因此这里的默认值保持 nil
// （= 使用服务端时间）。
//
// 需要注入外部时间源（如 NTP）的场景：
//   - 数据库所在机器与使用方的时钟不同步，且业务要求锁时间与外部标准一致；
//   - 数据库服务端时间精度只有秒级，LeaseExpireAfter 很短时期望亚秒精度；
//   - 想让 Sweep/SweepStale（走 storage.GetTime）与 StorageLock 使用同一口径。
//
// 注意工厂是按 dsn/sql.DB 单例缓存的，SetDefaultTimeProvider 只影响之后新建的
// 工厂；已经创建过的工厂要先用 ShutdownAllFactories 关掉再重建。
var (
	defaultTimeProviderMu sync.RWMutex
	defaultTimeProvider   storage.TimeProvider
)

// currentTimeProvider 返回当前生效的默认时间源，并发安全。nil 表示用数据库服务端时间。
func currentTimeProvider() storage.TimeProvider {
	defaultTimeProviderMu.RLock()
	defer defaultTimeProviderMu.RUnlock()
	return defaultTimeProvider
}

// SetDefaultTimeProvider 替换本包创建工厂时注入的时间源。
// 传 nil 表示恢复默认（使用数据库服务端时间）。已创建的工厂不会自动切换，
// 需要先 ShutdownAllFactories 再重新创建。
func SetDefaultTimeProvider(provider storage.TimeProvider) {
	defaultTimeProviderMu.Lock()
	defer defaultTimeProviderMu.Unlock()
	defaultTimeProvider = provider
}

// ShutdownAllFactories 关闭并清空本包缓存的全部锁工厂（dsn 与 sql.DB 两套缓存）。
//
// 用途：更换默认时间源、更换数据库地址之后重建工厂。
//
// 只报告「真实存在的工厂」关闭时的错误：BeanFactory 会缓存初始化失败的 bean
// （Factory 为 nil，Err 为当初的初始化错误），这些历史错误与本次关闭无关。
func ShutdownAllFactories(ctx context.Context) error {
	var errs []error
	{
		live := map[*sql.DB]struct{}{}
		sqlDbStorageLockFactoryBeanFactory.VisitBeanMap(func(beanMap map[*sql.DB]*storage_lock_factory.Bean[*sql.DB]) {
			for key, bean := range beanMap {
				if bean.Factory != nil {
					live[key] = struct{}{}
				}
			}
		})
		for key, err := range sqlDbStorageLockFactoryBeanFactory.ShutdownAll(ctx) {
			if err == nil {
				continue
			}
			if _, ok := live[key]; ok {
				errs = append(errs, err)
			}
		}
	}
{
		live := map[string]struct{}{}
		dsnStorageLockFactoryBeanFactory.VisitBeanMap(func(beanMap map[string]*storage_lock_factory.Bean[*sql.DB]) {
			for key, bean := range beanMap {
				if bean.Factory != nil {
					live[key] = struct{}{}
				}
			}
		})
		for key, err := range dsnStorageLockFactoryBeanFactory.ShutdownAll(ctx) {
			if err == nil {
				continue
			}
			if _, ok := live[key]; ok {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}
