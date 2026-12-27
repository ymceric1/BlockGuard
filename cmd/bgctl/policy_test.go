// SPDX-License-Identifier: GPL-2.0-only
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func exampleApp(id uint32, template string, rules Rules) App {
	return App{id, []string{fmt.Sprintf("test.app%d", id%100000)}, template, rules}
}

func inventoryForTests() Inventory {
	return Inventory{10001, map[uint32][]string{
		10001: {"me.weishu.kernelsu"}, 10002: {"test.app10002"}, 10003: {"test.app10003"}, 2000: {"com.android.shell"},
	}}
}

func TestTemplatePrecedenceAndWire(t *testing.T) {
	p := defaults()
	p.Enabled = true
	p.Apps = []App{exampleApp(110003, "pass", Rules{"adb": 1}), exampleApp(10002, "", Rules{"blocks": 0, "sysctl": 3})}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	got := string(p.frame(8, 10001, true))
	want := "BG1\t8\t10001\t0\t7\t4\t3\na\t*\np\t/data/adb\np\t/sys/fs/selinux\np\t/proc/sys\n0\t1\t15\n10002\t8\t14\n110003\t2\t0\n"
	if got != want {
		t.Fatalf("frame:\n%q\nwant:\n%q", got, want)
	}
	p.Templates[0].Rules["adb"] = 3
	p.Templates[0].Rules["blocks"] = 1
	if rules := p.rules(); rules[1].Read != 10 || rules[1].Write != 14 || rules[2].Read != 2 {
		t.Fatal(rules)
	}
	p.Enabled = false
	if frame := string(p.frame(12, 10001, true)); frame != "BG1\t12\t10001\t0\t0\t0\t0\n" {
		t.Fatal(frame)
	}
}

func TestTargetLimits(t *testing.T) {
	p := defaults()
	for i := 4; i < maxTargets; i++ {
		p.Targets = append(p.Targets, Target{fmt.Sprint("p", i), "test", "path", fmt.Sprint("/test-", i)})
	}
	p.Default = "strict"
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	if r := p.rules()[0]; r.Read != ^uint32(0) || r.Write != ^uint32(0) {
		t.Fatal(r)
	}
	p.Targets = append(p.Targets, Target{"x", "x", "path", "/x"})
	if p.validate() == nil {
		t.Fatal("33 targets accepted")
	}
}

func TestRejectMalformedPolicy(t *testing.T) {
	for name, change := range map[string]func(*Policy){
		"version":          func(p *Policy) { p.Version = 2 },
		"unknown template": func(p *Policy) { p.Default = "x" },
		"target reuse":     func(p *Policy) { p.Targets[1].ID = "blocks" },
		"unknown target":   func(p *Policy) { p.Templates[0].Rules["x"] = 2 },
		"invalid mask":     func(p *Policy) { p.Templates[0].Rules["blocks"] = 4 },
		"invalid base":     func(p *Policy) { p.Templates[0].Base = 4 },
		"control in name":  func(p *Policy) { p.Templates[0].Name = "x\u202ey" },
		"missing rules":    func(p *Policy) { p.Templates[0].Rules = nil },
		"duplicate uid": func(p *Policy) {
			p.Apps = []App{exampleApp(10002, "pass", Rules{}), exampleApp(10002, "strict", Rules{})}
		},
		"system uid":    func(p *Policy) { p.Apps = []App{exampleApp(1000, "pass", Rules{})} },
		"bad package":   func(p *Policy) { p.Apps = []App{{10002, []string{"a.b;c"}, "", Rules{}}} },
		"bad reference": func(p *Policy) { p.Apps = []App{exampleApp(10003, "missing", Rules{})} },
	} {
		t.Run(name, func(t *testing.T) {
			p := defaults()
			change(&p)
			if p.validate() == nil {
				t.Error("accepted malformed policy")
			}
		})
	}
	for _, path := range []string{"x", "/", "//x", "/a/../b", "/a/", "/a\np\t/b", "/foo\000bar", "/" + strings.Repeat("a", 384)} {
		if targetOK(Target{"path", "路径", "path", path}) {
			t.Errorf("accepted %q", path)
		}
	}
	for _, bad := range []string{`{"unknown":1}`, `{}{}`, "", strings.Repeat("x", maxConfig+1)} {
		if decode([]byte(bad), new(Policy)) == nil {
			t.Error("bad JSON accepted")
		}
	}
}

func TestPackagesAndProfiles(t *testing.T) {
	const input = "me.weishu.kernelsu 10001 0 ...\ntest.second 10002 0 ..\ntest.first 10002 0 ..\ninvalid 0\n"
	inv, err := scanPackages(strings.NewReader(input), managerPackage)
	if err != nil {
		t.Fatal(err)
	}
	groups := inv.groups("package:test.first uid:10002,110002\npackage:other.app uid:110002\npackage:test.second uid:210003\n")
	if len(groups) != 3 || groups[0].UID != 2000 || groups[2].UID != 110002 ||
		!slices.Equal(groups[1].Packages, []string{"test.first", "test.second"}) {
		t.Fatal(groups)
	}
	if _, err = scanPackages(strings.NewReader(input+"test.shared 10001\n"), managerPackage); err == nil {
		t.Error("shared manager accepted")
	}
	p := defaults()
	p.Apps = []App{exampleApp(10002, "pass", Rules{}), exampleApp(110002, "strict", Rules{})}
	eff, stale := inv.effective(p)
	if len(stale) != 2 || eff.rules()[1] != p.rules()[0].withUID(10002) || eff.rules()[2].Read != 15 {
		t.Fatalf("unsafe UID reuse: %v", eff.rules())
	}
	if len(p.Apps[0].Rules) != 0 {
		t.Error("saved rule mutated by stale handling")
	}
}

func (r rule) withUID(uid uint32) rule { r.UID = uid; return r }

func TestKMI(t *testing.T) {
	for release, want := range map[string]string{
		"5.10.205-android12-9-00001-gabc":            "android12-5.10-9",
		"5.15.180-android13-8-o-01179-g408877dae2c9": "android13-5.15-8",
		"6.12.10-android16-1":                        "android16-6.12-1",
		"6.18.2-android17-5-vendor":                  "android17-6.18-5",
		"5.15.190-custom":                            "", "6.1.0-android14": "android14-6.1",
	} {
		if kmi(release) != want {
			t.Error(release, kmi(release))
		}
	}
}

type mockDevice struct {
	live         Status
	last         Policy
	fail, absent bool
}

func (d *mockDevice) status() (Status, error) {
	if d.absent {
		return Status{}, os.ErrNotExist
	}
	return d.live, nil
}
func (d *mockDevice) publish(p Policy, gen, owner uint32, extra bool) error {
	if d.fail || d.live.Generation != gen {
		return errors.New("rejected")
	}
	d.live.Flags = p.flags(extra)
	d.live.Revision = p.Revision
	d.live.Generation++
	d.live.Owner = owner
	d.last = p
	return nil
}

func controllerForTests(t *testing.T) (Controller, *mockDevice) {
	t.Helper()
	s, e := lockedStore(filepath.Join(t.TempDir(), "store"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.lock.Close() })
	d := &mockDevice{}
	return Controller{s, d, inventoryForTests()}, d
}

func TestTransactionAndBoot(t *testing.T) {
	c, d := controllerForTests(t)
	if err := c.boot(); err != nil {
		t.Fatal(err)
	}
	if err := c.boot(); err == nil {
		t.Fatal("double boot accepted")
	}
	p := defaults()
	p.Enabled = true
	p.Targets = p.Targets[:1]
	req := Update{Generation: 1, Policy: p, IncludeRoot: true}
	if c.apply(req) == nil {
		t.Fatal("unattributed root could write")
	}
	d.live.Origin = 10001
	if err := c.apply(req); err != nil {
		t.Fatal(err)
	}
	if d.live.Flags != 7 || d.live.Generation != 2 {
		t.Fatal(d.live)
	}
	if c.apply(req) == nil {
		t.Fatal("stale config accepted")
	}
	prev, _ := os.ReadFile(c.store.path())
	req.Generation = 2
	req.Policy.Revision = 1
	req.Policy.Enabled = false
	req.IncludeRoot = false
	d.fail = true
	if c.apply(req) == nil {
		t.Fatal("failed publish was treated as active")
	}
	stored, _ := os.ReadFile(c.store.path())
	if !bytes.Equal(stored, prev) {
		t.Fatal("failure overwrote policy")
	}
	d.fail = false
	req.Generation = 1
	if c.apply(req) == nil {
		t.Fatal("stale kernel generation accepted")
	}
	req.Generation = 2
	if err := c.apply(req); err != nil || d.live.Flags != 0 {
		t.Fatal(err, d.live)
	}
	req.Generation = 3
	req.Policy.Revision = 2
	req.Policy.Enabled = true
	if err := c.apply(req); err != nil {
		t.Fatal(err)
	}
	d.live = Status{}
	if err := c.boot(); err != nil || d.live.Flags != 3 {
		t.Fatal(err, d.live)
	}
}

func TestNoBackendAndCorruption(t *testing.T) {
	c, d := controllerForTests(t)
	d.absent = true
	p := defaults()
	p.Enabled = true
	if c.apply(Update{Policy: p}) == nil {
		t.Fatal("enabled without kernel")
	}
	p.Enabled = false
	if err := c.apply(Update{Policy: p}); err != nil {
		t.Fatal(err)
	}
	if v := c.snapshot(); v.Live != nil || !v.Writable || v.Warning == "" || v.Policy.Revision != 1 {
		t.Fatal(v)
	}
	if err := os.WriteFile(c.store.path(), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if !c.snapshot().Corrupt || c.apply(Update{Policy: p}) == nil {
		t.Fatal("broken policy overwritten")
	}
	if err := c.apply(Update{Policy: p, Repair: true}); err != nil {
		t.Fatal(err)
	}
}

func TestTargetFailureFallback(t *testing.T) {
	c, d := controllerForTests(t)
	p := defaults()
	p.Enabled = true
	p.Revision = 3
	p.Targets[1].Path = filepath.Join(t.TempDir(), "missing")
	b, _ := json.Marshal(p)
	if err := os.WriteFile(c.store.path(), b, 0600); err != nil {
		t.Fatal(err)
	}
	if c.boot() == nil || !d.last.Enabled || len(d.last.Targets) != 1 || d.last.Default != "strict" {
		t.Fatal(d.last)
	}
	if c.snapshot().Warning == "" {
		t.Fatal("silent fallback")
	}
}

func TestUpdateEncoding(t *testing.T) {
	p := defaults()
	p.Targets[1].Path = "/data/local/文件 '$(ignored)'"
	p.Templates[0].Name = "用户 <测试>"
	b, _ := json.Marshal(Update{Policy: p})
	encoded := base64.RawURLEncoding.EncodeToString(b)
	got, err := readUpdate(encoded)
	if err != nil || got.Policy.Targets[1] != p.Targets[1] {
		t.Fatal(err)
	}
	if _, err := readUpdate("not;safe"); err == nil {
		t.Fatal("invalid transport")
	}
}
