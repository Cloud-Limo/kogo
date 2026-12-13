#!/usr/bin/env python3
"""direct.py FILE: candidate 3 of DEV-1772, by hand on the emitted Go.

Each fun whose body is either { ... } gets a twin, NAME_r, that runs the
block on the caller's raise handle; NAME itself stays, as the either over
its twin. A bind on a call of NAME inside a block whose E is NAME's own
calls the twin: a failure is raised on the caller's scope at once, which
is what the bind of the Left would do, with no Either, no scope, no
closure and no boxing between. What an emitter change would write.
"""
import re, sys

def match(s, i, open_, close):
    """index past the bracket that closes the one at s[i]"""
    depth = 0
    j = i
    in_str = None
    while j < len(s):
        c = s[j]
        if in_str:
            if c == '\\' and in_str != '`':
                j += 2; continue
            if c == in_str:
                in_str = None
        elif c in '"`\'':
            in_str = c
        elif c in '([{':
            depth += 1
        elif c in ')]}':
            depth -= 1
            if depth == 0:
                return j + 1
        j += 1
    raise ValueError("unclosed at %d" % i)

def split_top(s):
    parts, depth, cur, in_str, j = [], 0, '', None, 0
    while j < len(s):
        c = s[j]
        if in_str:
            if c == '\\' and in_str != '`':
                cur += s[j:j+2]; j += 2; continue
            if c == in_str: in_str = None
        elif c in '"`\'': in_str = c
        elif c in '([{': depth += 1
        elif c in ')]}': depth -= 1
        elif c == ',' and depth == 0:
            parts.append(cur.strip()); cur = ''; j += 1; continue
        cur += c; j += 1
    if cur.strip(): parts.append(cur.strip())
    return parts

src = open(sys.argv[1]).read()

# 1. Twins. A fun: "func NAME[TP](PARAMS) kogo.Either[E, A] {" then
# "return kogo.Either_fun[E, A](func(raise_ kogo.Raise[E]) A {".
head = re.compile(r'func (\w+)(\[[^\]]*\])?\(')
out, pos, twins = [], 0, {}
for m in head.finditer(src):
    if m.start() < pos: continue
    p_end = match(src, m.end() - 1, '(', ')')
    params = src[m.end():p_end - 1]
    rest = src[p_end:]
    rm = re.match(r' kogo\.Either\[(.*)\] \{\n(/\*line [^*]*\*/)?\s*return kogo\.Either_fun\[[^\n]*\]\(func\(raise_ kogo\.Raise\[[^\n]*\]\) ', rest)
    if not rm: continue
    targs = split_top(rm.group(1))
    if len(targs) != 2: continue
    e, a = targs
    body_open = p_end + rm.end() + len(a) + 1  # the { of the block
    assert src[body_open] == '{', src[p_end + rm.end():body_open + 5]
    body_close = match(src, body_open, '{', '}')
    body = src[body_open + 1:body_close - 1]
    tail = re.match(r'\)\s*\n(/\*line [^*]*\*/)?\s*\}', src[body_close:])
    assert tail, src[body_close:body_close + 80]
    name, tp = m.group(1), m.group(2) or ''
    tnames = ''
    if tp:
        tnames = '[' + ', '.join(x.split()[0] for x in split_top(tp[1:-1])) + ']'
    pnames = [x.split()[0] for x in split_top(params)]
    twins[name] = e
    call = '%s_r%s(%s)' % (name, tnames, ', '.join(pnames + ['raise_']))
    out.append(src[pos:m.start()])
    out.append('func %s%s(%s) kogo.Either[%s, %s] {\n\treturn kogo.Either_fun[%s, %s](func(raise_ kogo.Raise[%s]) %s { return %s })\n}\n'
               % (name, tp, params, e, a, e, a, e, a, call))
    out.append('func %s_r%s(%s) %s {%s}' % (name, tp, ', '.join(split_top(params) + ['raise_ kogo.Raise[%s]' % e]), a, body))
    pos = body_close + tail.end()
out.append(src[pos:])
src = ''.join(out)

# 2. Binds of a twin's call with the same E: call the twin.
bind = 'kogo.Either_Bind['
n = 0
while True:
    i = src.find(bind)
    done = False
    starts = [k.start() for k in re.finditer(re.escape(bind), src)]
    changed = False
    for i in reversed(starts):  # innermost first
        t_end = match(src, i + len(bind) - 1, '[', ']')
        targs = split_top(src[i + len(bind):t_end - 1])
        if src[t_end] != '(': continue
        a_end = match(src, t_end, '(', ')')
        args = split_top(src[t_end + 1:a_end - 1])
        if len(args) != 3 or targs[0] != targs[2]: continue
        if args[2] != 'func(v %s) %s { return v }' % (targs[0], targs[0]): continue
        cm = re.match(r'(\w+)(\[[^()]*\])?\(', args[0])
        if not cm or twins.get(cm.group(1)) != targs[0]: continue
        if match(args[0], cm.end() - 1, '(', ')') != len(args[0]): continue
        inner = args[0][cm.end():-1]
        new = '%s_r%s(%s)' % (cm.group(1), cm.group(2) or '', (inner + ', ' if inner.strip() else '') + args[1])
        src = src[:i] + new + src[a_end:]
        n += 1
        changed = True
        break
    if not changed: break
open(sys.argv[1], 'w').write(src)
print("%d twins, %d binds made direct" % (len(twins), n), file=sys.stderr)
