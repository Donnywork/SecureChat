"""Collect notices from the locked runtime dependencies beside each package."""
import json
from pathlib import Path
import subprocess
import sys

out = Path(sys.argv[1])
out.mkdir(parents=True, exist_ok=True)


def collect(label, source):
    files = sorted(f for f in source.iterdir() if f.is_file() and
                   f.name.upper().startswith(('LICENSE', 'LICENCE', 'COPYING', 'NOTICE', 'SQLITE_LICENSE')))
    if not files:
        raise SystemExit(f'Missing license for {label}')
    name = label.replace('/', '_') + '.txt'
    (out / name).write_bytes(label.encode() + b'\n\n' + b'\n\n'.join(f.read_bytes() for f in files))


collect('OpenSSL-4.1.0-sc1', Path('build/openssl-4.1.0-sc1'))
collect('SQLCipher-4.20.0', Path('build/sqlcipher-4.20.0'))
goroot = Path(subprocess.check_output(['go', 'env', 'GOROOT'], text=True).strip())
collect(subprocess.check_output(['go', 'env', 'GOVERSION'], text=True).strip(),
        goroot if (goroot / 'LICENSE').is_file() else goroot.parent)
modules = subprocess.check_output(['go', 'list', '-deps', '-tags', 'desktop,production,webkit2_41',
                                   '-f', '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}}|{{.Dir}}{{end}}{{end}}', '.'], text=True)
for line in sorted(set(modules.splitlines()) - {''}):
    name, path = line.split('|')
    collect(name, Path(path))
packages = json.loads(Path('frontend/package-lock.json').read_text())['packages']
for path, package in packages.items():
    if path and not any(package.get(flag) for flag in ('dev', 'optional', 'extraneous')):
        collect(path + '@' + package['version'], Path('frontend', path))
