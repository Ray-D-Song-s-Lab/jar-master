package chrootdb

import (
	"fmt"
	"jarmaster-go/util/pathutil"
)

// Install unpacks the bundle and runs its install.sh, forwarding every line the
// script prints to onProgress. It returns the connection settings read back
// from the credentials file the script wrote.
func (k Kind) Install(options InstallOptions, onProgress func(string)) (Result, error) {
	options, err := k.resolveOptions(options)
	if err != nil {
		return Result{}, err
	}
	if onProgress != nil {
		onProgress(fmt.Sprintf("安装目录: %s，数据目录: %s，端口: %s",
			options.InstallPath, options.DataPath, options.Port))
	}

	install := func(script string) []string { return k.installArgs(script, options) }
	if err := k.RunInstall(install, k.InstallEnv(options), onProgress); err != nil {
		return Result{}, err
	}

	credentials, err := k.ReadCredentials()
	if err != nil {
		return Result{}, err
	}
	return Result{
		Host:     "127.0.0.1",
		Port:     options.Port,
		User:     credentials.User,
		Password: credentials.Password,
	}, nil
}

// resolveOptions fills in the upstream defaults and rejects paths the bundled
// scripts cannot handle. Validation lives here as well as in the API layer so
// that paths edited straight into the YAML are checked too.
func (k Kind) resolveOptions(options InstallOptions) (InstallOptions, error) {
	if options.InstallPath == "" {
		options.InstallPath = k.DefaultInstallPath()
	}
	if options.DataPath == "" {
		options.DataPath = k.DefaultDataPath()
	}
	if options.Port == "" {
		options.Port = k.DefaultPort
	}
	if options.Listen == "" {
		options.Listen = k.ListenDefault
	}
	installPath, err := pathutil.ValidateInstallPath(k.Label+" ", options.InstallPath)
	if err != nil {
		return options, err
	}
	dataPath, err := pathutil.ValidateInstallPath(k.Label+"数据", options.DataPath)
	if err != nil {
		return options, err
	}
	options.InstallPath = installPath
	options.DataPath = dataPath
	return options, nil
}
