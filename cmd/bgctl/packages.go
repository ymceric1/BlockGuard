// SPDX-License-Identifier: GPL-2.0-only
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Override at build time only for a trusted, differently packaged manager.
var managerPackage = "me.weishu.kernelsu"

type Group struct {
	UID      uint32   `json:"uid"`
	Packages []string `json:"packages"`
}

type Inventory struct {
	Owner uint32
	ByID  map[uint32][]string // Android app ID is shared across users.
}

func scanPackages(r io.Reader, manager string) (Inventory, error) {
	inv := Inventory{ByID: map[uint32][]string{2000: {"com.android.shell"}}}
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 4096), 1<<20)
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 2 || !packageRE.MatchString(f[0]) {
			continue
		}
		n, e := strconv.ParseUint(f[1], 10, 31)
		if e != nil || n < 10000 || n > 19999 {
			continue
		}
		id := uint32(n)
		inv.ByID[id] = append(inv.ByID[id], f[0])
		if f[0] == manager {
			if inv.Owner != 0 && inv.Owner != id {
				return Inventory{}, errors.New("管理器 UID 不唯一")
			}
			inv.Owner = id
		}
	}
	if err := s.Err(); err != nil {
		return Inventory{}, err
	}
	for id, names := range inv.ByID {
		sort.Strings(names)
		inv.ByID[id] = slices.Compact(names)
	}
	if inv.Owner == 0 || len(inv.ByID[inv.Owner]) != 1 {
		return inv, fmt.Errorf("找不到独立 UID 的管理器 %s", manager)
	}
	return inv, nil
}

func inventory() (Inventory, error) {
	f, err := os.Open("/data/system/packages.list")
	if err != nil {
		return Inventory{}, err
	}
	defer f.Close()
	return scanPackages(f, managerPackage)
}

var pmLine = regexp.MustCompile(`^package:([^ \t]+)[ \t]+uid:([0-9, ]+)$`)

// Obtain full user-specific UIDs from PackageManager after Android has booted.
// Treat packages.list as the source of group membership, even if PM omitted
// other packages in that shared UID from its output.
func (inv Inventory) groups(output string) []Group {
	ids := map[uint32]bool{}
	for id := range inv.ByID {
		ids[id] = true
	}
	for _, line := range strings.Split(output, "\n") {
		m := pmLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		for _, raw := range strings.Split(m[2], ",") {
			n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 31)
			uid := uint32(n)
			if err == nil && scopeUID(uid) && slices.Contains(inv.ByID[uid%100000], m[1]) {
				ids[uid] = true
			}
		}
	}
	list := make([]Group, 0, len(ids))
	for uid := range ids {
		if uid == inv.Owner {
			continue
		}
		list = append(list, Group{uid, inv.ByID[uid%100000]})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UID < list[j].UID })
	return list
}

func (inv Inventory) installed() ([]Group, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/system/bin/cmd", "package", "list", "packages", "-U", "--user", "all")
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	return inv.groups(string(data)), err == nil
}

// UID reuse or a new shared-UID member must never inherit a stale exemption.
// The union with the fallback is at least as restrictive as either policy.
func (inv Inventory) effective(p Policy) (Policy, []uint32) {
	result := p
	result.Apps = make([]App, 0, len(p.Apps))
	var stale []uint32
	fallback := p.rules()[0]
	for _, a := range p.Apps {
		if a.UID == inv.Owner {
			stale = append(stale, a.UID)
			continue
		}
		if !slices.Equal(a.Packages, inv.ByID[a.UID%100000]) {
			stale = append(stale, a.UID)
			single := p
			single.Apps = []App{a}
			old := single.rules()[1]
			a.Rules = Rules{}
			for i, t := range p.Targets {
				if (fallback.Read|old.Read)&(1<<i) != 0 {
					a.Rules[t.ID] |= 1
				}
				if (fallback.Write|old.Write)&(1<<i) != 0 {
					a.Rules[t.ID] |= 2
				}
			}
		}
		result.Apps = append(result.Apps, a)
	}
	return result, stale
}
