package migrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	native "jarmaster-go/appservice/nativeservice"
	"jarmaster-go/util/installlayout"
	"jarmaster-go/util/selinuxtools"
)

type labelRule struct{ Pattern, Type string }

var componentKeys = []string{"PREFIX", "DATA_DIR", "CONF_DIR", "CERTS_DIR", "WWW_DIR", "LOG_DIR", "CREDENTIALS"}

func componentRecord(c component) (string, []byte) {
	parent := filepath.Dir(c.Paths["CREDENTIALS"])
	if c.Name == "nginx" {
		parent = filepath.Dir(c.Paths["CONF_DIR"])
	}
	name := strings.TrimPrefix(c.Unit, "chroot-")
	var body strings.Builder
	fmt.Fprintf(&body, "VERSION=1\nCOMPONENT=%s\nSERVICE_NAME=%s\n", name, c.Unit)
	for _, key := range componentKeys {
		fmt.Fprintf(&body, "%s=%s\n", key, c.Paths[key])
	}
	return filepath.Join(parent, ".install-layout-"+c.Unit), []byte(body.String())
}

func (t *transaction) writeLayout() error {
	if err := os.Chmod(filepath.Join(t.Target, "run/database"), 0700); err != nil {
		return err
	}
	for _, c := range t.Components {
		file, data := componentRecord(c)
		if inside(file, t.Target) {
			if err := atomicFile(file, data, 0600); err != nil {
				return err
			}
		}
		if path := c.Paths["CREDENTIALS"]; inside(path, t.Target) {
			if _, err := readManaged(path); err != nil {
				return err
			}
			if err := os.Chmod(path, 0600); err != nil {
				return err
			}
		}
	}
	data, err := json.Marshal(installlayout.Record{Version: 1, Root: t.Target})
	if err != nil {
		return err
	}
	return atomicFile(filepath.Join(t.Target, installlayout.Marker), data, 0600)
}

func checkLabelTools() error {
	enabled, err := installlayout.SELinuxEnabled()
	if err != nil || !enabled {
		return err
	}
	return selinuxtools.Check()
}

func labelType(context string) string {
	fields := strings.Split(strings.TrimSpace(context), ":")
	if len(fields) < 3 {
		return ""
	}
	return fields[2]
}

func localLabels() (map[string]string, error) {
	list, err := run("semanage", "fcontext", "-l", "-C")
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for _, line := range strings.Split(list, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 {
			if label := labelType(fields[len(fields)-1]); label != "" {
				result[fields[0]] = label
			}
		}
	}
	return result, nil
}

func (t *transaction) applyLabels() error {
	enabled, err := installlayout.SELinuxEnabled()
	if err != nil || !enabled {
		return err
	}
	labels, err := localLabels()
	if err != nil {
		return err
	}
	type labelPath struct {
		path, label string
		tree        bool
	}
	paths := []labelPath{{t.Target, "usr_t", true}, {t.Executable, "bin_t", false}}
	for _, c := range t.Components {
		if prefix := c.Paths["PREFIX"]; inside(prefix, t.Target) {
			paths = append(paths, labelPath{filepath.Join(prefix, "bin"), "bin_t", true})
		}
		record, _ := componentRecord(c)
		if inside(record, t.Target) {
			paths = append(paths, labelPath{filepath.Dir(record), "etc_t", true})
		}
		for _, key := range []string{"DATA_DIR", "LOG_DIR", "WWW_DIR", "CONF_DIR", "CERTS_DIR"} {
			path := c.Paths[key]
			if !inside(path, t.Target) {
				continue
			}
			ref := "/etc/" + c.Unit
			switch key {
			case "DATA_DIR", "WWW_DIR":
				ref = "/var/lib/" + c.Unit
			case "LOG_DIR":
				ref = "/var/log/" + c.Unit
			}
			context, err := run("matchpathcon", "-n", ref)
			if err != nil {
				return err
			}
			label := labelType(context)
			if label == "" {
				return fmt.Errorf("无法识别 SELinux 标签: %s", ref)
			}
			paths = append(paths, labelPath{path, label, true})
		}
	}
	addRule := func(pattern, typ string) error {
		if label, exists := labels[pattern]; exists {
			if label != typ {
				return fmt.Errorf("SELinux 规则冲突: %s", pattern)
			}
			return nil
		}
		t.Labels = append(t.Labels, labelRule{pattern, typ})
		if err := t.save(); err != nil {
			return err
		}
		if _, err := run("semanage", "fcontext", "-a", "-t", typ, pattern); err != nil {
			return err
		}
		labels[pattern] = typ
		return nil
	}
	for _, item := range paths {
		pattern := regexp.QuoteMeta(item.path)
		if item.tree {
			pattern += "(/.*)?"
		}
		if err := addRule(pattern, item.label); err != nil {
			return err
		}
	}
	if t.NativeServices {
		for _, rule := range native.LinuxLabelRules(t.Target) {
			if err := addRule(rule.Pattern, rule.Type); err != nil {
				return err
			}
		}
	}
	if err := relabel(t.Target, true); err != nil {
		return err
	}
	for _, item := range paths {
		context, err := run("matchpathcon", "-n", item.path)
		if err != nil || labelType(context) != item.label {
			return fmt.Errorf("SELinux 规则未给路径应用预期标签 %s: %s", item.label, item.path)
		}
		if _, err := run("matchpathcon", "-V", item.path); err != nil {
			return err
		}
	}
	return nil
}

func (t *transaction) removeLabels() error {
	if len(t.Labels) == 0 {
		return nil
	}
	labels, err := localLabels()
	if err != nil {
		return err
	}
	for i := len(t.Labels) - 1; i >= 0; i-- {
		item := t.Labels[i]
		label, exists := labels[item.Pattern]
		if !exists {
			continue
		}
		if label != item.Type {
			return fmt.Errorf("迁移期间 SELinux 标签被修改: %s", item.Pattern)
		}
		if _, err := run("semanage", "fcontext", "-d", item.Pattern); err != nil {
			return err
		}
	}
	return nil
}

func relabel(path string, recursive bool) error { return installlayout.Relabel(path, recursive) }
