"""Conservative reverse import analysis of paired go list -json inventories."""
from collections import defaultdict
import json
from pathlib import Path
import os
import subprocess
import tempfile


def affected(graphs, paths, root):
    """Return None when a platform or file cannot be accounted for."""
    if not {'linux', 'windows'} <= graphs.keys() or not paths:
        return None
    reverse = defaultdict(set)
    owners = defaultdict(set)
    for pair in graphs.values():
        if len(pair) != 2 or not all(pair):
            return None
        for packages in pair:
            for pkg in packages:
                if pkg.get('Incomplete') or pkg.get('Error') or pkg.get('DepsErrors'):
                    return None
                name = pkg['ImportPath']
                for key in ('Imports', 'TestImports', 'XTestImports'):
                    for dep in pkg.get(key, []):
                        reverse[dep].add(name)
                for key in ('GoFiles', 'CgoFiles', 'TestGoFiles', 'XTestGoFiles',
                            'EmbedFiles', 'TestEmbedFiles', 'XTestEmbedFiles'):
                    for file in pkg.get(key, []):
                        path = (Path(pkg['Dir']) / file).relative_to(root)
                        owners[str(path)].add(name)
    if any(p not in owners for p in paths):
        return None
    pending = [owner for path in paths for owner in owners[path]]
    seen = set()
    while pending:
        package = pending.pop()
        if package not in seen:
            seen.add(package)
            pending.extend(reverse[package])
    return sorted(seen)


def inventories(root, overlay):
    graphs = {}
    fields = ('ImportPath,Dir,Incomplete,Error,DepsErrors,Imports,TestImports,XTestImports,'
              'GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles')
    decoder = json.JSONDecoder()
    for platform in ('linux', 'windows'):
        pair = []
        for options in (['-overlay', str(overlay)], []):
            result = subprocess.check_output(
                ['go', 'list', '-mod=readonly', '-json='+fields, '-tags=race,fts5', *options, './...'],
                cwd=root, env=dict(os.environ, GOOS=platform), text=True, timeout=30)
            rows = []
            offset = 0
            while offset < len(result):
                if result[offset].isspace():
                    offset += 1
                    continue
                row, offset = decoder.raw_decode(result, offset)
                rows.append(row)
            pair.append(rows)
        graphs[platform] = pair
    return graphs


def observe(plan):
    root = Path.cwd()
    if plan['merge'] != os.environ['GITHUB_SHA'] or plan['reason'] != 'go-shadow':
        raise ValueError('not a Go comparison')
    with tempfile.TemporaryDirectory() as folder:
        replacements = {}
        paths = []
        for i, file in enumerate(plan['paths']):
            relative = Path(file).relative_to('apps/backend')
            if '..' in relative.parts or relative.suffix != '.go':
                raise ValueError('unknown Go file')
            paths.append(str(relative))
            old = Path(folder)/str(i)
            old.write_bytes(subprocess.check_output(['git', 'show', plan['base']+':'+file], timeout=10))
            replacements[str(root/relative)] = str(old)
        overlay = Path(folder)/'base.json'
        overlay.write_text(json.dumps({'Replace': replacements}))
        graphs = inventories(root, overlay)
    packages = affected(graphs, paths, root)
    if not packages:
        raise ValueError('unknown impact')
    # This observation belongs only to shard one. No package is skipped.
    terminal = {}
    with open('test-results-1.json') as events:
        for line in events:
            event = json.loads(line)
            if 'Test' not in event and event.get('Action') in ('pass', 'fail', 'skip'):
                terminal[event['Package']] = event['Action']
    outside = sorted(p for p, status in terminal.items() if status != 'pass' and p not in packages)
    Path('go-impact.json').write_text(json.dumps(dict(plan=plan, packages=packages,
        observed_shard=1, terminal=terminal, outside=outside, eligible=False), indent=2))
    with open(os.environ['GITHUB_STEP_SUMMARY'], 'a') as summary:
        print(f"Go dependency estimate: {len(packages)} packages across both trees. "
              f"Shard 1 observed {len(terminal)} package outcomes and {len(outside)} adverse "
              "outcomes outside the estimate. Partial comparison only. All shards retained.", file=summary)


if __name__ == '__main__':
    try:
        observe(json.loads(os.environ['IMPACT']))
    except (OSError, ValueError, KeyError, subprocess.SubprocessError):
        print('Go comparison unavailable. All existing checks retained.')
