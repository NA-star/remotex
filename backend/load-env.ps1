Get-Content .env | ForEach-Object {
    if ($_ -match '^\s*#|^\s*$') { return }
    $parts = $_ -split '=', 2
    if ($parts.Count -eq 2) {
        $name = $parts[0].Trim()
        $value = $parts[1].Trim('"''')
        [Environment]::SetEnvironmentVariable($name, $value, 'Process')
    }
}
Write-Host "✅ .env file se environment variables load ho gaye."