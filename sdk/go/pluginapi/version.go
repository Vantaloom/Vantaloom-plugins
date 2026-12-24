// Package pluginapi 是插件与底座之间的接口版本：plugin.json 的 "api" 字段写它，安装、启动和载入界面时核对。
//
// 接口 = 插件公开面（packages/plugin-sdk/SURFACE.md）+ 握手与宿主能力（sdk/SKILL.md）+ proto。只加东西升次版本，
// 删、改名、改含义升主版本。
package pluginapi

import (
	"fmt"
	"strconv"
	"strings"
)

// Version 是这一版底座提供的接口。
const Version = "1.2"

// Undeclared 是没写 "api" 的插件按哪一版算：字段从 1.1 才有。
const Undeclared = "1.0"

// Mismatch 说明插件和底座对不上，以及该更新哪一边。
type Mismatch struct {
	Declared string
	Host     string
	// HostTooOld：插件要的接口比底座新，更新底座；否则是底座已经不支持它，等插件更新。
	HostTooOld bool
}

func (e *Mismatch) Error() string {
	if e.HostTooOld {
		return fmt.Sprintf("插件需要接口 %s，当前 Vantaloom 只有 %s，先更新 Vantaloom", e.Declared, e.Host)
	}
	return fmt.Sprintf("插件按接口 %s 写的，当前 Vantaloom（%s）已不支持，要等插件更新", e.Declared, e.Host)
}

// Check 核对插件声明的接口版本：主版本相同时底座的次版本不能低于它；底座另外支持上一个主版本的全部插件。
func Check(declared string) error { return check(declared, Version) }

func check(declared, host string) error {
	if strings.TrimSpace(declared) == "" {
		declared = Undeclared
	}
	major, minor, err := parse(declared)
	if err != nil {
		return err
	}
	hostMajor, hostMinor, err := parse(host)
	if err != nil {
		return err
	}
	if major > hostMajor || (major == hostMajor && minor > hostMinor) {
		return &Mismatch{Declared: declared, Host: host, HostTooOld: true}
	}
	if major < hostMajor-1 {
		return &Mismatch{Declared: declared, Host: host}
	}
	return nil
}

func parse(version string) (major, minor int, err error) {
	a, b, ok := strings.Cut(strings.TrimSpace(version), ".")
	if ok {
		major, err = strconv.Atoi(a)
		if err == nil {
			minor, err = strconv.Atoi(b)
		}
	}
	if !ok || err != nil || major < 1 || minor < 0 {
		return 0, 0, fmt.Errorf("接口版本 %q 写法不对，应为 主版本.次版本，如 %q", version, Version)
	}
	return major, minor, nil
}
