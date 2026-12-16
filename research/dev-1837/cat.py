import re,sys
def cat(n):
    if re.search(r'internal/runtime/maps|runtime\.map|hash|type:\.eq|memeqbody|aeshash',n): return 'map/hash/eq'
    if re.search(r'malloc|growslice|memclr|nextFree|mspan|mcache|mcentral|mheap|heapBits|newobject|makeslice|refill|allocSpan|arena|sweep|deductAssist|gcAssist|publicationBarrier|nextSample|profilealloc|newMarkBits|bulkBarrier|wbBuf|gcWriteBarrier|scan|greyobject|markBits|findObject|spanOf|gcDrain|madvise|sysUnused|Huge|pageAlloc|zeroinit',n,re.I): return 'alloc/gc'
    if re.search(r'memmove',n): return 'memmove'
    if re.search(r'concatstring|slicebytetostring|stringtoslice|intstring|rawstring|strconv|fmt\.',n): return 'strings'
    if re.search(r'conv[TI]|assertE|typeAssert|getitab|itab|ifaceeq|efaceeq|panicdottype|typehash',n): return 'iface'
    if re.search(r'kogo/rt\.',n): return 'rt'
    if re.search(r'prelude/kogo',n): return 'prelude'
    if re.search(r'selfhost/check|kogo/check\.',n): return 'checker code'
    if re.search(r'syntax',n): return 'syntax'
    return 'other:'+n.split('(')[0][:50]
def load(fn,runs):
    d={}
    for l in open(fn):
        m=re.match(r'\s*([\d.]+)(ms|s)\s+[\d.]+%\s+[\d.]+%\s+([\d.]+)(ms|s)\s+[\d.]+%\s+(.*)',l)
        if not m: continue
        f=float(m[1])*(1000 if m[2]=='s' else 1)
        c=cat(m[5]); d[c]=d.get(c,0)+f/runs
    return d
k=load('/tmp/kf.top',41); g=load('/tmp/gf.top',121)
keys=sorted(set(k)|set(g),key=lambda x:-k.get(x,0))
for x in keys[:25]:
    print("%-40s %7.1f %7.1f"%(x,k.get(x,0),g.get(x,0)))
print("total",sum(k.values()),sum(g.values()))
