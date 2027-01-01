"""Measure build reuse opportunities without trusting PR-produced binaries."""
import hashlib
import json
import os
from pathlib import Path
import subprocess


def digest(values):
    return hashlib.sha256(json.dumps(values, sort_keys=True).encode()).hexdigest()


def identities(inputs):
    required = ('base', 'policy', 'platform', 'toolchain', 'flags', 'dependencies', 'image', 'fixtures')
    if not all(inputs.get(k) for k in (*required, 'web', 'backend', 'sha')):
        return None
    common = [inputs[k] for k in required]
    return {'compile': digest(['compile', *common, inputs['backend']]),
            'link': digest(['link', *common, inputs['backend'], inputs['sha']]),
            'web': digest(['web-e2e-pseudo', *common, inputs['web']])}


def compatible(receipt, identity, checksum):
    """For comparison only. The caller must establish producer trust separately."""
    return bool(identity and checksum and isinstance(receipt, dict)
                and receipt.get('source') == 'main' and receipt.get('status') == 'success'
                and receipt.get('identity') == identity and receipt.get('digest') == checksum)


def build_inputs():
    def read(*args):
        return subprocess.check_output(args, text=True, timeout=15).strip()

    event = json.loads(Path(os.environ['GITHUB_EVENT_PATH']).read_bytes())
    base = event.get('pull_request', {}).get('base', {}).get('sha', os.getenv('GITHUB_SHA'))
    def trees(*paths):
        return digest([read('git', 'rev-parse', 'HEAD:'+p) for p in paths])

    return identities(dict(base=base, sha=os.environ['GITHUB_SHA'],
        policy=trees('.github', 'Makefile'), platform=read('uname', '-sm'),
        toolchain=[read('go', 'version'), read('node', '--version'), read('pnpm', '--version')],
        flags=digest([os.getenv(k) for k in ('GOFLAGS', 'CGO_ENABLED', 'NODE_ENV')]),
        dependencies=trees('apps/pnpm-lock.yaml', 'apps/packages', 'pluginsdk'),
        image=os.getenv('ImageVersion'), fixtures=trees('scripts', 'apps/web/e2e'),
        backend=trees('apps/backend'), web=trees('apps/web')))


if __name__ == '__main__':
    try:
        keys = build_inputs()
    except (OSError, KeyError, ValueError, subprocess.SubprocessError):
        keys = None
    print(json.dumps({'build_fingerprints': keys, 'required_commands': 'fresh',
                      'output_reuse': 'unverified producer, rebuild'}))
