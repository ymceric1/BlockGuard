// SPDX-License-Identifier: GPL-2.0-only
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
)

const procControl = "/proc/blockguard"

type Event struct {
	At         uint64 `json:"at"`
	Generation uint32 `json:"generation"`
	UID        uint32 `json:"uid"`
	Access     uint32 `json:"access"`
	Target     uint32 `json:"target"`
}

type Status struct {
	ABI         uint32  `json:"abi"`
	Owner       uint32  `json:"owner"`
	Origin      uint32  `json:"origin"`
	Generation  uint32  `json:"generation"`
	Revision    uint32  `json:"revision"`
	Flags       uint32  `json:"flags"`
	Targets     uint32  `json:"targets"`
	Rules       uint32  `json:"rules"`
	DeniedRead  uint64  `json:"deniedRead"`
	DeniedWrite uint64  `json:"deniedWrite"`
	DeniedPower uint64  `json:"deniedPower"`
	Uptime      uint64  `json:"uptime"`
	Events      []Event `json:"events"`
}

type Device interface {
	status() (Status, error)
	publish(p Policy, gen, owner uint32, session bool) error
}

type LSM struct{}

func openProc(mode int) (*os.File, error) {
	f, err := os.OpenFile(procControl, mode|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	var stat syscall.Statfs_t
	if syscall.Fstatfs(int(f.Fd()), &stat) != nil || stat.Type != 0x9fa0 {
		f.Close()
		return nil, errors.New("内核控制节点不是 procfs")
	}
	return f, nil
}

func (LSM) status() (Status, error) {
	var s Status
	f, err := openProc(os.O_RDONLY)
	if err != nil {
		return s, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 8192))
	if err != nil {
		return s, err
	}
	if err = decode(data, &s); err != nil || s.ABI != 1 || s.Flags > 7 || s.Targets > maxTargets || s.Rules > maxApps+1 {
		return Status{}, errors.New("内核接口版本或状态无效")
	}
	return s, nil
}

func (LSM) publish(p Policy, gen, owner uint32, session bool) error {
	frame := p.frame(gen, owner, session)
	f, err := openProc(os.O_WRONLY)
	if err != nil {
		return err
	}
	defer f.Close()
	// Send exactly one write. Never retry a partial transfer as a new frame.
	n, err := syscall.Write(int(f.Fd()), frame)
	if err != nil {
		return fmt.Errorf("内核拒绝策略 (%w)", err)
	}
	if n != len(frame) {
		return io.ErrShortWrite
	}
	return nil
}

type KernelInfo struct {
	Release string `json:"release"`
	KMI     string `json:"kmi"`
}

var kmiRE = regexp.MustCompile(`^([0-9]+\.[0-9]+)\.[0-9]+-((?:android)[0-9]+)(?:-([0-9]+))?(?:-|$)`)

func kmi(release string) string {
	m := kmiRE.FindStringSubmatch(release)
	if m == nil {
		return ""
	}
	id := m[2] + "-" + m[1]
	if m[3] != "" {
		id += "-" + m[3]
	}
	return id
}

func kernelInfo() KernelInfo {
	data, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	release := strings.TrimSpace(string(data))
	return KernelInfo{release, kmi(release)}
}
