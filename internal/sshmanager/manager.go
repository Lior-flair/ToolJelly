package sshmanager

import (
	"fmt"
	"io"
	"path"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type Manager struct {
	mu      sync.RWMutex
	clients map[uint]*ssh.Client
}

func New() *Manager { return &Manager{clients: make(map[uint]*ssh.Client)} }

func (m *Manager) Connect(id uint, address, username, password string) error {
	config := &ssh.ClientConfig{
		User: username, Auth: []ssh.AuthMethod{ssh.Password(password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // TODO: add host-key pinning for internet-facing use.
		Timeout:         10 * time.Second,
	}
	client, err := ssh.Dial("tcp", address, config)
	if err != nil {
		return fmt.Errorf("ssh dial: %w", err)
	}
	m.mu.Lock()
	// Replace the active session only after the new login succeeds.
	for previous, old := range m.clients {
		delete(m.clients, previous)
		_ = old.Close()
	}
	m.clients[id] = client
	m.mu.Unlock()
	go func() {
		_ = client.Wait()
		m.mu.Lock()
		if m.clients[id] == client {
			delete(m.clients, id)
		}
		m.mu.Unlock()
	}()
	return nil
}

func (m *Manager) Run(id uint, command string) ([]byte, error) {
	client, err := m.client(id)
	if err != nil {
		return nil, err
	}
	session, err := client.NewSession()
	if err != nil {
		m.Drop(id)
		return nil, fmt.Errorf("create ssh session: %w", err)
	}
	defer session.Close()
	output, err := session.CombinedOutput(command)
	if err != nil {
		return output, fmt.Errorf("remote command failed: %w: %s", err, output)
	}
	return output, nil
}

func (m *Manager) Upload(id uint, remotePath string, source io.Reader) error {
	return m.UploadWithProgress(id, remotePath, source, nil)
}

type progressReader struct {
	source   io.Reader
	loaded   int64
	progress func(int64)
}

func (r *progressReader) Read(buffer []byte) (int, error) {
	count, err := r.source.Read(buffer)
	if count > 0 {
		r.loaded += int64(count)
		if r.progress != nil {
			r.progress(r.loaded)
		}
	}
	return count, err
}

func (m *Manager) UploadWithProgress(id uint, remotePath string, source io.Reader, progress func(loaded int64)) error {
	client, err := m.client(id)
	if err != nil {
		return err
	}
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("open sftp: %w", err)
	}
	defer sftpClient.Close()
	if err := sftpClient.MkdirAll(path.Dir(remotePath)); err != nil {
		return err
	}
	target, err := sftpClient.Create(remotePath)
	if err != nil {
		return err
	}
	defer target.Close()
	_, err = io.Copy(target, &progressReader{source: source, progress: progress})
	return err
}

func (m *Manager) ActiveID() uint {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for id := range m.clients {
		return id
	}
	return 0
}

func (m *Manager) Connected(id uint) bool {
	_, err := m.Run(id, "true")
	if err != nil {
		return false
	}
	return true
}

func (m *Manager) client(id uint) (*ssh.Client, error) {
	m.mu.RLock()
	client := m.clients[id]
	m.mu.RUnlock()
	if client == nil {
		return nil, errorsNew("server is not connected")
	}
	return client, nil
}

func errorsNew(message string) error { return fmt.Errorf("%s", message) }

func (m *Manager) Drop(id uint) {
	m.mu.Lock()
	if client := m.clients[id]; client != nil {
		_ = client.Close()
		delete(m.clients, id)
	}
	m.mu.Unlock()
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, client := range m.clients {
		_ = client.Close()
		delete(m.clients, id)
	}
}
