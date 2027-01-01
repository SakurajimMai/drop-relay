package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	localFullWipeLimit = 4 * 1024 * 1024 // 4 MiB: full zero overwrite up to 4 MiB
	localEdgeWipeSize  = 512 * 1024      // 512 KiB: head + tail zero overwrite for >4 MiB files
)

type localDriver struct {
	baseDir string
}

func newLocalDriver(cfg StorageConfig, fallbackLocalDir string) (*localDriver, error) {
	dir := strings.TrimSpace(cfg.LocalDir)
	if dir == "" {
		dir = strings.TrimSpace(fallbackLocalDir)
	}
	if dir == "" {
		return nil, errors.New("本地存储目录不能为空")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("解析本地存储目录失败: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o750); err != nil {
		return nil, fmt.Errorf("创建本地存储目录失败: %w", err)
	}
	return &localDriver{baseDir: filepath.Clean(absDir)}, nil
}

func (d *localDriver) Type() BackendType {
	return BackendLocal
}

func (d *localDriver) resolveKeyPath(objectKey string) (string, error) {
	cleanKey, err := normalizeObjectKey(objectKey)
	if err != nil {
		return "", err
	}
	target := filepath.Join(d.baseDir, filepath.FromSlash(cleanKey))
	if !d.isSubpath(target) {
		return "", fmt.Errorf("%w: 路径越界 (%q)", ErrInvalidObjectKey, objectKey)
	}
	return target, nil
}

func (d *localDriver) isSubpath(target string) bool {
	cleanTarget := filepath.Clean(target)
	prefix := d.baseDir
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(cleanTarget, prefix) && cleanTarget != d.baseDir
}

func (d *localDriver) Put(ctx context.Context, objectKey string, r io.Reader, _ int64, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targetPath, err := d.resolveKeyPath(objectKey)
	if err != nil {
		return err
	}
	parentDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(parentDir, 0o750); err != nil {
		return fmt.Errorf("创建本地目录失败: %w", err)
	}

	tmpFile, err := os.CreateTemp(parentDir, ".vitoolbox-put-*.tmp")
	if err != nil {
		return fmt.Errorf("创建本地临时文件失败: %w", err)
	}
	tmpPath := tmpFile.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmpFile.Close()
			_ = secureWipeAndRemoveFile(tmpPath)
		}
	}()

	if _, err := copyWithContext(ctx, tmpFile, r); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("刷写本地文件失败: %w", err)
	}

	// If overwriting an existing file at targetPath, zero-wipe its contents before replacement.
	if info, statErr := os.Lstat(targetPath); statErr == nil && info.Mode().IsRegular() {
		_ = secureWipeAndRemoveFile(targetPath)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("提交本地文件失败: %w", err)
	}
	committed = true
	return nil
}

// MoveLocalFile atomically moves an existing staged local file to objectKey via os.Rename when on the
// same filesystem, falling back to streaming Put + zero-wipe removal across mount points (EXDEV).
func (d *localDriver) MoveLocalFile(ctx context.Context, objectKey string, srcPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targetPath, err := d.resolveKeyPath(objectKey)
	if err != nil {
		return err
	}
	srcInfo, err := os.Lstat(srcPath)
	if err != nil {
		return fmt.Errorf("读取本地暂存文件失败: %w", err)
	}
	if !srcInfo.Mode().IsRegular() {
		return errors.New("暂存源路径不是常规文件")
	}
	parentDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(parentDir, 0o750); err != nil {
		return fmt.Errorf("创建本地目录失败: %w", err)
	}
	_ = os.Chmod(srcPath, 0o600)

	// Zero-wipe any pre-existing file at targetPath before replacing.
	if info, statErr := os.Lstat(targetPath); statErr == nil && info.Mode().IsRegular() {
		_ = secureWipeAndRemoveFile(targetPath)
	}

	if err := os.Rename(srcPath, targetPath); err == nil {
		return nil
	}

	// Cross-filesystem fallback: stream-copy via Put and zero-wipe srcPath.
	f, openErr := os.Open(srcPath)
	if openErr != nil {
		return fmt.Errorf("打开跨分区暂存文件失败: %w", openErr)
	}
	putErr := d.Put(ctx, objectKey, f, srcInfo.Size(), "")
	_ = f.Close()
	if putErr != nil {
		return putErr
	}
	_ = secureWipeAndRemoveFile(srcPath)
	return nil
}

func (d *localDriver) Open(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	targetPath, err := d.resolveKeyPath(objectKey)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(targetPath)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, os.ErrNotExist
	}
	return &ctxFileReader{ctx: ctx, File: f}, nil
}

func (d *localDriver) Delete(ctx context.Context, objectKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targetPath, err := d.resolveKeyPath(objectKey)
	if err != nil {
		return err
	}
	if err := secureWipeAndRemoveFile(targetPath); err != nil {
		return err
	}
	d.pruneEmptyParents(filepath.Dir(targetPath))
	return nil
}

func (d *localDriver) DeletePrefix(ctx context.Context, prefix string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleanPrefix, trailingSlash, err := normalizePrefix(prefix)
	if err != nil {
		return err
	}
	target := filepath.Join(d.baseDir, filepath.FromSlash(cleanPrefix))
	if !d.isSubpath(target) {
		return fmt.Errorf("%w: 路径越界 (%q)", ErrInvalidObjectKey, prefix)
	}

	if trailingSlash {
		if err := d.wipeTree(ctx, target); err != nil {
			return err
		}
		d.pruneEmptyParents(filepath.Dir(target))
		return nil
	}

	parentDir := filepath.Dir(target)
	basePrefix := filepath.Base(target)
	entries, err := os.ReadDir(parentDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !strings.HasPrefix(entry.Name(), basePrefix) {
			continue
		}
		entryPath := filepath.Join(parentDir, entry.Name())
		if !d.isSubpath(entryPath) {
			continue
		}
		if entry.IsDir() {
			if err := d.wipeTree(ctx, entryPath); err != nil {
				return err
			}
		} else {
			if err := secureWipeAndRemoveFile(entryPath); err != nil {
				return err
			}
		}
	}
	d.pruneEmptyParents(parentDir)
	return nil
}

func (d *localDriver) wipeTree(ctx context.Context, root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return secureWipeAndRemoveFile(root)
	}

	var dirs []string
	walkErr := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if entry.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		return secureWipeAndRemoveFile(p)
	})
	if walkErr != nil {
		return walkErr
	}

	// Remove directories bottom-up after all regular files have been zero-wiped and unlinked.
	for i := len(dirs) - 1; i >= 0; i-- {
		if d.isSubpath(dirs[i]) {
			_ = os.Remove(dirs[i])
		}
	}
	return nil
}

func (d *localDriver) pruneEmptyParents(dir string) {
	cur := filepath.Clean(dir)
	for d.isSubpath(cur) {
		if err := os.Remove(cur); err != nil {
			break
		}
		cur = filepath.Dir(cur)
	}
}

func (d *localDriver) TestConnection(ctx context.Context, writeProbe bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(d.baseDir)
	if err != nil {
		return fmt.Errorf("本地存储目录不可访问: %w", err)
	}
	if !info.IsDir() {
		return errors.New("本地存储路径不是有效目录")
	}
	if !writeProbe {
		return nil
	}
	return runWriteReadDeleteProbe(ctx, d)
}

func (d *localDriver) Close() error {
	return nil
}

type ctxFileReader struct {
	ctx context.Context
	*os.File
}

func (r *ctxFileReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.File.Read(p)
}

// OSFile exposes the underlying *os.File to HTTP download handlers so net/http ServeContent
// can engage kernel-level sendfile(2) zero-copy DMA directly to the TCP socket.
func (r *ctxFileReader) OSFile() *os.File {
	return r.File
}

// SecureWipeAndRemoveFile overwrites regular file contents with zeros (full overwrite up to 4MB;
// head+tail 512KB overwrite for >4MB files), syncs to disk, and unlinks the file.
func SecureWipeAndRemoveFile(path string) error {
	return secureWipeAndRemoveFile(path)
}

// secureWipeAndRemoveFile overwrites regular file contents with zeros (full overwrite up to 4MB;
// head+tail 512KB overwrite for >4MB files), calls Sync(), and then unlinks via os.Remove.
func secureWipeAndRemoveFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Mode().IsRegular() && info.Size() > 0 {
		if err := zeroOverwriteFile(path, info.Size()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func zeroOverwriteFile(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if errors.Is(err, os.ErrPermission) {
		_ = os.Chmod(path, 0o600)
		f, err = os.OpenFile(path, os.O_WRONLY, 0)
	}
	if err != nil {
		return err
	}
	defer f.Close()

	zeros := make([]byte, 64*1024)
	writeZerosAt := func(offset, length int64) error {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		rem := length
		for rem > 0 {
			chunk := int64(len(zeros))
			if rem < chunk {
				chunk = rem
			}
			n, err := f.Write(zeros[:chunk])
			if err != nil {
				return err
			}
			if n == 0 {
				return io.ErrShortWrite
			}
			rem -= int64(n)
		}
		return nil
	}

	if size <= localFullWipeLimit {
		if err := writeZerosAt(0, size); err != nil {
			return err
		}
	} else {
		if err := writeZerosAt(0, localEdgeWipeSize); err != nil {
			return err
		}
		if err := writeZerosAt(size-localEdgeWipeSize, localEdgeWipeSize); err != nil {
			return err
		}
	}
	return f.Sync()
}
