"""Run ONLY in a disposable fresh checkout, with a unique Compose project."""
import hashlib
import json
import os
from pathlib import Path
import secrets
import subprocess
import urllib.request


def run(args):
    p = subprocess.run(args, capture_output=True, timeout=1800)
    if p.returncode:
        raise RuntimeError('Docker command failed; output withheld to protect credentials')


def request(endpoint, data=None):
    payload = None if data is None else json.dumps(data).encode()
    req = urllib.request.Request('http://127.0.0.1:18787/api/auth/' + endpoint,
        data=payload, headers={'Content-Type': 'application/json'})
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    with opener.open(req, timeout=10) as response:
        assert response.status == 200
        return json.load(response)


def main():
    assert os.environ.get('GITHUB_ACTIONS') == 'true', 'Disposable CI checkout required'
    assert os.environ.get('ARTEX_PROJECT_NAME', '').startswith('pr11-')
    assert not any(Path(p).exists() for p in ('.env.local', '.local-runtime', 'data'))
    run(['sh', 'scripts/local-start.sh'])
    paths = [Path('.env.local'), Path('.local-runtime/jwt.key')]
    hashes = [hashlib.sha256(p.read_bytes()).digest() for p in paths]
    assert request('status')['initialized'] is False
    password = secrets.token_urlsafe(32)
    assert request('init', {'password': password}).get('token')
    assert request('login', {'username': 'ARTEX', 'password': password}).get('token')
    compose = ['docker', 'compose', '--env-file', '.env.local', '-f', 'docker-compose.local.yml']
    run(compose + ['restart', 'artex'])
    run(compose + ['up', '-d', '--wait', '--wait-timeout', '180'])
    assert request('status')['initialized'] is True
    assert request('login', {'username': 'ARTEX', 'password': password}).get('token')
    assert hashes == [hashlib.sha256(p.read_bytes()).digest() for p in paths]
    print('PASS: real Docker build/health/init/login/restart/login and preserved credentials')


if __name__ == '__main__':
    main()
