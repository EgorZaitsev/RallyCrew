# Regenerate the icon object only when rallycrew.ico changes.
# Run from a Windows SDK developer shell with rc.exe on PATH.
$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
$resource = Join-Path ([IO.Path]::GetTempPath()) ("RallyCrew-" + [guid]::NewGuid() + ".res")
try {
    & rc.exe /nologo /fo $resource rallycrew.rc
    if ($LASTEXITCODE) { throw 'Windows resource compilation failed' }
    $object = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../icon_windows_amd64.syso'))
    $converter = Join-Path $env:SystemRoot 'Microsoft.NET/Framework64/v4.0.30319/cvtres.exe'
    & $converter /nologo /machine:x64 "/out:$object" $resource
    if ($LASTEXITCODE) { throw 'COFF conversion failed' }

    # The .NET SDK emits @comp.id as an absolute symbol. It identifies the
    # compiler and has no runtime references. Mark it as debug metadata,
    # which the Go PE linker skips when loading this object.
    $bytes = [IO.File]::ReadAllBytes($object)
    $symbols = [BitConverter]::ToInt32($bytes, 8)
    if ([Text.Encoding]::ASCII.GetString($bytes, $symbols, 8) -eq '@comp.id') {
        [BitConverter]::GetBytes([int16]-2).CopyTo($bytes, $symbols + 12)
        [IO.File]::WriteAllBytes($object, $bytes)
    }
} finally {
    if (Test-Path -LiteralPath $resource) { Remove-Item -LiteralPath $resource }
    Pop-Location
}
