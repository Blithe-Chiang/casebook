package library

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"casebook/internal/config"
	"github.com/fsnotify/fsnotify"
	_ "modernc.org/sqlite"
)

const hiddenDirName = ".casebook"

type Library struct {
	root       string
	hidden     string
	executable string
	version    string
	manifest   Manifest

	catalog *sql.DB
	derived *sql.DB
	lock    *os.File

	ctx       context.Context
	cancel    context.CancelFunc
	scanMu    sync.Mutex
	closeOnce sync.Once
	wg        sync.WaitGroup
	kick      chan struct{}
	rescan    chan struct{}
	paused    atomic.Bool
	ocrMu     sync.RWMutex
	ocrMode   string
	ocrWeChat string
	watcher   *fsnotify.Watcher
	onChange  func()
	healthMu  sync.RWMutex
	health    ScanHealth
}

func Init(root, executable, version string) (*Library, error) {
	return initWithChange(root, executable, version, nil)
}

func initWithChange(root, executable, version string, onChange func()) (*Library, error) {
	return initWithOCRMode(root, executable, version, config.OCRModeSystem, onChange)
}

func InitWithOCRMode(root, executable, version, mode string) (*Library, error) {
	return initWithOCRMode(root, executable, version, mode, nil)
}

func initWithOCRMode(root, executable, version, mode string, onChange func()) (*Library, error) {
	return initWithOCRSettings(root, executable, version, mode, "", onChange)
}

func initWithOCRSettings(root, executable, version, mode, wechatPath string, onChange func()) (*Library, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("无法访问资料库目录：%w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("资料库位置必须是目录")
	}
	hidden := filepath.Join(absolute, hiddenDirName)
	if _, err := os.Stat(hidden); err == nil {
		return nil, errors.New("该目录已经初始化")
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := os.Mkdir(hidden, 0o700); err != nil {
		return nil, fmt.Errorf("无法创建隐藏元数据目录：%w", err)
	}
	manifest := Manifest{
		FormatVersion: FormatVersion,
		ID:            newID(),
		CreatedAt:     time.Now().UTC(),
	}
	if err := writeManifest(filepath.Join(hidden, "library.json"), manifest); err != nil {
		_ = os.RemoveAll(hidden)
		return nil, err
	}
	return openResolved(absolute, executable, version, mode, wechatPath, onChange)
}

func Open(root, executable, version string) (*Library, error) {
	return openWithChange(root, executable, version, nil)
}

func openWithChange(root, executable, version string, onChange func()) (*Library, error) {
	return openWithOCRMode(root, executable, version, config.OCRModeSystem, onChange)
}

func OpenWithOCRMode(root, executable, version, mode string) (*Library, error) {
	return openWithOCRMode(root, executable, version, mode, nil)
}

func openWithOCRMode(root, executable, version, mode string, onChange func()) (*Library, error) {
	return openWithOCRSettings(root, executable, version, mode, "", onChange)
}

func openWithOCRSettings(root, executable, version, mode, wechatPath string, onChange func()) (*Library, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return openResolved(absolute, executable, version, mode, wechatPath, onChange)
}

func openResolved(root, executable, version, mode, wechatPath string, onChange func()) (*Library, error) {
	normalizedMode, err := config.NormalizeOCRMode(mode)
	if err != nil {
		return nil, err
	}
	hidden := filepath.Join(root, hiddenDirName)
	manifest, err := readManifest(filepath.Join(hidden, "library.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errors.New("该目录尚未初始化为 Casebook 资料库")
		}
		return nil, fmt.Errorf("无法读取资料库元数据：%w", err)
	}
	if manifest.FormatVersion > FormatVersion {
		return nil, fmt.Errorf("资料库格式版本 %d 高于当前应用支持的版本 %d，已拒绝写入", manifest.FormatVersion, FormatVersion)
	}
	if manifest.FormatVersion != FormatVersion {
		return nil, fmt.Errorf("不支持从资料库格式版本 %d 自动打开", manifest.FormatVersion)
	}
	for _, directory := range []string{"derived", "tmp"} {
		if err := os.MkdirAll(filepath.Join(hidden, directory), 0o700); err != nil {
			return nil, err
		}
	}
	lock, err := os.OpenFile(filepath.Join(hidden, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(lock); err != nil {
		lock.Close()
		return nil, errors.New("资料库已被另一个 Casebook 实例打开")
	}

	cleanup := func() {
		_ = unlockFile(lock)
		_ = lock.Close()
	}
	catalog, err := openDatabase(filepath.Join(hidden, "catalog.db"), catalogSchema)
	if err != nil {
		cleanup()
		return nil, err
	}
	if err := migrateCatalog(catalog); err != nil {
		catalog.Close()
		cleanup()
		return nil, err
	}
	derivedPath := filepath.Join(hidden, "derived", "search.db")
	_, statErr := os.Stat(derivedPath)
	derivedFresh := os.IsNotExist(statErr)
	derived, err := openDatabase(derivedPath, derivedSchema)
	if err != nil {
		catalog.Close()
		cleanup()
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	library := &Library{
		root:       root,
		hidden:     hidden,
		executable: executable,
		version:    version,
		manifest:   manifest,
		catalog:    catalog,
		derived:    derived,
		lock:       lock,
		ctx:        ctx,
		cancel:     cancel,
		kick:       make(chan struct{}, 1),
		rescan:     make(chan struct{}, 1),
		ocrMode:    normalizedMode,
		ocrWeChat:  strings.TrimSpace(wechatPath),
		onChange:   onChange,
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		library.closeResources()
		return nil, err
	}
	library.watcher = watcher
	_ = os.RemoveAll(filepath.Join(hidden, "tmp", "jobs"))
	_ = os.MkdirAll(filepath.Join(hidden, "tmp", "jobs"), 0o700)

	if _, err := catalog.Exec(`UPDATE items SET status = ? WHERE status = ?`, StatusQueued, StatusProcessing); err != nil {
		library.closeResources()
		return nil, err
	}
	if _, err := catalog.Exec(`
		UPDATE items SET refresh_status = ?
		WHERE status = ? AND refresh_status = ?`,
		StatusQueued, StatusReady, StatusProcessing); err != nil {
		library.closeResources()
		return nil, err
	}
	if derivedFresh {
		if _, err := catalog.Exec(`UPDATE items SET status = ? WHERE status = ? AND kind IN (?, ?)`, StatusQueued, StatusReady, KindMSG, KindImage); err != nil {
			library.closeResources()
			return nil, err
		}
	}
	library.wg.Add(3)
	go library.processingLoop()
	go library.scanLoop()
	go library.watchLoop()
	library.signalKick()
	library.scheduleRescan()
	return library, nil
}

func openDatabase(path, schema string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, statement := range []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA busy_timeout = 5000`,
		`PRAGMA journal_mode = WAL`,
		`PRAGMA synchronous = NORMAL`,
	} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (l *Library) Close() {
	l.closeOnce.Do(func() {
		l.cancel()
		l.wg.Wait()
		l.closeResources()
	})
}

func (l *Library) closeResources() {
	if l.watcher != nil {
		_ = l.watcher.Close()
	}
	if l.catalog != nil {
		_, _ = l.catalog.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
		_ = l.catalog.Close()
	}
	if l.derived != nil {
		_, _ = l.derived.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
		_ = l.derived.Close()
	}
	if l.lock != nil {
		_ = unlockFile(l.lock)
		_ = l.lock.Close()
	}
}

func (l *Library) Root() string {
	return l.root
}

func (l *Library) ID() string {
	return l.manifest.ID
}

func (l *Library) Paused() bool {
	return l.paused.Load()
}

func (l *Library) SetPaused(value bool) {
	l.paused.Store(value)
	l.signalKick()
	l.notifyChange()
}

func (l *Library) signalKick() {
	select {
	case l.kick <- struct{}{}:
	default:
	}
}

func (l *Library) notifyChange() {
	if l.onChange != nil && l.ctx.Err() == nil {
		l.onChange()
	}
}

func (l *Library) scheduleRescan() {
	select {
	case l.rescan <- struct{}{}:
	default:
	}
}

func (l *Library) scanLoop() {
	defer l.wg.Done()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-l.rescan:
		case <-timer.C:
		}
		if err := l.Scan(); err != nil && l.ctx.Err() == nil {
			// Discovery failures leave the last consistent catalog intact.
			l.notifyChange()
		}
		timer.Reset(30 * time.Second)
	}
}

func (l *Library) watchLoop() {
	defer l.wg.Done()
	var debounce *time.Timer
	reset := func() {
		if debounce == nil {
			debounce = time.NewTimer(500 * time.Millisecond)
			return
		}
		if !debounce.Stop() {
			select {
			case <-debounce.C:
			default:
			}
		}
		debounce.Reset(500 * time.Millisecond)
	}
	for {
		select {
		case <-l.ctx.Done():
			if debounce != nil {
				debounce.Stop()
			}
			return
		case event, ok := <-l.watcher.Events:
			if !ok {
				if l.ctx.Err() == nil {
					l.recordWatcherError(errors.New("文件监听已停止"))
				}
				return
			}
			l.clearWatcherError()
			if strings.Contains(filepath.ToSlash(event.Name), "/"+hiddenDirName+"/") || filepath.Base(event.Name) == hiddenDirName {
				continue
			}
			if event.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					if err := l.watchTree(event.Name); err != nil {
						l.recordWatcherError(err)
					}
				}
			}
			reset()
		case err, ok := <-l.watcher.Errors:
			if !ok {
				if l.ctx.Err() == nil {
					l.recordWatcherError(errors.New("文件监听已停止"))
				}
				return
			}
			if err != nil {
				l.recordWatcherError(err)
			}
		case <-timerChannel(debounce):
			l.scheduleRescan()
		}
	}
}

func timerChannel(timer *time.Timer) <-chan time.Time {
	if timer == nil {
		return nil
	}
	return timer.C
}

func (l *Library) watchTree(start string) error {
	return filepath.WalkDir(start, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == hiddenDirName && filepath.Clean(path) == filepath.Join(l.root, hiddenDirName) {
				return filepath.SkipDir
			}
			if err := l.watcher.Add(path); err != nil {
				return err
			}
		}
		return nil
	})
}

func (l *Library) ScanHealth() ScanHealth {
	l.healthMu.RLock()
	defer l.healthMu.RUnlock()
	return l.health
}

func (l *Library) recordScan(attempt time.Time, err error) {
	l.healthMu.Lock()
	l.health.LastAttempt = attempt
	if err != nil {
		l.health.LastError = err.Error()
	} else {
		l.health.LastSuccess = attempt
		l.health.LastError = ""
	}
	l.healthMu.Unlock()
}

func (l *Library) recordWatcherError(err error) {
	if err == nil {
		return
	}
	l.healthMu.Lock()
	l.health.WatcherError = err.Error()
	l.healthMu.Unlock()
	l.notifyChange()
}

func (l *Library) clearWatcherError() {
	l.healthMu.Lock()
	changed := l.health.WatcherError != ""
	l.health.WatcherError = ""
	l.healthMu.Unlock()
	if changed {
		l.notifyChange()
	}
}

func newID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(value[:])
}

func writeManifest(path string, manifest Manifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func readManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, err
	}
	if manifest.ID == "" || manifest.FormatVersion <= 0 {
		return Manifest{}, errors.New("资料库元数据无效")
	}
	return manifest, nil
}
