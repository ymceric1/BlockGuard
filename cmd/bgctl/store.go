// SPDX-License-Identifier: GPL-2.0-only
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const stateDir = "/data/adb/blockguard"

type Store struct {
	dir  string
	lock *os.File
}

// Serialize the boot and WebUI processes including their read/modify/write
// cycles. The directory is on /data, independent of module update slots.
func lockedStore(path string) (*Store, error) {
	if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	d, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	info, err := d.Stat()
	if err == nil && (int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() || info.Mode().Perm()&0077 != 0) {
		err = errors.New("策略目录所有者或权限错误，需要 root 和 0700")
	}
	if err == nil {
		err = syscall.Flock(int(d.Fd()), syscall.LOCK_EX)
	}
	if err != nil {
		d.Close()
		return nil, err
	}
	return &Store{path, d}, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, "policy.json") }

func (s *Store) read() (Policy, error) {
	f, err := os.OpenFile(s.path(), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return defaults(), nil
	}
	if err != nil {
		return Policy{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Policy{}, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || int(st.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return Policy{}, errors.New("策略文件必须为私有普通文件")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil {
		return Policy{}, err
	}
	var p Policy
	if err = decode(data, &p); err != nil {
		return Policy{}, err
	}
	return p, p.validate()
}

// Stage and sync before contacting the kernel. Rename happens only after
// successful admission. If rename fails, restore the previous runtime policy.
func (s *Store) commit(p Policy, dev Device, old Policy, live Status, owner uint32, root bool) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if len(data) > maxConfig {
		return errors.New("配置超过 60 KiB，请减少规则")
	}
	temp, err := os.CreateTemp(s.dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(data); err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if dev != nil {
		if err = dev.publish(p, live.Generation, owner, root); err != nil {
			return err
		}
	}
	if err = os.Rename(temp.Name(), s.path()); err != nil {
		if dev != nil {
			if retry := dev.publish(old, live.Generation+1, owner, live.Flags&flagRoot != 0); retry != nil {
				return fmt.Errorf("保存失败，内核回滚也失败，请立即刷新状态 (%v / %w)", err, retry)
			}
		}
		return err
	}
	if err = s.lock.Sync(); err != nil {
		return fmt.Errorf("已提交，但目录同步失败，请刷新检查 (%w)", err)
	}
	return nil
}
