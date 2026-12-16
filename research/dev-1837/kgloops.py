import re,sys,glob,collections
pats={'x = x + (List/String)':re.compile(r'\b(\w+) = \1 \+ '),'x += ':re.compile(r'\b(\w+) \+= (?!1\b|n\b|\d)'),
 '.toMap()':re.compile(r'\.toMap\(\)'),'.toList() of a Pile/Table':re.compile(r'\.toList\(\)'),'.contains(':re.compile(r'\.contains\(|\bin \w+\)? (?:->|\))|!in '),
 '.distinct()':re.compile(r'\.distinct(By)?\('), 'indexOf':re.compile(r'\.indexOf\(')}
hits=collections.defaultdict(list)
for fn in sorted(glob.glob('selfhost/check/*.kg')):
    stack=[]
    for i,l in enumerate(open(fn)):
        s=l.split('//')[0]
        inloop=any(stack)
        for k,p in pats.items():
            if p.search(s) and inloop: hits[k].append(f"{fn.split('/')[-1]}:{i+1}: {s.strip()[:100]}")
        isloop=bool(re.match(r'\s*(for|while)\s*\(',s)) or bool(re.search(r'\.(forEach|map|filter|any|all|flatMap|mapNotNull|count|sumOf|first|firstOrNull|none)\s*\{',s))
        for ch in s:
            if ch=='{': stack.append(isloop); isloop=False
            elif ch=='}' and stack: stack.pop()
for k,v in hits.items():
    print(f"== {k}: {len(v)}")
    for x in v: print('  ',x)
