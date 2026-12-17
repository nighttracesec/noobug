# Windows 11 installation and validation

Use Go 1.26.8 or a compatible Go 1.26 patch. From the project directory:

```powershell
go build -o .\noobug.exe .\cmd\noobug
```

Place the executable in a user-controlled directory. The default database is `%LOCALAPPDATA%\NOOBUG\evidence.sqlite3`; a custom path can be selected with `--db PATH` or `NOOBUG_DB`.

Examples:

```powershell
.\noobug.exe --help
.\noobug.exe capture -- pwsh.exe -NoProfile -Command "Write-Output 'smoke test'"
.\noobug.exe runs --since 7d
.\noobug.exe doctor
```

The shell in the example is explicitly requested as the command. NOOBUG itself does not insert one.

## ACL review

The default folder is under LocalAppData. NOOBUG protects its dedicated default data directory with a DACL for the current user, SYSTEM, and Administrators. Custom `--db` paths remain user-managed. Inspect the effective access list with:

```powershell
Get-Acl "$env:LOCALAPPDATA\NOOBUG" | Format-List Owner,Access
Get-Acl "$env:LOCALAPPDATA\NOOBUG\evidence.sqlite3" | Format-List Owner,Access
```

The behavior of process sampling and signaling is documented in [the threat model](THREAT_MODEL.md). Run the native acceptance suite from PowerShell:

```powershell
./scripts/test-windows.ps1
```

The script runs tests, vet, a CLI capture/doctor/export/import smoke flow, and prints the ACLs used by the acceptance fixture. `-CompileOnly` compiles without running tests; it is not Windows runtime validation. Do not disable Application Control to run NOOBUG. Use the prepared native Windows CI runner when local policy blocks generated executables.
