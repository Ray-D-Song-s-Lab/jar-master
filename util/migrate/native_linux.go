package migrate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	native "jarmaster-go/appservice/nativeservice"
	db "jarmaster-go/db/nativeservice"
)

func (p *inventory) addNativeServices() error {
	path := filepath.Join(legacyRoot, db.DatabaseFile)
	if _, err := managedFile(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := secureDir(filepath.Dir(path)); err != nil {
		return err
	}
	store, err := db.Open(legacyRoot, true)
	if err != nil {
		return err
	}
	defer store.Close()
	services, err := store.List()
	if err != nil {
		return err
	}
	for _, item := range services {
		if !native.ValidID(item.ID) || item.Last.Pending() {
			return fmt.Errorf("独立二进制服务 %s 有无效记录或未收尾的操作，请先在服务部署页面处理", item.ID)
		}
		if err := p.checkNativeConfig(item.ID, item.Draft); err != nil {
			return err
		}
		if item.Active != nil {
			if !native.ValidID(item.Active.Version) {
				return fmt.Errorf("独立二进制服务 %s 的当前版本无效", item.ID)
			}
			if err := p.checkNativeConfig(item.ID, item.Active.Config); err != nil {
				return err
			}
		}
		name := native.UnitName(item.ID)
		props, err := properties(name)
		if err != nil {
			return err
		}
		if props["LoadState"] == "not-found" {
			unit := filepath.Join(unitDir, name+".service")
			if _, err := os.Lstat(unit); !os.IsNotExist(err) {
				return fmt.Errorf("无法确认独立二进制服务归属: %s", unit)
			}
			continue
		}
		if item.Active == nil {
			return fmt.Errorf("独立二进制服务 %s 缺少当前版本记录", name)
		}
		binary := filepath.Join(legacyRoot, db.Directory, item.ID, "versions", item.Active.Version)
		if _, err := managedFile(binary); err != nil {
			return err
		}
		if _, err := managedFile(filepath.Join(legacyRoot, db.Directory, item.ID, "environment")); err != nil {
			return err
		}
		if props["WorkingDirectory"] != native.DataDir(legacyRoot, item.ID) {
			return fmt.Errorf("独立二进制服务 %s 的工作目录与已知布局不一致", name)
		}
		if err := p.addService(name, props, binary, []string{p.Target}); err != nil {
			return err
		}
		file := &p.Files[len(p.Files)-1]
		if !bytes.Equal(file.Before, native.LinuxUnit(legacyRoot, item.ID, *item.Active, false)) {
			return fmt.Errorf("独立二进制服务定义已被修改，拒绝自动迁移: %s", file.Path)
		}
		file.After = native.LinuxUnit(p.Target, item.ID, *item.Active, true)
	}
	p.NativeServices = len(services) > 0
	return nil
}

func (p *inventory) checkNativeConfig(id string, config db.Config) error {
	for _, arg := range config.Args {
		if p.rewrite(arg) != arg {
			return fmt.Errorf("独立二进制服务 %s 的启动参数引用待迁移路径，请改用相对路径", id)
		}
	}
	for key, value := range config.Env {
		if p.rewrite(value) != value {
			return fmt.Errorf("独立二进制服务 %s 的环境变量 %s 引用待迁移路径，请改用相对路径", id, key)
		}
	}
	return nil
}
