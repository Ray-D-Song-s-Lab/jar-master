package postgresbackuputil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// EnsureRestoreInstructions writes deterministic, password-free restore
// instructions beside a backup set. The generated commands deliberately leave
// credentials to the operator's .pgpass/PGPASSWORD-safe mechanism.
func EnsureRestoreInstructions(setRoot, setID, pointInTime string, tablespaceMappings ...[]string) error {
	manifest, _ := ReadBackupManifest(setRoot)
	inputs := make([]string, 0, len(manifest.Runs))
	for _, run := range manifest.Runs {
		if run.Path != "" {
			inputs = append(inputs, filepath.ToSlash(filepath.Join("$SET_ROOT", filepath.FromSlash(run.Path))))
		}
	}
	if len(inputs) == 0 {
		inputs = []string{"$SET_ROOT/full"}
	}
	targetTime := ""
	if strings.TrimSpace(pointInTime) != "" {
		parsed, err := time.Parse(time.RFC3339, pointInTime)
		if err != nil {
			return fmt.Errorf("PITR 时间必须是 RFC3339: %w", err)
		}
		targetTime = parsed.UTC().Format("2006-01-02 15:04:05.999999+00")
	}
	mappings := []string{}
	if len(tablespaceMappings) > 0 {
		mappings = append(mappings, tablespaceMappings[0]...)
	} else {
		mappings = append(mappings, manifest.TablespaceMappings...)
	}
	sh := renderRestoreShell(setID, inputs, mappings, targetTime, restoreWALDirExpr(manifest))
	ps1 := renderRestorePowerShell(setID, inputs, mappings, targetTime, restoreWALDirExpr(manifest))
	if err := os.WriteFile(filepath.Join(setRoot, "restore-instructions.sh"), []byte(sh), 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(setRoot, "restore-instructions.ps1"), []byte(ps1), 0600); err != nil {
		return err
	}
	if manifest.Version == ManifestVersion {
		if len(tablespaceMappings) > 0 {
			manifest.TablespaceMappings = append([]string(nil), mappings...)
		}
		manifest.Recovery.InstructionsSh = "restore-instructions.sh"
		manifest.Recovery.InstructionsPS1 = "restore-instructions.ps1"
		if err := WriteBackupManifest(setRoot, manifest); err != nil {
			return err
		}
	}
	return nil
}

func renderRestoreShell(setID string, inputs, mappings []string, targetTime string, walDirExpr string) string {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\nset -euo pipefail\n\n")
	b.WriteString("# Passwords are intentionally not accepted by this script. Prepare .pgpass on the target host.\n")
	b.WriteString("BUNDLE_ROOT=${1:-.}\nSET_ROOT=\"$BUNDLE_ROOT/" + setID + "\"\nWAL_DIR=" + walDirExpr + "\nPGDATA=${PGDATA:?set PGDATA to the target cluster directory}\nPG_BIN=${PG_BIN:-/usr/lib/postgresql/17/bin}\nSTAGE=\"${PGDATA}.jarmaster-restore\"\n\n")
	b.WriteString("for input in ")
	for _, input := range inputs {
		b.WriteString("\"" + input + "\" ")
	}
	b.WriteString("; do \"$PG_BIN/pg_verifybackup\" --wal-directory=\"$WAL_DIR\" \"$input\"; done\n")
	b.WriteString("find \"$SET_ROOT\" \"$WAL_DIR\" -type f -print0 | sort -z | xargs -0 sha256sum > \"$BUNDLE_ROOT/SHA256SUMS.generated\"\n")
	b.WriteString("rm -rf \"$STAGE\"\nmkdir -p \"$STAGE\"\n\"$PG_BIN/pg_combinebackup\" -o \"$STAGE\" ")
	for _, mapping := range mappings {
		b.WriteString("--tablespace-mapping=\"" + mapping + "\" ")
	}
	for _, input := range inputs {
		b.WriteString("\"" + input + "\" ")
	}
	b.WriteString("\n")
	b.WriteString("systemctl stop postgresql 2>/dev/null || systemctl stop postgresql@* 2>/dev/null || true\n")
	b.WriteString("mv \"$PGDATA\" \"${PGDATA}.jarmaster-old\"\nmkdir -p \"$PGDATA\"\ncp -a \"$STAGE/.\" \"$PGDATA/\"\n")
	b.WriteString("cat >> \"$PGDATA/postgresql.auto.conf\" <<EOF\nrestore_command = 'cp ${WAL_DIR}/%f %p'\n")
	if targetTime == "" {
		b.WriteString("recovery_target = 'immediate'\n")
	} else {
		b.WriteString("recovery_target_time = '" + targetTime + "'\n")
	}
	b.WriteString("EOF\ntouch \"$PGDATA/recovery.signal\"\nsystemctl start postgresql 2>/dev/null || systemctl start postgresql@*\n\"$PG_BIN/pg_isready\" -d postgres\necho 'PostgreSQL restore completed; inspect the service and application before deleting the old PGDATA.'\n")
	return b.String()
}

func restoreWALDirExpr(manifest BackupManifest) string {
	if manifest.Recovery.Manual || IsRemoteSource(manifest.Source) || manifest.Platform == "windows" {
		return "\"$SET_ROOT/wal\""
	}
	return "\"$BUNDLE_ROOT/wal\""
}

func renderRestorePowerShell(setID string, inputs, mappings []string, targetTime string, walDirExpr string) string {
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'\n# Prepare a .pgpass/secure credential mechanism; no password is embedded here.\n")
	b.WriteString("$BundleRoot = if ($args.Count -gt 0) { $args[0] } else { (Get-Location).Path }\n")
	b.WriteString("$SetRoot = Join-Path $BundleRoot '" + setID + "'\n")
	if walDirExpr == "\"$SET_ROOT/wal\"" {
		b.WriteString("$WalDir = Join-Path $SetRoot 'wal'\n")
	} else {
		b.WriteString("$WalDir = Join-Path $BundleRoot 'wal'\n")
	}
	b.WriteString("$PgData = $env:PGDATA\nif ([string]::IsNullOrWhiteSpace($PgData)) { throw 'Set PGDATA before running this script' }\n$PgBin = if ($env:PG_BIN) { $env:PG_BIN } else { 'C:\\Program Files\\PostgreSQL\\17\\bin' }\n$Stage = \"$PgData.jarmaster-restore\"\n")
	for _, input := range inputs {
		p := strings.ReplaceAll(input, "$SET_ROOT", "$SetRoot")
		b.WriteString("& \"$PgBin\\pg_verifybackup.exe\" --wal-directory=\"$WalDir\" \"" + p + "\"\n")
	}
	b.WriteString("Get-ChildItem -File -Recurse $SetRoot, $WalDir | Get-FileHash -Algorithm SHA256 | Export-Csv (Join-Path $BundleRoot 'SHA256SUMS.generated.csv') -NoTypeInformation\n")
	b.WriteString("if (Test-Path $Stage) { Remove-Item -Recurse -Force $Stage }\nNew-Item -ItemType Directory -Force $Stage | Out-Null\n$combine = @('-o', $Stage)\n")
	for _, mapping := range mappings {
		b.WriteString("$combine += @('--tablespace-mapping', '" + strings.ReplaceAll(mapping, "'", "''") + "')\n")
	}
	for _, input := range inputs {
		p := strings.ReplaceAll(input, "$SET_ROOT", "$SetRoot")
		b.WriteString("$combine += '" + strings.ReplaceAll(p, "'", "''") + "'\n")
	}
	b.WriteString("& \"$PgBin\\pg_combinebackup.exe\" @combine\n$ServiceName = $env:PG_SERVICE_NAME\nif ([string]::IsNullOrWhiteSpace($ServiceName)) { throw 'Set PG_SERVICE_NAME before running this script' }\nStop-Service -Name $ServiceName -ErrorAction Stop\nif (Test-Path \"$PgData.old\") { Remove-Item -Recurse -Force \"$PgData.old\" }\nMove-Item $PgData \"$PgData.old\"\nNew-Item -ItemType Directory -Force $PgData | Out-Null\nCopy-Item -Recurse -Force (Join-Path $Stage '*') $PgData\n")
	// PostgreSQL treats backslashes as escapes inside single-quoted config
	// values. Normalize the Windows archive path before writing the recovery
	// command so the manual PowerShell fallback can also read WAL files.
	b.WriteString("$RestoreWalDir = $WalDir -replace '\\\\', '/'\n")
	b.WriteString("Add-Content (Join-Path $PgData 'postgresql.auto.conf') \"restore_command = 'copy `\"$RestoreWalDir/%f`\" `\"%p`\"'\"\n")
	if targetTime == "" {
		b.WriteString("Add-Content (Join-Path $PgData 'postgresql.auto.conf') \"recovery_target = 'immediate'\"\n")
	} else {
		b.WriteString("Add-Content (Join-Path $PgData 'postgresql.auto.conf') \"recovery_target_time = '" + targetTime + "'\"\n")
	}
	b.WriteString("New-Item -ItemType File -Force (Join-Path $PgData 'recovery.signal') | Out-Null\nStart-Service -Name $ServiceName\n& \"$PgBin\\pg_isready.exe\" -d postgres\nWrite-Host 'PostgreSQL restore completed; inspect the service before deleting the old PGDATA.'\n")
	return b.String()
}
