package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type sftpSession struct {
	sshClient  *ssh.Client
	sftpClient *sftp.Client
	done       chan struct{}

	mu   sync.Mutex
	refs int
}

func newSFTPSession(sshClient *ssh.Client, sftpClient *sftp.Client) *sftpSession {
	sess := &sftpSession{
		sshClient:  sshClient,
		sftpClient: sftpClient,
		done:       make(chan struct{}),
		refs:       1, // initial ref held by sftpDriver.sess
	}
	go func() {
		_ = sftpClient.Wait()
		_ = sshClient.Close()
		close(sess.done)
	}()
	return sess
}

func (s *sftpSession) isAlive() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func (s *sftpSession) acquire() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refs <= 0 || !s.isAlive() {
		return false
	}
	s.refs++
	return true
}

func (s *sftpSession) release() {
	s.mu.Lock()
	if s.refs <= 0 {
		s.mu.Unlock()
		return
	}
	s.refs--
	shouldClose := s.refs == 0
	s.mu.Unlock()

	if shouldClose {
		_ = s.sshClient.Close()
		_ = s.sftpClient.Close()
		<-s.done
	}
}

type sftpDriver struct {
	addr      string
	baseDir   string
	sshConfig *ssh.ClientConfig

	mu     sync.Mutex
	sess   *sftpSession
	closed bool
}

func newSFTPDriver(cfg StorageConfig) (*sftpDriver, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	port := cfg.SFTPPort
	if port == 0 {
		port = 22
	}
	host := strings.TrimSpace(cfg.SFTPHost)
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	var authMethods []ssh.AuthMethod
	trimmedKey := strings.TrimSpace(cfg.SFTPPrivateKey)
	if trimmedKey != "" && trimmedKey != SecretMask {
		signer, err := parseSSHPrivateKey(trimmedKey, cfg.SFTPPassword)
		if err != nil {
			return nil, fmt.Errorf("解析 SFTP SSH 私钥失败: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}
	if cfg.SFTPPassword != "" && cfg.SFTPPassword != SecretMask {
		pwd := cfg.SFTPPassword
		authMethods = append(authMethods,
			ssh.Password(pwd),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = pwd
				}
				return answers, nil
			}),
		)
	}

	baseDir := strings.TrimSpace(cfg.SFTPBaseDir)
	baseDir = strings.ReplaceAll(baseDir, "\\", "/")
	if baseDir == "" {
		baseDir = "."
	} else {
		baseDir = path.Clean(baseDir)
	}

	// HostKeyCallback uses InsecureIgnoreHostKey because SFTP targets are configured dynamically by the admin.
	sshCfg := &ssh.ClientConfig{
		User:            strings.TrimSpace(cfg.SFTPUser),
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec
		Timeout:         10 * time.Second,
	}

	return &sftpDriver{
		addr:      addr,
		baseDir:   baseDir,
		sshConfig: sshCfg,
	}, nil
}

func (d *sftpDriver) Type() BackendType {
	return BackendSFTP
}

func (d *sftpDriver) acquireSession(ctx context.Context) (*sftpSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil, errors.New("SFTP 存储驱动已关闭")
	}
	if d.sess != nil {
		if d.sess.acquire() {
			sess := d.sess
			d.mu.Unlock()
			return sess, nil
		}
		dead := d.sess
		d.sess = nil
		d.mu.Unlock()
		dead.release()
		d.mu.Lock()
		if d.closed {
			d.mu.Unlock()
			return nil, errors.New("SFTP 存储驱动已关闭")
		}
	}

	// Check again in case we unlocked above and need to dial fresh.
	// Hold d.mu across dial so concurrent callers share the single new pooled connection
	// rather than opening a thundering herd of SSH sessions.
	defer d.mu.Unlock()

	if d.sess != nil && d.sess.acquire() {
		return d.sess, nil
	}

	sess, err := d.dialSession(ctx)
	if err != nil {
		return nil, err
	}
	// Acquire caller ref before storing in d.sess (refs becomes 2: 1 pool + 1 caller).
	sess.refs++
	d.sess = sess
	return sess, nil
}

func (d *sftpDriver) dialSession(ctx context.Context) (*sftpSession, error) {
	dialer := net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	rawConn, err := dialer.DialContext(ctx, "tcp", d.addr)
	if err != nil {
		return nil, fmt.Errorf("连接 SFTP 服务器 %s 失败: %w", d.addr, err)
	}

	handshakeDeadline := time.Now().Add(10 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(handshakeDeadline) {
		handshakeDeadline = dl
	}
	_ = rawConn.SetDeadline(handshakeDeadline)

	// Abort rawConn promptly if ctx is cancelled during SSH handshake.
	handshakeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = rawConn.SetDeadline(time.Now())
		case <-handshakeDone:
		}
	}()

	sshConn, chans, reqs, err := ssh.NewClientConn(rawConn, d.addr, d.sshConfig)
	close(handshakeDone)
	if err != nil {
		_ = rawConn.Close()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("SFTP SSH 握手或认证失败: %w", err)
	}
	_ = rawConn.SetDeadline(time.Time{})

	sshClient := ssh.NewClient(sshConn, chans, reqs)
	sftpClient, err := sftp.NewClient(
		sshClient,
		sftp.UseConcurrentWrites(true),
		sftp.UseConcurrentReads(true),
		sftp.MaxConcurrentRequestsPerFile(64),
	)
	if err != nil {
		_ = sshClient.Close()
		return nil, fmt.Errorf("初始化 SFTP 子系统失败: %w", err)
	}

	return newSFTPSession(sshClient, sftpClient), nil
}

func (d *sftpDriver) invalidateSession(target *sftpSession) {
	var toRelease *sftpSession
	d.mu.Lock()
	if d.sess == target {
		toRelease = d.sess
		d.sess = nil
	}
	d.mu.Unlock()
	if toRelease != nil {
		toRelease.release()
	}
}

func isSFTPDisconnectError(err error, sess *sftpSession) bool {
	if err == nil {
		return false
	}
	if sess != nil && !sess.isAlive() {
		return true
	}
	if errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed) ||
		errors.Is(err, sftp.ErrSSHFxConnectionLost) ||
		errors.Is(err, sftp.ErrSSHFxNoConnection) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection lost") ||
		strings.Contains(msg, "use of closed network connection") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "connection reset")
}

// withClient executes fn using the pooled SFTP session, reconnecting and retrying once
// automatically if a cached idle connection was dropped by the remote server.
func (d *sftpDriver) withClient(ctx context.Context, fn func(c *sftp.Client) error) error {
	for attempt := 0; attempt < 2; attempt++ {
		sess, err := d.acquireSession(ctx)
		if err != nil {
			return err
		}
		runErr := fn(sess.sftpClient)
		disconnected := isSFTPDisconnectError(runErr, sess)
		sess.release()
		if runErr == nil {
			return nil
		}
		if disconnected {
			d.invalidateSession(sess)
			if attempt == 0 && ctx.Err() == nil {
				continue
			}
		}
		return runErr
	}
	return errors.New("SFTP 重连失败")
}

func (d *sftpDriver) resolveKeyPath(objectKey string) (string, error) {
	cleanKey, err := normalizeObjectKey(objectKey)
	if err != nil {
		return "", err
	}
	return d.joinUnderBase(cleanKey)
}

func (d *sftpDriver) joinUnderBase(relClean string) (string, error) {
	var target string
	switch d.baseDir {
	case ".":
		target = path.Clean(relClean)
	case "/":
		target = "/" + strings.TrimPrefix(path.Clean(relClean), "/")
	default:
		target = path.Join(d.baseDir, relClean)
	}
	if !d.isSubpath(target) {
		return "", fmt.Errorf("%w: SFTP 路径越界 (%q)", ErrInvalidObjectKey, relClean)
	}
	return target, nil
}

func (d *sftpDriver) isSubpath(target string) bool {
	cleanTarget := path.Clean(target)
	switch d.baseDir {
	case ".":
		return cleanTarget != "." &&
			cleanTarget != ".." &&
			!strings.HasPrefix(cleanTarget, "../") &&
			!strings.HasPrefix(cleanTarget, "/")
	case "/":
		return strings.HasPrefix(cleanTarget, "/") && cleanTarget != "/"
	default:
		return strings.HasPrefix(cleanTarget, d.baseDir+"/") && cleanTarget != d.baseDir
	}
}

func (d *sftpDriver) Put(ctx context.Context, objectKey string, r io.Reader, _ int64, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fullPath, err := d.resolveKeyPath(objectKey)
	if err != nil {
		return err
	}
	parentDir := path.Dir(fullPath)
	suffix, err := randomHexString(6)
	if err != nil {
		return err
	}
	tmpPath := fullPath + ".vitmp." + suffix

	// Acquire session and open remote temp file BEFORE reading any bytes from r,
	// so a stale connection can reconnect cleanly even when r is non-seekable.
	var (
		sess       *sftpSession
		remoteFile *sftp.File
	)
	for attempt := 0; attempt < 2; attempt++ {
		sess, err = d.acquireSession(ctx)
		if err != nil {
			return err
		}
		if parentDir != "." && parentDir != "/" {
			if mkErr := sess.sftpClient.MkdirAll(parentDir); mkErr != nil {
				disconnected := isSFTPDisconnectError(mkErr, sess)
				sess.release()
				if disconnected {
					d.invalidateSession(sess)
					if attempt == 0 && ctx.Err() == nil {
						continue
					}
				}
				return fmt.Errorf("创建 SFTP 远程目录失败: %w", mkErr)
			}
		}
		remoteFile, err = sess.sftpClient.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
		if err != nil {
			disconnected := isSFTPDisconnectError(err, sess)
			sess.release()
			if disconnected {
				d.invalidateSession(sess)
				if attempt == 0 && ctx.Err() == nil {
					continue
				}
			}
			return fmt.Errorf("创建 SFTP 远程临时文件失败: %w", err)
		}
		break
	}
	defer sess.release()

	committed := false
	defer func() {
		if !committed {
			_ = remoteFile.Close()
			_ = sess.sftpClient.Remove(tmpPath)
		}
	}()

	if _, err := copyWithContext(ctx, remoteFile, r); err != nil {
		if isSFTPDisconnectError(err, sess) {
			d.invalidateSession(sess)
		}
		return err
	}
	if err := remoteFile.Close(); err != nil {
		if isSFTPDisconnectError(err, sess) {
			d.invalidateSession(sess)
		}
		return fmt.Errorf("关闭 SFTP 远程临时文件失败: %w", err)
	}

	if err := sess.sftpClient.PosixRename(tmpPath, fullPath); err != nil {
		// Fallback for SFTP servers without posix-rename@openssh.com extension.
		_ = sess.sftpClient.Remove(fullPath)
		if renErr := sess.sftpClient.Rename(tmpPath, fullPath); renErr != nil {
			if isSFTPDisconnectError(renErr, sess) {
				d.invalidateSession(sess)
			}
			return fmt.Errorf("提交 SFTP 远程文件失败: %w", renErr)
		}
	}
	committed = true
	return nil
}

func (d *sftpDriver) Open(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	fullPath, err := d.resolveKeyPath(objectKey)
	if err != nil {
		return nil, err
	}

	for attempt := 0; attempt < 2; attempt++ {
		sess, err := d.acquireSession(ctx)
		if err != nil {
			return nil, err
		}
		f, openErr := sess.sftpClient.Open(fullPath)
		if openErr != nil {
			disconnected := isSFTPDisconnectError(openErr, sess)
			sess.release()
			if disconnected {
				d.invalidateSession(sess)
				if attempt == 0 && ctx.Err() == nil {
					continue
				}
			}
			return nil, openErr
		}
		info, statErr := f.Stat()
		if statErr != nil {
			_ = f.Close()
			disconnected := isSFTPDisconnectError(statErr, sess)
			sess.release()
			if disconnected {
				d.invalidateSession(sess)
				if attempt == 0 && ctx.Err() == nil {
					continue
				}
			}
			return nil, statErr
		}
		if info.IsDir() {
			_ = f.Close()
			sess.release()
			return nil, os.ErrNotExist
		}
		// Keep sess ref alive until caller closes the returned ReadCloser.
		return &sftpFileReader{
			ctx:  ctx,
			file: f,
			sess: sess,
		}, nil
	}
	return nil, errors.New("SFTP 打开文件重连失败")
}

type sftpFileReader struct {
	ctx       context.Context
	file      *sftp.File
	sess      *sftpSession
	closeOnce sync.Once
	closeErr  error
}

func (r *sftpFileReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.file.Read(p)
}

func (r *sftpFileReader) Close() error {
	r.closeOnce.Do(func() {
		r.closeErr = r.file.Close()
		r.sess.release()
	})
	return r.closeErr
}

func (d *sftpDriver) Delete(ctx context.Context, objectKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fullPath, err := d.resolveKeyPath(objectKey)
	if err != nil {
		return err
	}
	return d.withClient(ctx, func(c *sftp.Client) error {
		if err := c.Remove(fullPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		d.pruneEmptyParents(c, path.Dir(fullPath))
		return nil
	})
}

func (d *sftpDriver) DeletePrefix(ctx context.Context, prefix string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleanPrefix, trailingSlash, err := normalizePrefix(prefix)
	if err != nil {
		return err
	}
	target, err := d.joinUnderBase(cleanPrefix)
	if err != nil {
		return err
	}

	return d.withClient(ctx, func(c *sftp.Client) error {
		if trailingSlash {
			if err := d.removeTree(ctx, c, target); err != nil {
				return err
			}
			d.pruneEmptyParents(c, path.Dir(target))
			return nil
		}

		parentDir := path.Dir(target)
		basePrefix := path.Base(target)
		entries, err := c.ReadDir(parentDir)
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
			entryPath := path.Join(parentDir, entry.Name())
			if !d.isSubpath(entryPath) {
				continue
			}
			if entry.IsDir() {
				if err := d.removeTree(ctx, c, entryPath); err != nil {
					return err
				}
			} else {
				if err := c.Remove(entryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
		}
		d.pruneEmptyParents(c, parentDir)
		return nil
	})
}

func (d *sftpDriver) removeTree(ctx context.Context, c *sftp.Client, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := c.Lstat(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		if err := c.Remove(root); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}

	entries, err := c.ReadDir(root)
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
		child := path.Join(root, entry.Name())
		if entry.IsDir() {
			if err := d.removeTree(ctx, c, child); err != nil {
				return err
			}
		} else {
			if err := c.Remove(child); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	if d.isSubpath(root) {
		if err := c.RemoveDirectory(root); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (d *sftpDriver) pruneEmptyParents(c *sftp.Client, dir string) {
	cur := path.Clean(dir)
	for d.isSubpath(cur) {
		if err := c.RemoveDirectory(cur); err != nil {
			break
		}
		cur = path.Dir(cur)
	}
}

func (d *sftpDriver) TestConnection(ctx context.Context, writeProbe bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !writeProbe {
		return d.withClient(ctx, func(c *sftp.Client) error {
			info, err := c.Stat(d.baseDir)
			if err != nil {
				return fmt.Errorf("SFTP 远程目录 %q 不可访问: %w", d.baseDir, err)
			}
			if !info.IsDir() {
				return fmt.Errorf("SFTP 远程路径 %q 不是目录", d.baseDir)
			}
			return nil
		})
	}
	return runWriteReadDeleteProbe(ctx, d)
}

func (d *sftpDriver) Close() error {
	var toRelease *sftpSession
	d.mu.Lock()
	d.closed = true
	toRelease = d.sess
	d.sess = nil
	d.mu.Unlock()

	if toRelease != nil {
		toRelease.release()
	}
	return nil
}
