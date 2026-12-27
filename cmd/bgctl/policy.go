// SPDX-License-Identifier: GPL-2.0-only
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	flagOn       = 1
	flagHarden   = 2
	flagRoot     = 4
	maxConfig    = 60 * 1024
	maxTargets   = 32
	maxTemplates = 32
	maxApps      = 128
)

var (
	keyRE     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	packageRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
)

type Target struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // all, device or path
	Path string `json:"path"`
}

type Rules map[string]uint8 // 1 = deny read, 2 = deny write, 3 = deny both

type Template struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Base  uint8  `json:"base"`
	Rules Rules  `json:"rules"`
}

type App struct {
	UID      uint32   `json:"uid"`
	Packages []string `json:"packages"`
	Template string   `json:"template"` // empty tracks the global default
	Rules    Rules    `json:"rules"`
}

type Policy struct {
	Version   uint32     `json:"version"`
	Revision  uint32     `json:"revision"`
	Enabled   bool       `json:"enabled"`
	Harden    bool       `json:"harden"`
	Default   string     `json:"default"`
	Targets   []Target   `json:"targets"`
	Templates []Template `json:"templates"`
	Apps      []App      `json:"apps"`
}

func defaults() Policy {
	return Policy{
		Version: 1, Harden: true, Default: "balanced",
		Targets: []Target{
			{"blocks", "全部块设备", "all", "*"},
			{"adb", "模块与配置", "path", "/data/adb"},
			{"selinux", "SELinux 控制", "path", "/sys/fs/selinux"},
			{"sysctl", "内核参数", "path", "/proc/sys"},
		},
		Templates: []Template{
			{"balanced", "日常防护", 2, Rules{"blocks": 3}},
			{"strict", "全部拦截", 3, Rules{}},
			{"readonly", "仅读取", 2, Rules{}},
			{"pass", "不限制读写", 0, Rules{}},
		},
		Apps: []App{},
	}
}

func decode(data []byte, v any) error {
	if len(data) == 0 || len(data) > maxConfig || !utf8.Valid(data) {
		return errors.New("配置为空、过大或编码无效")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("配置格式无效 (%w)", err)
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("配置含多余数据")
	}
	return nil
}

func printable(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
	}) < 0
}

func validName(s string) bool { return printable(s) && utf8.RuneCountInString(s) <= 40 }

func targetOK(t Target) bool {
	if !keyRE.MatchString(t.ID) || !validName(t.Name) {
		return false
	}
	if t.Kind == "all" {
		return t.Path == "*"
	}
	if t.Kind != "device" && t.Kind != "path" {
		return false
	}
	return len(t.Path) <= 384 && printable(t.Path) && filepath.IsAbs(t.Path) &&
		filepath.Clean(t.Path) == t.Path && t.Path != "/" &&
		(t.Kind != "device" || strings.HasPrefix(t.Path, "/dev/"))
}

func scopeUID(uid uint32) bool {
	return uid == 2000 || (uid < 2147483648 && uid%100000 >= 10000 && uid%100000 <= 19999)
}

func (p *Policy) validate() error {
	if p.Version != 1 || len(p.Targets) < 1 || len(p.Targets) > maxTargets ||
		len(p.Templates) < 1 || len(p.Templates) > maxTemplates || p.Apps == nil || len(p.Apps) > maxApps {
		return errors.New("需要 1–32 个目标、1–32 个模板和至多 128 条应用规则")
	}
	targets, paths := map[string]bool{}, map[string]bool{}
	for _, t := range p.Targets {
		if !targetOK(t) || targets[t.ID] || paths[t.Path] {
			return fmt.Errorf("目标重复或无效 %q", t.Path)
		}
		targets[t.ID], paths[t.Path] = true, true
	}
	valid := func(r Rules) bool {
		if r == nil {
			return false
		}
		for id, bits := range r {
			if !targets[id] || bits > 3 {
				return false
			}
		}
		return true
	}
	templates, names := map[string]bool{}, map[string]bool{}
	for _, t := range p.Templates {
		if !keyRE.MatchString(t.ID) || templates[t.ID] || !validName(t.Name) ||
			names[t.Name] || t.Base > 3 || !valid(t.Rules) {
			return fmt.Errorf("模板重复或无效 %q", t.Name)
		}
		templates[t.ID], names[t.Name] = true, true
	}
	if !templates[p.Default] {
		return errors.New("默认模板不存在")
	}
	uids := map[uint32]bool{}
	for _, a := range p.Apps {
		if !scopeUID(a.UID) || uids[a.UID] || len(a.Packages) == 0 || !valid(a.Rules) ||
			(a.Template != "" && !templates[a.Template]) {
			return fmt.Errorf("应用规则无效或 UID 重复 (%d)", a.UID)
		}
		for j, name := range a.Packages {
			if !packageRE.MatchString(name) || len(name) > 255 || (j > 0 && name <= a.Packages[j-1]) {
				return fmt.Errorf("应用包名无效 (%d)", a.UID)
			}
		}
		uids[a.UID] = true
	}
	return nil
}

// Verify all targets before changing a live policy. The kernel independently
// resolves them under the manager's global mount namespace and pins the result.
func (p *Policy) resolve() error {
	for _, t := range p.Targets {
		if t.Kind == "all" {
			continue
		}
		st, err := os.Stat(t.Path)
		if err != nil {
			return fmt.Errorf("无法解析目标 %s (%w)", t.Path, err)
		}
		block := st.Mode()&os.ModeDevice != 0 && st.Mode()&os.ModeCharDevice == 0
		if (t.Kind == "device") != block {
			return fmt.Errorf("目标类型不符，请检查 %s", t.Path)
		}
	}
	return nil
}

type rule struct{ UID, Read, Write uint32 }

func (p *Policy) rules() []rule {
	templates := map[string]Template{}
	for _, t := range p.Templates {
		templates[t.ID] = t
	}
	compile := func(a App) rule {
		template := a.Template
		if template == "" {
			template = p.Default
		}
		t := templates[template]
		r := rule{UID: a.UID}
		for i, target := range p.Targets {
			bits := t.Base
			if b, ok := t.Rules[target.ID]; ok {
				bits = b
			}
			if b, ok := a.Rules[target.ID]; ok {
				bits = b
			}
			if bits&1 != 0 {
				r.Read |= 1 << i
			}
			if bits&2 != 0 {
				r.Write |= 1 << i
			}
		}
		return r
	}
	rules := []rule{compile(App{})}
	for _, a := range p.Apps {
		rules = append(rules, compile(a))
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].UID < rules[j].UID })
	return rules
}

func (p *Policy) flags(extraRoot bool) uint32 {
	if !p.Enabled {
		return 0
	}
	var f uint32 = flagOn
	if p.Harden {
		f |= flagHarden
	}
	if extraRoot {
		f |= flagRoot
	}
	return f
}

func (p *Policy) frame(gen, owner uint32, extraRoot bool) []byte {
	var b bytes.Buffer
	if !p.Enabled {
		fmt.Fprintf(&b, "BG1\t%d\t%d\t%d\t0\t0\t0\n", gen, owner, p.Revision)
		return b.Bytes()
	}
	rules := p.rules()
	fmt.Fprintf(&b, "BG1\t%d\t%d\t%d\t%d\t%d\t%d\n", gen, owner, p.Revision, p.flags(extraRoot), len(p.Targets), len(rules))
	for _, t := range p.Targets {
		fmt.Fprintf(&b, "%c\t%s\n", t.Kind[0], t.Path)
	}
	for _, r := range rules {
		fmt.Fprintf(&b, "%d\t%d\t%d\n", r.UID, r.Read, r.Write)
	}
	return b.Bytes()
}
