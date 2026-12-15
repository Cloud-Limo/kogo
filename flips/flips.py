#!/usr/bin/env python3
"""Move each `<`, `<=`, `>` and `>=` of an application's Kogo by one
(`<` to `<=`, `>=` to `>` and so on), and each `x.isBefore(y)` to
`!x.isAfter(y)` and `x.isAfter(y)` to `!x.isBefore(y)`, one at a time;
run the application's tests on a copy for each; and print the flips
every test passed for (doc/way.md, Tests, rule 6):

    flips.py --src <dir> [--base <ref>] [--copy <dir>] [<file>... | --all] -- <test command>

    --src <dir>    the directory of the application's .kg source
    --base <ref>   the ref the branch is compared with: the lines the
                   branch changed under <dir> against its merge base
                   with <ref>, origin/main unless given, are flipped
    <file>...      every comparison of these files, which lie in
                   <dir>, instead
    --all          every comparison under <dir> instead
    --copy <dir>   the directory of the repository copied for the
                   run, the whole repository unless given; whatever
                   else lies beside it, or beside a directory above it,
                   is linked into the copy, so that a path out of it
                   still reaches the repository's own
    <test command> the application's tests, run in the copy from the
                   directory the script is run from, which lies in
                   <copy>: kogo test, as the application runs it,
                   on a database the caller made for the run

Paths are read from the directory the script is run from. A test
command that exits 0 passed; one that does not either failed a test,
as a line of kogo test's with "code":"test-failed" says, or stopped
the build. The test command runs once with no flip, and must pass.

A survivor is a limit no test stands on, for a reviewer to read, so
this exits 0 whatever survives; a flip that stops the build is listed
apart. The copy has a Go cache and temporary directory of its own, gone
with the run, so the checkout is left alone; KOGO_FLIPS_GOCACHE names
a cache to use in place of the run's own.

What it reads as a comparison: an operator with a space each side,
outside a comment and a "..." string; SQL in sql"..." or \"\"\" counts. A
`>` in \"\"\" text that is not SQL is flipped too, and a `//` inside SQL
ends the line as a comment would. A moment's receiver is read back from
the dot over names, dots and balanced brackets; a `!` before it is
dropped rather than doubled, and `x?.isBefore(y) == true` becomes
`x?.isAfter(y) == false`. The run names a moment's flip by the line as
flipped, not `isBefore to isAfter`, which it is not.
"""
import argparse, glob, os, re, shutil, signal, subprocess, sys, tempfile, time

FLIP = {'<': '<=', '<=': '<', '>': '>=', '>=': '>', 'isBefore': 'isAfter', 'isAfter': 'isBefore'}


def moment(text, code, m):
    """The line with the isBefore or isAfter call at m flipped."""
    i, depth = m.start(), 0
    while i > 0 and (depth or code[i - 1] not in ' !(=,{'):
        depth += {')': 1, ']': 1, '(': -1, '[': -1}.get(code[i - 1], 0)
        i -= 1
    after = text[m.end():]
    if m[1] == '?.' and re.match(r'[^()]*\) == true', after):
        return text[:m.start()] + '?.' + FLIP[m[2]] + '(' + after.replace(') == true', ') == false', 1)
    if code[i - 1:i] == '!':
        return text[:i - 1] + text[i:m.start()] + m[1] + FLIP[m[2]] + '(' + after
    return text[:i] + '!' + text[i:m.start()] + m[1] + FLIP[m[2]] + '(' + after


def sites(rel, wanted):
    """(rel, line, op, flipped line) of each comparison on the lines wanted (None: all)."""
    out = []
    for n, line in enumerate(open(os.path.join(root, rel)), 1):
        if wanted is not None and n not in wanted or line.lstrip().startswith(('//', '*', '/*')):
            continue
        code = re.sub(r'(sql)?"[^"]*"', lambda m: m[0] if m[1] else ' ' * len(m[0]), line.replace('"""', '   '))
        code = code.split('//')[0]
        out += [(rel, n, m[1], line[:m.start()] + FLIP[m[1]] + line[m.end():])
                for m in re.finditer(r'(?<= )(<=|>=|<|>)(?= )', code)]
        out += [(rel, n, m[2], moment(line, code, m)) for m in re.finditer(r'(\??\.)(isBefore|isAfter)\(', code)]
    return out


def kg(rel):
    return rel.endswith('.kg') and not rel.endswith('_test.kg')


def chosen(a, src):
    if a.all:
        return [s for d, _, fs in sorted(os.walk(os.path.join(root, src))) for f in sorted(fs)
                if kg(f) for s in sites(os.path.relpath(os.path.join(d, f), root), None)]
    if a.files:
        return [s for f in a.files for s in sites(os.path.relpath(os.path.realpath(f), root), None)]
    base = subprocess.check_output(['git', 'merge-base', a.base, 'HEAD'], cwd=root, text=True).strip()
    diff = subprocess.check_output(['git', 'diff', '-U0', '--no-color', base, '--', src], cwd=root, text=True)
    lines, rel = {}, None
    for l in diff.split('\n'):
        if l.startswith('+++ '):
            rel = l[6:] if l.startswith('+++ b/') else None
        elif l.startswith('@@') and rel and kg(rel):
            start, _, count = re.search(r'\+(\d+)(,(\d+))?', l).groups()
            lines.setdefault(rel, set()).update(range(int(start), int(start) + int(count or 1)))
    return [s for rel in sorted(lines) for s in sites(rel, lines[rel])]


def inside(rel, dir):
    return dir == '.' or rel == dir or rel.startswith(dir + os.sep)


def copy(copied):
    """The repository into work: copied as a copy, the rest linked."""
    here = '.'
    for part in ([] if copied == '.' else copied.split(os.sep)):
        os.makedirs(os.path.join(work, 'repo', here), exist_ok=True)
        for entry in os.listdir(os.path.join(root, here)):
            if entry != part and entry != '.git':
                os.symlink(os.path.join(root, here, entry), os.path.join(work, 'repo', here, entry))
        here = os.path.join(here, part)
    shutil.copytree(os.path.join(root, here), os.path.join(work, 'repo', here), symlinks=True,
                    ignore=shutil.ignore_patterns('.git'))


def test(cmd, cwd, env):
    try:
        r = subprocess.run(cmd, cwd=cwd, env=env, capture_output=True, text=True, timeout=600)
        out, code = r.stdout + r.stderr, r.returncode
    except subprocess.TimeoutExpired as e:
        out, code = str(e), 'timeout'
    return code, out, sum('"code":"test-failed"' in l for l in out.split('\n'))


p = argparse.ArgumentParser(prog='flips.py', usage=__doc__.split('\n\n')[1].strip())
p.add_argument('--src', required=True)
p.add_argument('--base', default='origin/main')
p.add_argument('--copy', default=None)
p.add_argument('--all', action='store_true')
p.add_argument('files', nargs='*')
argv = sys.argv[1:]
if '--' not in argv or argv.index('--') == len(argv) - 1:
    p.error('give the test command after --')
a = p.parse_args(argv[:argv.index('--')])
cmd = argv[argv.index('--') + 1:]
if a.all and a.files:
    p.error('give files or --all, not both')
root = os.path.realpath(subprocess.check_output(['git', 'rev-parse', '--show-toplevel'], text=True).strip())
src = os.path.relpath(os.path.realpath(a.src), root)
copied = os.path.relpath(os.path.realpath(a.copy or root), root)
cwd = os.path.relpath(os.path.realpath('.'), root)
for what, rel in (('--src', src), ('--copy', copied), ('this directory', cwd)):
    if rel.startswith('..'):
        p.error(f'{what} lies outside the repository {root}')
if not inside(src, copied) or not inside(cwd, copied):
    p.error(f'--src and the directory the script is run from must lie in --copy, {copied}')
for f in a.files:
    if not inside(os.path.relpath(os.path.realpath(f), root), src):
        p.error(f'{f} lies outside --src, {src}')

todo = chosen(a, src)
print(f'flips: {len(todo)} comparisons to flip', flush=True)
if not todo:
    sys.exit(0)
# A tree whose run's pid is gone is one a killed run left.
for old in glob.glob(os.path.join(tempfile.gettempdir(), 'kogo-flips-*-*')):
    if not os.path.exists('/proc/' + os.path.basename(old).split('-')[2]):
        shutil.rmtree(old, ignore_errors=True)
work = tempfile.mkdtemp(prefix=f'kogo-flips-{os.getpid()}-')
os.mkdir(os.path.join(work, 'tmp'))
# Each flip compiles the application afresh, tens of MB of Go's cache
# a flip that no later build reads: a cache of the run's own takes
# them, and Go's and kogo test's temp trees, all gone with the run.
# KOGO_FLIPS_GOCACHE names a cache to use instead: its own tests'.
env = dict(os.environ, GOCACHE=os.environ.get('KOGO_FLIPS_GOCACHE') or os.path.join(work, 'gocache'),
           TMPDIR=os.path.join(work, 'tmp'))
# A stop by systemd or kill ends the run through the finally below.
for sig in (signal.SIGTERM, signal.SIGHUP):
    signal.signal(sig, lambda n, _: sys.exit(128 + n))

try:
    copy(copied)
    there = os.path.join(work, 'repo', cwd)
    started = time.time()
    code, out, _ = test(cmd, there, env)
    if code != 0:
        sys.exit(f'flips: the tests fail with no flip, so no flip can be read:\n{out[-3000:]}')
    survived, stopped = [], []
    for i, (rel, n, op, flipped) in enumerate(todo, 1):
        path = os.path.join(work, 'repo', rel)
        orig = open(path).read()
        lines = orig.split('\n')
        text = lines[n - 1]
        lines[n - 1] = flipped.rstrip('\n')
        open(path, 'w').write('\n'.join(lines))
        code, out, failed = test(cmd, there, env)
        open(path, 'w').write(orig)
        what = f'{rel}:{n} ' + (f'{op} to {FLIP[op]}' if op[0] in '<>' else flipped.strip())
        verdict = (f'{failed} tests fail' if failed else 'SURVIVES' if code == 0 else f'stops the build ({code})')
        print(f'  [{i}/{len(todo)}] {what}: {verdict}', flush=True)
        if code == 0:
            survived.append(f'{what}  {text.strip()}')
        elif not failed:
            stopped.append(f'{what}  {text.strip()}\n    {out.strip().splitlines()[-1][:300] if out.strip() else ""}')
    print(f'\n{len(todo)} flips tried in {(time.time() - started) / 60:.1f} min; {len(survived)} no test failed for:')
    print(''.join(f'  {s}\n' for s in survived), end='')
    if stopped:
        print(f'{len(stopped)} stopped the build, so they say nothing of the tests:')
        print(''.join(f'  {s}\n' for s in stopped), end='')
finally:
    shutil.rmtree(work, ignore_errors=True)
