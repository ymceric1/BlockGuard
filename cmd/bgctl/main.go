// SPDX-License-Identifier: GPL-2.0-only
package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

type Snapshot struct {
	Policy   Policy     `json:"policy"`
	Kernel   KernelInfo `json:"kernel"`
	Live     *Status    `json:"live"`
	Warning  string     `json:"warning,omitempty"`
	Stale    []uint32   `json:"stale"`
	Owner    uint32     `json:"owner"`
	Writable bool       `json:"writable"`
	Corrupt  bool       `json:"corrupt"`
}

type Update struct {
	Generation  uint32 `json:"generation"`
	Policy      Policy `json:"policy"`
	IncludeRoot bool   `json:"includeRoot"`
	Repair      bool   `json:"repair"`
}

type Controller struct {
	store *Store
	dev   Device
	inv   Inventory
}

func (c Controller) snapshot() Snapshot {
	p, err := c.store.read()
	view := Snapshot{Policy: p, Kernel: kernelInfo(), Owner: c.inv.Owner}
	if err != nil {
		view.Policy = defaults()
		view.Corrupt = true
		view.Warning = "磁盘策略损坏，请检查后恢复默认配置。" + err.Error()
	}
	_, view.Stale = c.inv.effective(view.Policy)
	live, err := c.dev.status()
	switch {
	case errors.Is(err, os.ErrNotExist):
		view.Writable = true // inactive draft only
		view.Warning += " 未检测到 BlockGuard 内核接口，仅可保存未启用的配置。"
	case err != nil:
		view.Warning += " 无法读取内核状态。请确认已重启并使用绑定的管理器。" + err.Error()
	default:
		view.Live = &live
		view.Writable = live.Owner == view.Owner && live.Origin == live.Owner && live.Generation != 0
		if !view.Writable {
			view.Warning += " 管理器来源未绑定，重启后再试。"
		}
		if live.Revision != p.Revision || live.Flags != p.flags(live.Flags&flagRoot != 0) {
			view.Warning += " 内核策略与保存的配置不一致，请检查目标并重新应用。"
		}
	}
	return view
}

// boot is a one-time handshake. It runs before Android's package service, so
// identity validation uses the same packages.list that KernelSU reads.
func (c Controller) boot() error {
	s, err := c.dev.status()
	if err != nil {
		return err
	}
	if s.Generation != 0 || s.Origin != 0 {
		return errors.New("只允许启动脚本首次绑定管理器")
	}
	p, err := c.store.read()
	if err == nil {
		p, _ = c.inv.effective(p)
		if p.Enabled {
			err = p.resolve()
		}
		if err == nil {
			err = c.dev.publish(p, 0, c.inv.Owner, false)
		}
		if err == nil {
			return nil
		}
	}
	// Boot with an unavailable configured target: still bind the manager,
	// and keep raw devices protected when a valid enabled policy was read.
	fallback := defaults()
	if p.Enabled && p.validate() == nil {
		fallback.Enabled = true
		fallback.Harden = p.Harden
		fallback.Targets = fallback.Targets[:1]
		fallback.Default = "strict"
	}
	if other := c.dev.publish(fallback, 0, c.inv.Owner, false); other != nil {
		return fmt.Errorf("启动失败 (%v)，保底策略也失败 (%w)", err, other)
	}
	return fmt.Errorf("启动时已使用保底策略，请检查 WebUI (%w)", err)
}

func (c Controller) apply(req Update) error {
	p := req.Policy
	if err := p.validate(); err != nil {
		return err
	}
	prev, err := c.store.read()
	if err != nil {
		if !req.Repair || p.Enabled {
			return errors.New("旧配置损坏，须先恢复为关闭状态")
		}
		prev = defaults()
	}
	if prev.Revision != p.Revision || p.Revision == ^uint32(0) {
		return errors.New("配置已变更，请刷新后再保存")
	}
	p.Revision++
	live, err := c.dev.status()
	device := c.dev
	if errors.Is(err, os.ErrNotExist) {
		if p.Enabled || req.Generation != 0 {
			return errors.New("缺少内核后端，未启用保护")
		}
		device = nil
	} else if err != nil {
		return err
	} else if live.Generation == 0 || live.Owner != c.inv.Owner || live.Origin != live.Owner {
		return errors.New("仅已绑定的管理器可修改保护")
	} else if live.Generation != req.Generation {
		return errors.New("内核策略已变更，请刷新")
	}
	if _, stale := c.inv.effective(p); len(stale) > 0 && p.Enabled {
		return fmt.Errorf("UID 对应的包已变更，请删除失效的应用规则 %v", stale)
	}
	if p.Enabled {
		if err := p.resolve(); err != nil {
			return err
		}
	} else if req.IncludeRoot {
		return errors.New("保护已关闭，无法限制未归属 root")
	}
	prev, _ = c.inv.effective(prev)
	if live.Revision != prev.Revision || live.Flags != prev.flags(live.Flags&flagRoot != 0) {
		prev = defaults()
		if live.Flags&flagOn != 0 {
			prev.Enabled = true
			prev.Targets = prev.Targets[:1]
			prev.Default = "strict"
			prev.Harden = live.Flags&flagHarden != 0
		}
	}
	return c.store.commit(p, device, prev, live, c.inv.Owner, req.IncludeRoot)
}

func readUpdate(input string) (Update, error) {
	var req Update
	if len(input) > base64.RawURLEncoding.EncodedLen(maxConfig) {
		return req, errors.New("请求过大")
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(input)
	if err != nil {
		return req, err
	}
	err = decode(data, &req)
	return req, err
}

func run(args []string) (any, error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("需要从 KernelSU 管理器运行")
	}
	if len(args) < 1 {
		return nil, errors.New("用法 bgctl boot | state | apps | devices | apply <base64url>")
	}
	inv, err := inventory()
	if err != nil {
		return nil, err
	}
	if args[0] == "devices" && len(args) == 1 {
		devices := []string{}
		const dir = "/dev/block/by-name/"
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			path := dir + entry.Name()
			if st, e := os.Stat(path); e == nil && st.Mode()&os.ModeDevice != 0 && st.Mode()&os.ModeCharDevice == 0 {
				devices = append(devices, path)
			}
		}
		return map[string]any{"devices": devices}, nil
	}
	if args[0] == "apps" && len(args) == 1 {
		groups, complete := inv.installed()
		return map[string]any{"groups": groups, "complete": complete}, nil
	}
	store, err := lockedStore(stateDir)
	if err != nil {
		return nil, err
	}
	defer store.lock.Close()
	c := Controller{store, LSM{}, inv}
	switch {
	case args[0] == "state" && len(args) == 1:
		return c.snapshot(), nil
	case args[0] == "apply" && len(args) == 2:
		update, err := readUpdate(args[1])
		if err != nil {
			return nil, err
		}
		if err = c.apply(update); err != nil {
			return nil, err
		}
		return c.snapshot(), nil
	case args[0] == "boot" && len(args) == 1:
		return nil, c.boot()
	default:
		return nil, errors.New("不支持的命令或参数")
	}
}

func main() {
	data, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if data != nil {
		if err = json.NewEncoder(os.Stdout).Encode(data); err != nil {
			os.Exit(1)
		}
	}
}
